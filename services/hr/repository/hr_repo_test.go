package repository

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/clinicmanager/services/hr/db"
	sharedctx "github.com/clinicmanager/shared/context"
	shareddb "github.com/clinicmanager/shared/db"
	"github.com/google/uuid"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
)

func newHRRepo(t *testing.T) (*HRRepositoryImpl, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return NewHRRepository(shareddb.NewDBSet(bun.NewDB(sqlDB, pgdialect.New()))), mock
}

func hrCtx() context.Context {
	ctx := sharedctx.SetTenantID(context.Background(), "tenant-1")
	ctx = sharedctx.SetBranchID(ctx, "b1")
	return sharedctx.SetUserID(ctx, "caller-1")
}

// ListStaffProfiles must scope to the context tenant: a viewer never sees
// another tenant's roster, even for the same branch id.
func TestListStaffProfilesIsTenantScoped(t *testing.T) {
	repo, mock := newHRRepo(t)
	mock.ExpectQuery(`FROM "hr_staff_profiles".+"tenant_id" = 'tenant-1'.+"branch_id" = 'b1'`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(uuid.NewString()))

	got, err := repo.ListStaffProfiles(hrCtx(), "b1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("expected one row, got %d", len(got))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

// FindStaffProfile returns nil (not an error) for unenrolled users so the
// service can distinguish "never enrolled" from DB failures.
func TestFindStaffProfileMissingReturnsNil(t *testing.T) {
	repo, mock := newHRRepo(t)
	mock.ExpectQuery(`SELECT .+ FROM "hr_staff_profiles".+`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))

	got, err := repo.FindStaffProfile(hrCtx(), "b1", "nobody")
	if err != nil {
		t.Fatal(err)
	}
	if got != nil {
		t.Fatalf("expected nil for unenrolled user, got %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestUpsertStaffProfileInserts(t *testing.T) {
	repo, mock := newHRRepo(t)
	mock.ExpectQuery(`INSERT INTO "hr_staff_profiles".+ON CONFLICT \(tenant_id, branch_id, user_id\)`).
		WillReturnRows(sqlmock.NewRows([]string{"employee_no"}).AddRow(nil))
	mock.ExpectQuery(`SELECT .+ FROM "hr_staff_profiles".+`).
		WillReturnRows(sqlmock.NewRows([]string{"id", "tenant_id", "branch_id", "user_id"}).
			AddRow(uuid.NewString(), "tenant-1", "b1", "u1"))

	got, err := repo.UpsertStaffProfile(hrCtx(), &db.BunHRStaffProfile{
		ID: uuid.NewString(), TenantID: "tenant-1", BranchID: "b1", UserID: "u1",
		EmploymentType: "full-time", Status: "active",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.UserID != "u1" {
		t.Fatalf("expected the upserted profile, got %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
