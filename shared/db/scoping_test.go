package db_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	sharedctx "github.com/clinicmanager/shared/context"
	shareddb "github.com/clinicmanager/shared/db"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
)

type branchRecord struct {
	bun.BaseModel `bun:"table:branch_records"`
	ID            string `bun:"id,pk"`
	TenantID      string `bun:"tenant_id"`
	BranchID      string `bun:"branch_id"`
}

type tenantRecord struct {
	bun.BaseModel `bun:"table:tenant_records"`
	ID            string `bun:"id,pk"`
	TenantID      string `bun:"tenant_id"`
}

type globalRecord struct {
	bun.BaseModel `bun:"table:global_records"`
	ID            string `bun:"id,pk"`
}

func testDB(t *testing.T) (*bun.DB, *shareddb.DBSet, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	db := bun.NewDB(sqlDB, pgdialect.New())
	t.Cleanup(func() { _ = db.Close() })
	return db, shareddb.NewDBSet(db), mock
}

func branchContext() context.Context {
	ctx := sharedctx.SetTenantID(context.Background(), "tenant-1")
	return sharedctx.SetBranchID(ctx, "branch-1")
}

func TestBranchQueriesRequireAndApplyScope(t *testing.T) {
	_, dbs, mock := testDB(t)
	ctx := branchContext()
	var rows []branchRecord
	selectQuery := dbs.BranchDB.NewBranchSelect(ctx, &rows).Where("id = ?", "record-1")
	for _, filter := range []string{
		`"branch_record"."tenant_id" = 'tenant-1'`,
		`"branch_record"."branch_id" = 'branch-1'`,
	} {
		if !strings.Contains(selectQuery.String(), filter) {
			t.Fatalf("query %s is missing %s", selectQuery.String(), filter)
		}
	}

	missing := sharedctx.SetTenantID(context.Background(), "tenant-1")
	if err := dbs.BranchDB.NewBranchSelect(missing, &rows).Scan(missing); !errors.Is(err, shareddb.ErrMissingBranchContext) {
		t.Fatalf("select should reject a missing branch: %v", err)
	}
	if _, err := dbs.BranchDB.NewBranchUpdate(missing, (*branchRecord)(nil)).Set("id = ?", "id").Exec(missing); !errors.Is(err, shareddb.ErrMissingBranchContext) {
		t.Fatalf("update should reject a missing branch: %v", err)
	}
	if _, err := dbs.BranchDB.NewBranchDelete(missing, (*branchRecord)(nil)).Exec(missing); !errors.Is(err, shareddb.ErrMissingBranchContext) {
		t.Fatalf("delete should reject a missing branch: %v", err)
	}
	if err := dbs.BranchDB.NewSelect(missing, &rows).Scan(missing); !errors.Is(err, shareddb.ErrMissingBranchContext) {
		t.Fatalf("the default query should reject a missing branch: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestBranchQueriesFallBackForModelsWithoutBranch(t *testing.T) {
	_, dbs, mock := testDB(t)
	ctx := sharedctx.SetTenantID(context.Background(), "tenant-1")
	var tenants []tenantRecord
	query := dbs.BranchDB.NewBranchSelect(ctx, &tenants)
	if !strings.Contains(query.String(), `"tenant_record"."tenant_id" = 'tenant-1'`) ||
		strings.Contains(query.String(), `"branch_id"`) {
		t.Fatalf("expected tenant-only scope: %s", query.String())
	}
	mock.ExpectQuery(`SELECT .+ FROM "tenant_records".+tenant_id`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "tenant_id"}))
	if err := query.Scan(ctx); err != nil {
		t.Fatal(err)
	}

	var globals []globalRecord
	mock.ExpectQuery(`SELECT .+ FROM "global_records"`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
	if err := dbs.BranchDB.NewBranchSelect(context.Background(), &globals).Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestBranchInsertSetsAndValidatesScope(t *testing.T) {
	_, dbs, mock := testDB(t)
	ctx := branchContext()
	record := &branchRecord{ID: "record-1"}
	query := dbs.BranchDB.NewBranchInsert(ctx, record)
	if record.TenantID != "tenant-1" || record.BranchID != "branch-1" {
		t.Fatalf("scope was not set on the insert model: %+v", record)
	}
	mock.ExpectExec(`INSERT INTO "branch_records".+'tenant-1'.+'branch-1'`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if _, err := query.Exec(ctx); err != nil {
		t.Fatal(err)
	}

	batch := []*branchRecord{{ID: "first"}, {ID: "second", BranchID: "branch-2"}}
	if _, err := dbs.BranchDB.NewBranchInsert(ctx, batch).Exec(ctx); !errors.Is(err, shareddb.ErrScopeMismatch) {
		t.Fatalf("mismatched branch should be rejected: %v", err)
	}
	if batch[0].BranchID != "" || batch[0].TenantID != "" {
		t.Fatalf("a rejected batch must not partially change models: %+v", batch[0])
	}
	if _, err := dbs.BranchDB.NewBranchInsert(ctx, &branchRecord{TenantID: "tenant-2"}).Exec(ctx); !errors.Is(err, shareddb.ErrScopeMismatch) {
		t.Fatalf("mismatched tenant should be rejected: %v", err)
	}
	if _, err := dbs.BranchDB.NewBranchInsert(context.Background(), &branchRecord{}).Exec(context.Background()); !errors.Is(err, shareddb.ErrMissingBranchContext) {
		t.Fatalf("insert should reject a missing branch: %v", err)
	}

	mock.ExpectExec(`INSERT INTO "global_records"`).WillReturnResult(sqlmock.NewResult(0, 1))
	if _, err := dbs.BranchDB.NewBranchInsert(context.Background(), &globalRecord{ID: "global"}).Exec(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestBranchInsertFallsBackToTenantScope(t *testing.T) {
	_, dbs, mock := testDB(t)
	ctx := sharedctx.SetTenantID(context.Background(), "tenant-1")
	record := &tenantRecord{ID: "record-1"}

	query := dbs.BranchDB.NewInsert(ctx, record)
	if record.TenantID != "tenant-1" {
		t.Fatalf("tenant scope was not set on the insert model: %+v", record)
	}
	mock.ExpectExec(`INSERT INTO "tenant_records".+'tenant-1'`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if _, err := query.Exec(ctx); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestBranchScopeInsideTransaction(t *testing.T) {
	db, dbs, mock := testDB(t)
	ctx := branchContext()
	mock.ExpectBegin()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery(`SELECT .+ FROM "branch_records".+tenant_id.+branch_id`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "tenant_id", "branch_id"}))
	var rows []branchRecord
	if err := dbs.BranchDB.WithTx(tx).NewBranchSelect(ctx, &rows).Scan(ctx); err != nil {
		t.Fatal(err)
	}
	mock.ExpectCommit()
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
