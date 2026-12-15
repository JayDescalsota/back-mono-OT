package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/clinicmanager/services/hr/db"
	shareddb "github.com/clinicmanager/shared/db"
	"github.com/google/uuid"
	bun "github.com/uptrace/bun"
)

// errAlreadyDecided guards double decisions: an approved/rejected exception
// is immutable — file a correction instead.
var errAlreadyDecided = errors.New("exception has already been decided")

// HRAttendanceRepository is the database boundary for shifts, assignments,
// attendance records and exceptions. Every method is branch-scoped.
type HRAttendanceRepository interface {
	ListShifts(ctx context.Context, branchID string) ([]*db.BunHRShift, error)
	UpsertShift(ctx context.Context, m *db.BunHRShift) (*db.BunHRShift, error)
	SetShiftActive(ctx context.Context, branchID, shiftID string, active bool) (*db.BunHRShift, error)
	AssignShift(ctx context.Context, m *db.BunHRShiftAssignment) (*db.BunHRShiftAssignment, error)
	UnassignShift(ctx context.Context, branchID, assignmentID string) error
	ShiftAssignmentForDate(ctx context.Context, branchID, userID, date string) (*db.BunHRShiftAssignment, error)
	ListShiftAssignments(ctx context.Context, branchID string) ([]*db.BunHRShiftAssignment, error)
	FindAttendance(ctx context.Context, branchID, userID, date string) (*db.BunHRAttendanceRecord, error)
	ListAttendanceRange(ctx context.Context, branchID, from, to string) ([]*db.BunHRAttendanceRecord, error)
	UpsertAttendance(ctx context.Context, m *db.BunHRAttendanceRecord) (*db.BunHRAttendanceRecord, error)
	RequestException(ctx context.Context, m *db.BunHRAttendanceException) (*db.BunHRAttendanceException, error)
	DecideException(ctx context.Context, branchID, exceptionID, status, decidedBy string) (*db.BunHRAttendanceException, error)
	ListExceptions(ctx context.Context, branchID, status string) ([]*db.BunHRAttendanceException, error)
}

type HRAttendanceRepositoryImpl struct {
	branchdb *shareddb.ScopedDB
	tenantdb *shareddb.ScopedDB
	alldb    *shareddb.ScopedDB
	raw      *bun.DB
}

func NewHRAttendanceRepository(dbs *shareddb.DBSet) *HRAttendanceRepositoryImpl {
	return &HRAttendanceRepositoryImpl{
		branchdb: dbs.BranchDB,
		tenantdb: dbs.TenantDB,
		alldb:    dbs.AllDB,
		raw:      dbs.AllDB.Raw(),
	}
}

func (r *HRAttendanceRepositoryImpl) ListShifts(ctx context.Context, branchID string) ([]*db.BunHRShift, error) {
	var out []*db.BunHRShift
	err := r.branchdb.NewSelect(ctx, &out).Where("branch_id = ?", branchID).Order("name ASC").Scan(ctx)
	return out, err
}

func (r *HRAttendanceRepositoryImpl) UpsertShift(ctx context.Context, m *db.BunHRShift) (*db.BunHRShift, error) {
	if m.ID == "" {
		m.ID = uuid.NewString()
		_, err := r.branchdb.NewInsert(ctx, m).Exec(ctx)
		return m, err
	}
	existing, err := r.findShift(ctx, m.BranchID, m.ID)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		// Explicit id that does not exist yet: insert as-is (idempotent
		// retry of a create whose response was lost).
		_, err := r.branchdb.NewInsert(ctx, m).Exec(ctx)
		return m, err
	}
	existing.Name = m.Name
	existing.StartTime = m.StartTime
	existing.EndTime = m.EndTime
	existing.GraceMinutes = m.GraceMinutes
	existing.RestDays = m.RestDays
	existing.IsActive = m.IsActive
	_, err = r.branchdb.NewUpdate(ctx, existing).Where("id = ?", existing.ID).Exec(ctx)
	return existing, err
}

