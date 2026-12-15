package repository

import (
	"context"
	"database/sql"

	"github.com/clinicmanager/services/hr/db"
	shareddb "github.com/clinicmanager/shared/db"
	bun "github.com/uptrace/bun"
)

// HRRepository is the database boundary of the HR domain. All HR reads are
// tenant-scoped at minimum; row-level reads/writes are branch-scoped.
type HRRepository interface {
	FindStaffProfile(ctx context.Context, branchID, userID string) (*db.BunHRStaffProfile, error)
	ListStaffProfiles(ctx context.Context, branchID string) ([]*db.BunHRStaffProfile, error)
	UpsertStaffProfile(ctx context.Context, m *db.BunHRStaffProfile) (*db.BunHRStaffProfile, error)
	SetStaffProfileStatus(ctx context.Context, branchID, userID, status string) (*db.BunHRStaffProfile, error)
}

type HRRepositoryImpl struct {
	branchdb *shareddb.ScopedDB
	tenantdb *shareddb.ScopedDB
	alldb    *shareddb.ScopedDB
	raw      *bun.DB
}

func NewHRRepository(dbs *shareddb.DBSet) *HRRepositoryImpl {
	return &HRRepositoryImpl{
		branchdb: dbs.BranchDB,
		tenantdb: dbs.TenantDB,
		alldb:    dbs.AllDB,
		raw:      dbs.AllDB.Raw(),
	}
}

// FindStaffProfile returns one person's employment record on a branch, or
// nil when none exists. Branch-scoped: a profile on another branch never
// leaks across, even for platform callers with a different branch header.
func (r *HRRepositoryImpl) FindStaffProfile(ctx context.Context, branchID, userID string) (*db.BunHRStaffProfile, error) {
	var m db.BunHRStaffProfile
	err := r.branchdb.NewSelect(ctx, &m).Where("branch_id = ? AND user_id = ?", branchID, userID).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

// ListStaffProfiles returns every employment record on a branch.
func (r *HRRepositoryImpl) ListStaffProfiles(ctx context.Context, branchID string) ([]*db.BunHRStaffProfile, error) {
	var out []*db.BunHRStaffProfile
	err := r.branchdb.NewSelect(ctx, &out).Where("branch_id = ?", branchID).Order("created_at ASC").Scan(ctx)
	return out, err
}

// UpsertStaffProfile creates or replaces the employment record for one
// person on one branch. The (tenant_id, branch_id, user_id) unique key makes
// this idempotent; employee_no uniqueness per tenant is enforced by the DB.
func (r *HRRepositoryImpl) UpsertStaffProfile(ctx context.Context, m *db.BunHRStaffProfile) (*db.BunHRStaffProfile, error) {
	_, err := r.branchdb.NewInsert(ctx, m).
		On("CONFLICT (tenant_id, branch_id, user_id) DO UPDATE SET employee_no = EXCLUDED.employee_no, job_title = EXCLUDED.job_title, employment_type = EXCLUDED.employment_type, hire_date = EXCLUDED.hire_date, termination_date = EXCLUDED.termination_date, status = EXCLUDED.status, updated_at = now(), updated_by = EXCLUDED.updated_by, updated_action = EXCLUDED.updated_action").
		Exec(ctx)
	if err != nil {
		return nil, err
	}
	return r.FindStaffProfile(ctx, m.BranchID, m.UserID)
}

// SetStaffProfileStatus moves one employment record between active, on_leave
// and terminated. Callers (service/resolver) own the roster-sync side
// effects of termination.
func (r *HRRepositoryImpl) SetStaffProfileStatus(ctx context.Context, branchID, userID, status string) (*db.BunHRStaffProfile, error) {
	existing, err := r.FindStaffProfile(ctx, branchID, userID)
	if err != nil || existing == nil {
		return existing, err
	}
	existing.Status = status
	_, err = r.branchdb.NewUpdate(ctx, existing).Where("id = ?", existing.ID).Exec(ctx)
	if err != nil {
		return nil, err
	}
	return existing, nil
}
