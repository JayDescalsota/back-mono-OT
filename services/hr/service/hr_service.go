package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/clinicmanager/services/hr/db"
	"github.com/clinicmanager/services/hr/repository"
	sharedCtx "github.com/clinicmanager/shared/context"
	"github.com/google/uuid"
)

// Employment types and statuses accepted by UpsertStaffProfile /
// SetStaffStatus. Kept as a closed set so typos fail loudly instead of
// silently fragmenting the roster.
var (
	validEmploymentTypes = map[string]bool{
		"full-time": true, "part-time": true, "contract": true, "temporary": true,
	}
	validStatuses = map[string]bool{
		"active": true, "on_leave": true, "terminated": true,
	}
)

// HRStaffProfileInput carries the editable employment facts of one roster row.
// Dates are YYYY-MM-DD strings; empty means "leave unchanged" for updates.
type HRStaffInput struct {
	UserID          string
	EmployeeNo      *string
	JobTitle        *string
	EmploymentType  *string
	HireDate        *string
	TerminationDate *string
	Status          *string
}

type HRService struct {
	Repo       repository.HRRepository
	Attendance repository.HRAttendanceRepository
	Payroll    repository.HRPayrollRepository
}

func NewHRService(repo repository.HRRepository, attendance repository.HRAttendanceRepository, payroll repository.HRPayrollRepository) *HRService {
	return &HRService{Repo: repo, Attendance: attendance, Payroll: payroll}
}

// authed rejects anonymous callers; every HR read needs a login.
func (s *HRService) authed(ctx context.Context) error {
	if sharedCtx.FromContext(ctx).UserID == "" {
		return fmt.Errorf("user not authenticated")
	}
	return nil
}

// authedTenant additionally requires a tenant context for writes.
func (s *HRService) authedTenant(ctx context.Context) (sharedCtx.TenantCtx, error) {
	tctx := sharedCtx.FromContext(ctx)
	if tctx.UserID == "" {
		return tctx, fmt.Errorf("user not authenticated")
	}
	if tctx.TenantID == "" {
		return tctx, fmt.Errorf("tenant not identified")
	}
	return tctx, nil
}

// ListStaffProfiles returns every employment record on a branch.
func (s *HRService) ListStaffProfiles(ctx context.Context, branchID string) ([]*db.BunHRStaffProfile, error) {
	tctx := sharedCtx.FromContext(ctx)
	if tctx.UserID == "" {
		return nil, fmt.Errorf("user not authenticated")
	}
	return s.Repo.ListStaffProfiles(ctx, branchID)
}

// GetStaffProfile returns one person's employment record on a branch,
// or nil when HR has never enrolled them there.
func (s *HRService) GetStaffProfile(ctx context.Context, branchID, userID string) (*db.BunHRStaffProfile, error) {
	tctx := sharedCtx.FromContext(ctx)
	if tctx.UserID == "" {
		return nil, fmt.Errorf("user not authenticated")
	}
	return s.Repo.FindStaffProfile(ctx, branchID, userID)
}

// IsEnrolled reports whether HR has an ACTIVE employment record for a user
// on a branch. Clinic assignment flows consult this: HR enrollment is the
// prerequisite for operating on a branch.
func (s *HRService) IsEnrolled(ctx context.Context, branchID, userID string) (bool, error) {
	m, err := s.Repo.FindStaffProfile(ctx, branchID, userID)
	if err != nil || m == nil {
		return false, err
	}
	return m.Status == "active", nil
}

// UpsertStaffProfile creates or replaces one roster row. New rows default to
// active; the HR-app gate lives in the resolver (RequireHRApp), not here.
func (s *HRService) UpsertStaffProfile(ctx context.Context, branchID string, input HRStaffInput) (*db.BunHRStaffProfile, error) {
	tctx := sharedCtx.FromContext(ctx)
	if tctx.UserID == "" {
		return nil, fmt.Errorf("user not authenticated")
	}
	if tctx.TenantID == "" {
		return nil, fmt.Errorf("tenant not identified")
	}
	if strings.TrimSpace(input.UserID) == "" {
		return nil, fmt.Errorf("user is required")
	}

	employmentType := "full-time"
	if input.EmploymentType != nil {
		employmentType = strings.ToLower(strings.TrimSpace(*input.EmploymentType))
		if !validEmploymentTypes[employmentType] {
			return nil, fmt.Errorf("unknown employment type %q", *input.EmploymentType)
		}
	}
	status := "active"
	if input.Status != nil {
		status = strings.ToLower(strings.TrimSpace(*input.Status))
		if !validStatuses[status] {
			return nil, fmt.Errorf("unknown status %q", *input.Status)
		}
	}
	hireDate, err := parseOptionalDate(input.HireDate, "hireDate")
	if err != nil {
		return nil, err
	}
	terminationDate, err := parseOptionalDate(input.TerminationDate, "terminationDate")
	if err != nil {
		return nil, err
	}

	now := time.Now()
	m := &db.BunHRStaffProfile{
		ID:              uuid.NewString(),
		TenantID:        tctx.TenantID,
		BranchID:        branchID,
		UserID:          input.UserID,
		EmployeeNo:      trimToNil(input.EmployeeNo),
		JobTitle:        trimToNil(input.JobTitle),
		EmploymentType:  employmentType,
		HireDate:        hireDate,
		TerminationDate: terminationDate,
		Status:          status,
		CreatedAt:       now,
		UpdatedAt:       now,
		CreatedAction:   "CREATE",
		UpdatedAction:   "CREATE",
	}
	m.CreatedBy = &tctx.UserID
	m.UpdatedBy = &tctx.UserID
	return s.Repo.UpsertStaffProfile(ctx, m)
}

// SetStaffStatus moves one roster row between active, on_leave and
// terminated. Termination-date bookkeeping is the caller's job; the roster
// sync side effects (suspending clinic access) are orchestrated by the
// resolver, which sees both the HR and tenant services.
func (s *HRService) SetStaffStatus(ctx context.Context, branchID, userID, status string) (*db.BunHRStaffProfile, error) {
	tctx := sharedCtx.FromContext(ctx)
	if tctx.UserID == "" {
		return nil, fmt.Errorf("user not authenticated")
	}
	status = strings.ToLower(strings.TrimSpace(status))
	if !validStatuses[status] {
		return nil, fmt.Errorf("unknown status %q", status)
	}
	return s.Repo.SetStaffProfileStatus(ctx, branchID, userID, status)
}

func trimToNil(s *string) *string {
	if s == nil {
		return nil
	}
	if t := strings.TrimSpace(*s); t != "" {
		return &t
	}
	return nil
}

// parseOptionalDate accepts empty (nil → NULL) or a YYYY-MM-DD calendar date.
func parseOptionalDate(s *string, field string) (*string, error) {
	if s == nil {
		return nil, nil
	}
	t := strings.TrimSpace(*s)
	if t == "" {
		return nil, nil
	}
	if _, err := time.Parse("2006-01-02", t); err != nil {
		return nil, fmt.Errorf("%s must be a YYYY-MM-DD date", field)
	}
	return &t, nil
}