func (r *HRAttendanceRepositoryImpl) findShift(ctx context.Context, branchID, id string) (*db.BunHRShift, error) {
	var m db.BunHRShift
	err := r.branchdb.NewSelect(ctx, &m).Where("branch_id = ? AND id = ?", branchID, id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *HRAttendanceRepositoryImpl) SetShiftActive(ctx context.Context, branchID, shiftID string, active bool) (*db.BunHRShift, error) {
	existing, err := r.findShift(ctx, branchID, shiftID)
	if err != nil || existing == nil {
		return existing, err
	}
	existing.IsActive = active
	_, err = r.branchdb.NewUpdate(ctx, existing).Where("id = ?", existing.ID).Exec(ctx)
	return existing, err
}

func (r *HRAttendanceRepositoryImpl) AssignShift(ctx context.Context, m *db.BunHRShiftAssignment) (*db.BunHRShiftAssignment, error) {
	_, err := r.branchdb.NewInsert(ctx, m).Exec(ctx)
	return m, err
}

func (r *HRAttendanceRepositoryImpl) UnassignShift(ctx context.Context, branchID, assignmentID string) error {
	_, err := r.branchdb.NewDelete(ctx, (*db.BunHRShiftAssignment)(nil)).
		Where("branch_id = ? AND id = ?", branchID, assignmentID).
		Exec(ctx)
	return err
}

// ShiftAssignmentForDate returns the effective assignment for a date: the
// row with the latest effective_from on or before the date whose
// effective_to is empty or covers the date.
func (r *HRAttendanceRepositoryImpl) ShiftAssignmentForDate(ctx context.Context, branchID, userID, date string) (*db.BunHRShiftAssignment, error) {
	var m db.BunHRShiftAssignment
	err := r.branchdb.NewSelect(ctx, &m).
		Where("branch_id = ? AND user_id = ?", branchID, userID).
		Where("effective_from <= ?", date).
		Where("(effective_to IS NULL OR effective_to >= ?)", date).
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

func (r *HRAttendanceRepositoryImpl) ListShiftAssignments(ctx context.Context, branchID string) ([]*db.BunHRShiftAssignment, error) {
	var out []*db.BunHRShiftAssignment
	err := r.branchdb.NewSelect(ctx, &out).Where("branch_id = ?", branchID).Order("effective_from DESC").Scan(ctx)
	return out, err
}

func (r *HRAttendanceRepositoryImpl) FindAttendance(ctx context.Context, branchID, userID, date string) (*db.BunHRAttendanceRecord, error) {
	var m db.BunHRAttendanceRecord
	err := r.branchdb.NewSelect(ctx, &m).
		Where("branch_id = ? AND user_id = ? AND work_date = ?", branchID, userID, date).
		Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *HRAttendanceRepositoryImpl) ListAttendanceRange(ctx context.Context, branchID, from, to string) ([]*db.BunHRAttendanceRecord, error) {
	var out []*db.BunHRAttendanceRecord
	err := r.branchdb.NewSelect(ctx, &out).
		Where("branch_id = ? AND work_date >= ? AND work_date <= ?", branchID, from, to).
		Order("work_date ASC").
		Scan(ctx)
	return out, err
}

func (r *HRAttendanceRepositoryImpl) UpsertAttendance(ctx context.Context, m *db.BunHRAttendanceRecord) (*db.BunHRAttendanceRecord, error) {
	_, err := r.branchdb.NewInsert(ctx, m).
		On("CONFLICT (tenant_id, branch_id, user_id, work_date) DO UPDATE SET clock_in = EXCLUDED.clock_in, clock_out = EXCLUDED.clock_out, shift_id = EXCLUDED.shift_id, source = EXCLUDED.source, note = EXCLUDED.note, updated_at = now(), updated_by = EXCLUDED.updated_by, updated_action = EXCLUDED.updated_action").
		Exec(ctx)
	if err != nil {
		return nil, err
	}
	return r.FindAttendance(ctx, m.BranchID, m.UserID, m.WorkDate)
}

func (r *HRAttendanceRepositoryImpl) RequestException(ctx context.Context, m *db.BunHRAttendanceException) (*db.BunHRAttendanceException, error) {
	_, err := r.branchdb.NewInsert(ctx, m).
		On("CONFLICT (tenant_id, branch_id, user_id, work_date, kind) DO UPDATE SET reason = EXCLUDED.reason, status = 'pending', decided_by = NULL, decided_at = NULL, updated_at = now()").
		Exec(ctx)
	if err != nil {
		return nil, err
	}
	return r.findException(ctx, m.BranchID, m.UserID, m.WorkDate, m.Kind)
}

func (r *HRAttendanceRepositoryImpl) findException(ctx context.Context, branchID, userID, date, kind string) (*db.BunHRAttendanceException, error) {
	var m db.BunHRAttendanceException
	err := r.branchdb.NewSelect(ctx, &m).
		Where("branch_id = ? AND user_id = ? AND work_date = ? AND kind = ?", branchID, userID, date, kind).
		Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *HRAttendanceRepositoryImpl) DecideException(ctx context.Context, branchID, exceptionID, status, decidedBy string) (*db.BunHRAttendanceException, error) {
	var m db.BunHRAttendanceException
	err := r.branchdb.NewSelect(ctx, &m).Where("branch_id = ? AND id = ?", branchID, exceptionID).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	if m.Status != "pending" {
		return nil, errAlreadyDecided
	}
	m.Status = status
	m.DecidedBy = &decidedBy
	now := time.Now().UTC()
	m.DecidedAt = &now
	_, err = r.branchdb.NewUpdate(ctx, &m).Where("id = ?", m.ID).Exec(ctx)
	return &m, err
}

func (r *HRAttendanceRepositoryImpl) ListExceptions(ctx context.Context, branchID, status string) ([]*db.BunHRAttendanceException, error) {
	q := r.branchdb.NewSelect(ctx, (*db.BunHRAttendanceException)(nil)).Where("branch_id = ?", branchID)
	var out []*db.BunHRAttendanceException
	if status != "" {
		q = q.Where("status = ?", status)
	}
	err := q.Order("work_date DESC").Scan(ctx, &out)
	return out, err
}
