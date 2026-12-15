package repository

import (
	"context"
	"database/sql"

	"github.com/clinicmanager/services/hr/db"
	shareddb "github.com/clinicmanager/shared/db"
	bun "github.com/uptrace/bun"
)

// HRPayrollRepository is the database boundary for salary structures,
// payroll runs and payslips. Every method is branch-scoped.
type HRPayrollRepository interface {
	UpsertSalaryStructure(ctx context.Context, m *db.BunHRSalaryStructure) (*db.BunHRSalaryStructure, error)
	ListSalaryStructures(ctx context.Context, branchID string) ([]*db.BunHRSalaryStructure, error)
	StructureForDate(ctx context.Context, branchID, userID, date string) (*db.BunHRSalaryStructure, error)
	CreatePayrollRun(ctx context.Context, m *db.BunHRPayrollRun) (*db.BunHRPayrollRun, error)
	FindPayrollRun(ctx context.Context, branchID, runID string) (*db.BunHRPayrollRun, error)
	FindPayrollRunByPeriod(ctx context.Context, branchID, from, to string) (*db.BunHRPayrollRun, error)
	ListPayrollRuns(ctx context.Context, branchID string) ([]*db.BunHRPayrollRun, error)
	UpdatePayrollRun(ctx context.Context, m *db.BunHRPayrollRun) (*db.BunHRPayrollRun, error)
	DeletePayrollRun(ctx context.Context, branchID, runID string) error
	ReplacePayslips(ctx context.Context, runID string, slips []*db.BunHRPayslip) error
	ListPayslips(ctx context.Context, branchID, runID string) ([]*db.BunHRPayslip, error)
	ListPayslipsForUser(ctx context.Context, branchID, userID string) ([]*db.BunHRPayslip, error)
	FindPayrollRunByID(ctx context.Context, runID string) (*db.BunHRPayrollRun, error)
	FindPayslip(ctx context.Context, runID, userID string) (*db.BunHRPayslip, error)
}

type HRPayrollRepositoryImpl struct {
	branchdb *shareddb.ScopedDB
	tenantdb *shareddb.ScopedDB
	alldb    *shareddb.ScopedDB
	raw      *bun.DB
}

func NewHRPayrollRepository(dbs *shareddb.DBSet) *HRPayrollRepositoryImpl {
	return &HRPayrollRepositoryImpl{
		branchdb: dbs.BranchDB,
		tenantdb: dbs.TenantDB,
		alldb:    dbs.AllDB,
		raw:      dbs.AllDB.Raw(),
	}
}

func (r *HRPayrollRepositoryImpl) UpsertSalaryStructure(ctx context.Context, m *db.BunHRSalaryStructure) (*db.BunHRSalaryStructure, error) {
	_, err := r.branchdb.NewInsert(ctx, m).
		On(`CONFLICT (tenant_id, branch_id, user_id, effective_from) DO UPDATE SET
			base_rate = EXCLUDED.base_rate, rate_type = EXCLUDED.rate_type,
			allowances = EXCLUDED.allowances, deductions = EXCLUDED.deductions,
			tax_rate = EXCLUDED.tax_rate, effective_to = EXCLUDED.effective_to,
			is_active = EXCLUDED.is_active, updated_at = now(),
			updated_by = EXCLUDED.updated_by, updated_action = EXCLUDED.updated_action`).
		Exec(ctx)
	if err != nil {
		return nil, err
	}
	return r.findSalaryStructure(ctx, m.BranchID, m.UserID, m.EffectiveFrom)
}

func (r *HRPayrollRepositoryImpl) findSalaryStructure(ctx context.Context, branchID, userID, from string) (*db.BunHRSalaryStructure, error) {
	var m db.BunHRSalaryStructure
	err := r.branchdb.NewSelect(ctx, &m).
		Where("branch_id = ? AND user_id = ? AND effective_from = ?", branchID, userID, from).
		Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *HRPayrollRepositoryImpl) ListSalaryStructures(ctx context.Context, branchID string) ([]*db.BunHRSalaryStructure, error) {
	var out []*db.BunHRSalaryStructure
	err := r.branchdb.NewSelect(ctx, &out).
		Where("branch_id = ?", branchID).
		Order("effective_from DESC").
		Scan(ctx)
	return out, err
}

