package repository_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/clinicmanager/services/tenant/db"
	"github.com/clinicmanager/services/tenant/repository"
	sharedctx "github.com/clinicmanager/shared/context"
	shareddb "github.com/clinicmanager/shared/db"
	"github.com/google/uuid"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
	"github.com/uptrace/bun/driver/pgdriver"
)

func newTenantRepo(t *testing.T) (*repository.TenantRepo, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return repository.NewTenantRepo(shareddb.NewDBSet(bun.NewDB(sqlDB, pgdialect.New()))), mock
}

func TestUpdateBranchWithAddress(t *testing.T) {
	const tenantID = "tenant-1"
	const branchID = "branch-1"
	ctx := sharedctx.SetTenantID(context.Background(), tenantID)
	branch := func() *db.BunBranch {
		return &db.BunBranch{Name: "Main branch", Timezone: "UTC", IsActive: true, MeasurementSystem: "metric", Currency: "PHP"}
	}
	address := func() *db.BunAddress {
		return &db.BunAddress{Address: "1 Main Street", City: "Manila"}
	}
	selectBranch := `SELECT .+ FROM "tenant_branches".+WHERE .+tenant_id = 'tenant-1'.+FOR UPDATE`
	updateBranch := `UPDATE "tenant_branches".+address_id = .+WHERE .+tenant_id = 'tenant-1'`

	t.Run("creates and links an address", func(t *testing.T) {
		repo, mock := newTenantRepo(t)
		mock.ExpectBegin()
		mock.ExpectQuery(selectBranch).
			WillReturnRows(sqlmock.NewRows([]string{"id", "address_id"}).AddRow(branchID, nil))
		mock.ExpectQuery(`INSERT INTO "tenant_addresses".+'1 Main Street'.+'Manila'`).
			WillReturnRows(sqlmock.NewRows([]string{"created_by", "updated_by"}).AddRow(nil, nil))
		mock.ExpectExec(updateBranch).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		b, a := branch(), address()
		if err := repo.UpdateBranchWithAddress(ctx, branchID, b, a); err != nil {
			t.Fatal(err)
		}
		if b.AddressID == nil || *b.AddressID == "" || *b.AddressID != a.ID {
			t.Fatalf("branch should reference the created address: branch=%v address=%q", b.AddressID, a.ID)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("updates the linked address", func(t *testing.T) {
		repo, mock := newTenantRepo(t)
		mock.ExpectBegin()
		mock.ExpectQuery(selectBranch).
			WillReturnRows(sqlmock.NewRows([]string{"id", "address_id"}).AddRow(branchID, "address-1"))
		mock.ExpectExec(`UPDATE "tenant_addresses".+address = '1 Main Street'.+WHERE .+id = 'address-1'`).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(updateBranch).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		b := branch()
		if err := repo.UpdateBranchWithAddress(ctx, branchID, b, address()); err != nil {
			t.Fatal(err)
		}
		if b.AddressID == nil || *b.AddressID != "address-1" {
			t.Fatalf("expected the original address to stay linked, got %v", b.AddressID)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("rejects a branch outside the tenant", func(t *testing.T) {
		repo, mock := newTenantRepo(t)
		mock.ExpectBegin()
		mock.ExpectQuery(selectBranch).
			WillReturnRows(sqlmock.NewRows([]string{"id", "address_id"}))
		mock.ExpectRollback()

		if err := repo.UpdateBranchWithAddress(ctx, branchID, branch(), address()); err == nil {
			t.Fatal("expected an error for an inaccessible branch")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("rolls back a new address if the branch update fails", func(t *testing.T) {
		repo, mock := newTenantRepo(t)
		saveErr := errors.New("branch update failed")
		mock.ExpectBegin()
		mock.ExpectQuery(selectBranch).
			WillReturnRows(sqlmock.NewRows([]string{"id", "address_id"}).AddRow(branchID, nil))
		mock.ExpectQuery(`INSERT INTO "tenant_addresses"`).
			WillReturnRows(sqlmock.NewRows([]string{"created_by", "updated_by"}).AddRow(nil, nil))
		mock.ExpectExec(updateBranch).WillReturnError(saveErr)
		mock.ExpectRollback()

		b := branch()
		if err := repo.UpdateBranchWithAddress(ctx, branchID, b, address()); !errors.Is(err, saveErr) {
			t.Fatalf("expected branch update error, got %v", err)
		}
		if b.AddressID != nil {
			t.Fatal("a rolled-back address must not be linked to the branch")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}

func TestUpdateBranchWithAddressPostgres(t *testing.T) {
	dsn := os.Getenv("BRANCH_ADDRESS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set BRANCH_ADDRESS_TEST_DATABASE_URL to run the PostgreSQL test")
	}

	sqlDB := sql.OpenDB(pgdriver.NewConnector(pgdriver.WithDSN(dsn)))
	sqlDB.SetMaxOpenConns(1)
	bunDB := bun.NewDB(sqlDB, pgdialect.New())
	t.Cleanup(func() { _ = bunDB.Close() })
	ctx := context.Background()
	for _, query := range []string{
		`CREATE TEMP TABLE tenant_addresses (LIKE public.tenant_addresses INCLUDING ALL)`,
		`CREATE TEMP TABLE tenant_branches (LIKE public.tenant_branches INCLUDING ALL)`,
	} {
		if _, err := sqlDB.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}

	tenantID, branchID := uuid.NewString(), uuid.NewString()
	ctx = sharedctx.SetUserID(sharedctx.SetTenantID(ctx, tenantID), uuid.NewString())
	if _, err := sqlDB.ExecContext(ctx,
		`INSERT INTO tenant_branches (id, tenant_id, name) VALUES ($1, $2, 'Original')`, branchID, tenantID,
	); err != nil {
		t.Fatal(err)
	}

	repo := repository.NewTenantRepo(shareddb.NewDBSet(bunDB))
	branch := &db.BunBranch{Name: "Updated", Timezone: "UTC", IsActive: true, MeasurementSystem: "invalid", Currency: "PHP"}
	address := &db.BunAddress{Address: "1 Main Street", City: "Manila", Country: "Philippines"}
	if err := repo.UpdateBranchWithAddress(ctx, branchID, branch, address); err == nil {
		t.Fatal("expected the invalid branch update to fail")
	}

	var count int
	var name string
	var linkedID sql.NullString
	if err := sqlDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM tenant_addresses`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.QueryRowContext(ctx, `SELECT name, address_id FROM tenant_branches WHERE id = $1`, branchID).
		Scan(&name, &linkedID); err != nil {
		t.Fatal(err)
	}
	if count != 0 || name != "Original" || linkedID.Valid {
		t.Fatalf("failed transaction left changes: count=%d name=%q address=%v", count, name, linkedID)
	}

	branch.MeasurementSystem = "metric"
	if err := repo.UpdateBranchWithAddress(ctx, branchID, branch, address); err != nil {
		t.Fatal(err)
	}
	createdID := address.ID
	if branch.AddressID == nil || *branch.AddressID != createdID {
		t.Fatalf("branch did not link the created address: %v", branch.AddressID)
	}

	branch.Name = "Edited"
	address.Address = "2 Main Street"
	if err := repo.UpdateBranchWithAddress(ctx, branchID, branch, address); err != nil {
		t.Fatal(err)
	}
	otherTenant := sharedctx.SetTenantID(ctx, uuid.NewString())
	branch.Name = "Unauthorized"
	address.Address = "Unauthorized"
	if err := repo.UpdateBranchWithAddress(otherTenant, branchID, branch, address); err == nil {
		t.Fatal("expected an error for a different tenant")
	}

	var street, addressID string
	if err := sqlDB.QueryRowContext(ctx, `
		SELECT b.name, a.address, a.id, (SELECT COUNT(*) FROM tenant_addresses)
		FROM tenant_branches b JOIN tenant_addresses a ON a.id = b.address_id
		WHERE b.id = $1`, branchID).Scan(&name, &street, &addressID, &count); err != nil {
		t.Fatal(err)
	}
	if name != "Edited" || street != "2 Main Street" || addressID != createdID || count != 1 {
		t.Fatalf("unexpected persisted data: name=%q street=%q id=%q count=%d", name, street, addressID, count)
	}
}