// StructureForDate returns the latest active structure effective on or
// before the date whose window still covers it.
func (r *HRPayrollRepositoryImpl) StructureForDate(ctx context.Context, branchID, userID, date string) (*db.BunHRSalaryStructure, error) {
	var m db.BunHRSalaryStructure
	err := r.branchdb.NewSelect(ctx, &m).
		Where("branch_id = ? AND user_id = ? AND is_active = ?", branchID, userID, true).
		Where("effective_from <= ?", date).
		Where("(effective_to IS NULL OR effective_to = '' OR effective_to >= ?)", date).
		Order("effective_from DESC").
		Limit(1).
		Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *HRPayrollRepositoryImpl) CreatePayrollRun(ctx context.Context, m *db.BunHRPayrollRun) (*db.BunHRPayrollRun, error) {
	_, err := r.branchdb.NewInsert(ctx, m).Exec(ctx)
	return m, err
}

func (r *HRPayrollRepositoryImpl) FindPayrollRun(ctx context.Context, branchID, runID string) (*db.BunHRPayrollRun, error) {
	var m db.BunHRPayrollRun
	err := r.branchdb.NewSelect(ctx, &m).Where("branch_id = ? AND id = ?", branchID, runID).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

// FindPayrollRunByID locates a run by id alone, unscoped. Only used to route
// payslip reads to their branch; the data itself stays gated by canSeePayroll.
func (r *HRPayrollRepositoryImpl) FindPayrollRunByID(ctx context.Context, runID string) (*db.BunHRPayrollRun, error) {
	var m db.BunHRPayrollRun
	err := r.alldb.NewSelect(ctx, &m).Where("id = ?", runID).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

// FindPayslip locates one user's slip in a run, unscoped. Same routing-only
// purpose as FindPayrollRunByID.
func (r *HRPayrollRepositoryImpl) FindPayslip(ctx context.Context, runID, userID string) (*db.BunHRPayslip, error) {
	var m db.BunHRPayslip
	err := r.alldb.NewSelect(ctx, &m).Where("run_id = ? AND user_id = ?", runID, userID).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *HRPayrollRepositoryImpl) FindPayrollRunByPeriod(ctx context.Context, branchID, from, to string) (*db.BunHRPayrollRun, error) {
	var m db.BunHRPayrollRun
	err := r.branchdb.NewSelect(ctx, &m).
		Where("branch_id = ? AND period_start = ? AND period_end = ?", branchID, from, to).
		Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *HRPayrollRepositoryImpl) ListPayrollRuns(ctx context.Context, branchID string) ([]*db.BunHRPayrollRun, error) {
	var out []*db.BunHRPayrollRun
	err := r.branchdb.NewSelect(ctx, &out).
		Where("branch_id = ?", branchID).
		Order("period_start DESC").
		Scan(ctx)
	return out, err
}

func (r *HRPayrollRepositoryImpl) UpdatePayrollRun(ctx context.Context, m *db.BunHRPayrollRun) (*db.BunHRPayrollRun, error) {
	_, err := r.branchdb.NewUpdate(ctx, m).Where("id = ?", m.ID).Exec(ctx)
	return m, err
}

func (r *HRPayrollRepositoryImpl) DeletePayrollRun(ctx context.Context, branchID, runID string) error {
	_, err := r.branchdb.NewDelete(ctx, (*db.BunHRPayrollRun)(nil)).
		Where("branch_id = ? AND id = ?", branchID, runID).
		Exec(ctx)
	return err
}

func (r *HRPayrollRepositoryImpl) ReplacePayslips(ctx context.Context, runID string, slips []*db.BunHRPayslip) error {
	if _, err := r.branchdb.NewDelete(ctx, (*db.BunHRPayslip)(nil)).Where("run_id = ?", runID).Exec(ctx); err != nil {
		return err
	}
	if len(slips) == 0 {
		return nil
	}
	_, err := r.branchdb.NewInsert(ctx, &slips).Exec(ctx)
	return err
}

func (r *HRPayrollRepositoryImpl) ListPayslips(ctx context.Context, branchID, runID string) ([]*db.BunHRPayslip, error) {
	var out []*db.BunHRPayslip
	err := r.branchdb.NewSelect(ctx, &out).Where("branch_id = ? AND run_id = ?", branchID, runID).Scan(ctx)
	return out, err
}

func (r *HRPayrollRepositoryImpl) ListPayslipsForUser(ctx context.Context, branchID, userID string) ([]*db.BunHRPayslip, error) {
	var out []*db.BunHRPayslip
	err := r.branchdb.NewSelect(ctx, &out).
		Where("branch_id = ? AND user_id = ?", branchID, userID).
		Order("created_at DESC").
		Scan(ctx)
	return out, err
}
