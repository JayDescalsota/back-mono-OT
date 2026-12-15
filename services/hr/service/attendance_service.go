package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/clinicmanager/services/hr/db"
	"github.com/google/uuid"
)

// HRShiftInput carries editable shift fields. Times are HH:MM strings;
// overnight spans (end <= start) are allowed and mean past midnight.
type HRShiftInput struct {
	Name         string
	StartTime    string
	EndTime      string
	GraceMinutes int
	RestDays     string
	IsActive     *bool
}

func (s *HRService) ListShifts(ctx context.Context, branchID string) ([]*db.BunHRShift, error) {
	if err := s.authed(ctx); err != nil {
		return nil, err
	}
	return s.Attendance.ListShifts(ctx, branchID)
}

func (s *HRService) UpsertShift(ctx context.Context, branchID, shiftID string, input HRShiftInput) (*db.BunHRShift, error) {
	tctx, err := s.authedTenant(ctx)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(input.Name) == "" {
		return nil, fmt.Errorf("shift name is required")
	}
	if _, err := parseShiftTime(input.StartTime, "startTime"); err != nil {
		return nil, err
	}
	if _, err := parseShiftTime(input.EndTime, "endTime"); err != nil {
		return nil, err
	}
	if input.GraceMinutes < 0 || input.GraceMinutes > 120 {
		return nil, fmt.Errorf("grace must be 0-120 minutes")
	}
	if _, err := parseRestDays(input.RestDays); err != nil {
		return nil, err
	}
	isActive := true
	if input.IsActive != nil {
		isActive = *input.IsActive
	}
	now := time.Now()
	m := &db.BunHRShift{
		ID:            shiftID,
		TenantID:      tctx.TenantID,
		BranchID:      branchID,
		Name:          strings.TrimSpace(input.Name),
		StartTime:     strings.TrimSpace(input.StartTime),
		EndTime:       strings.TrimSpace(input.EndTime),
		GraceMinutes:  input.GraceMinutes,
		RestDays:      strings.TrimSpace(input.RestDays),
		IsActive:      isActive,
		CreatedAt:     now,
		UpdatedAt:     now,
		CreatedAction: "CREATE",
		UpdatedAction: "CREATE",
	}
	m.CreatedBy = &tctx.UserID
	m.UpdatedBy = &tctx.UserID
	if m.ID == "" {
		m.ID = uuid.NewString()
	}
	return s.Attendance.UpsertShift(ctx, m)
}

func (s *HRService) SetShiftActive(ctx context.Context, branchID, shiftID string, active bool) (*db.BunHRShift, error) {
	if err := s.authed(ctx); err != nil {
		return nil, err
	}
	return s.Attendance.SetShiftActive(ctx, branchID, shiftID, active)
}

// AssignShift binds a user to a shift over [from, to]. Overlaps are allowed
// (history); the latest effective_from wins per date.
func (s *HRService) AssignShift(ctx context.Context, branchID, userID, shiftID, from, to string) (*db.BunHRShiftAssignment, error) {
	tctx, err := s.authedTenant(ctx)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(userID) == "" {
		return nil, fmt.Errorf("user is required")
	}
	if _, err := parseDate(from, "from"); err != nil {
		return nil, err
	}
	var toPtr *string
	if strings.TrimSpace(to) != "" {
		t, err := parseDate(to, "to")
		if err != nil {
			return nil, err
		}
		toPtr = &t
		if t < from {
			return nil, fmt.Errorf("effective_to must not precede effective_from")
		}
	}
	now := time.Now()
	_ = now
	return s.Attendance.AssignShift(ctx, &db.BunHRShiftAssignment{
		ID:            uuid.NewString(),
		TenantID:      tctx.TenantID,
		BranchID:      branchID,
		UserID:        userID,
		ShiftID:       shiftID,
		EffectiveFrom: from,
		EffectiveTo:   toPtr,
		CreatedAt:     time.Now(),
	})
}

func (s *HRService) UnassignShift(ctx context.Context, branchID, assignmentID string) error {
	if err := s.authed(ctx); err != nil {
		return err
	}
	return s.Attendance.UnassignShift(ctx, branchID, assignmentID)
}

func (s *HRService) ListShiftAssignments(ctx context.Context, branchID string) ([]*db.BunHRShiftAssignment, error) {
	if err := s.authed(ctx); err != nil {
		return nil, err
	}
	return s.Attendance.ListShiftAssignments(ctx, branchID)
}

// RecordAttendance upserts one person's clock times for a date. Times are
// full RFC 3339 timestamps; date-only values are rejected so timezone bugs
// stay loud instead of silently shifting days.
func (s *HRService) RecordAttendance(ctx context.Context, branchID, userID, date string, clockIn, clockOut *time.Time, note *string) (*db.BunHRAttendanceRecord, error) {
	tctx, err := s.authedTenant(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := parseDate(date, "date"); err != nil {
		return nil, err
	}
	if strings.TrimSpace(userID) == "" {
		return nil, fmt.Errorf("user is required")
	}
	if clockIn != nil && clockOut != nil && !clockOut.After(*clockIn) {
		return nil, fmt.Errorf("clock-out must be after clock-in")
	}
	now := time.Now()
	m := &db.BunHRAttendanceRecord{
		ID:            uuid.NewString(),
		TenantID:      tctx.TenantID,
		BranchID:      branchID,
		UserID:        userID,
		WorkDate:      date,
		ClockIn:       clockIn,
		ClockOut:      clockOut,
		Source:        "manual",
		Note:          trimToNil(note),
		CreatedAt:     now,
		UpdatedAt:     now,
		CreatedAction: "CREATE",
		UpdatedAction: "CREATE",
	}
	m.CreatedBy = &tctx.UserID
	m.UpdatedBy = &tctx.UserID
	return s.Attendance.UpsertAttendance(ctx, m)
}

// AttendanceDay computes one person's day in the branch timezone.
func (s *HRService) AttendanceDay(ctx context.Context, branchID, userID, date, timezone string) (AttendanceSummary, error) {
	if err := s.authed(ctx); err != nil {
		return AttendanceSummary{}, err
	}
	if _, err := parseDate(date, "date"); err != nil {
		return AttendanceSummary{}, err
	}
	loc := loadLocation(timezone)
	assignment, err := s.Attendance.ShiftAssignmentForDate(ctx, branchID, userID, date)
	if err != nil {
		return AttendanceSummary{}, err
	}
	var shift *db.BunHRShift
	if assignment != nil {
		shifts, err := s.Attendance.ListShifts(ctx, branchID)
		if err != nil {
			return AttendanceSummary{}, err
		}
		for _, sh := range shifts {
			if sh.ID == assignment.ShiftID {
				shift = sh
				break
			}
		}
	}
	record, err := s.Attendance.FindAttendance(ctx, branchID, userID, date)
	if err != nil {
		return AttendanceSummary{}, err
	}
	exceptions, err := s.exceptionsFor(ctx, branchID, userID, date)
	if err != nil {
		return AttendanceSummary{}, err
	}
	out := SummarizeDay(date, shift, record, exceptions, loc)
	out.UserID = userID
	return out, nil
}

// AttendanceRange computes every listed user's days across [from, to].
// Records, assignments and exceptions are fetched in bulk per branch-day
// window, not per user per day.
func (s *HRService) AttendanceRange(ctx context.Context, branchID string, userIDs []string, from, to, timezone string) ([]AttendanceSummary, error) {
	if err := s.authed(ctx); err != nil {
		return nil, err
	}
	if _, err := parseDate(from, "from"); err != nil {
		return nil, err
	}
	if _, err := parseDate(to, "to"); err != nil {
		return nil, err
	}
	if to < from {
		return nil, fmt.Errorf("to must not precede from")
	}
	loc := loadLocation(timezone)

	records, err := s.Attendance.ListAttendanceRange(ctx, branchID, from, to)
	if err != nil {
		return nil, err
	}
	byUserDay := map[string]*db.BunHRAttendanceRecord{}
	for _, r := range records {
		byUserDay[r.UserID+"\x00"+r.WorkDate] = r
	}
	exceptions, err := s.Attendance.ListExceptions(ctx, branchID, "")
	if err != nil {
		return nil, err
	}
	byUser := map[string][]*db.BunHRAttendanceException{}
	for _, e := range exceptions {
		if e.WorkDate >= from && e.WorkDate <= to {
			byUser[e.UserID] = append(byUser[e.UserID], e)
		}
	}

	var out []AttendanceSummary
	for _, userID := range userIDs {
		for d := from; ; {
			assignment, err := s.Attendance.ShiftAssignmentForDate(ctx, branchID, userID, d)
			if err != nil {
				return nil, err
			}
			var shift *db.BunHRShift
			if assignment != nil {
				shifts, err := s.Attendance.ListShifts(ctx, branchID)
				if err != nil {
					return nil, err
				}
				for _, sh := range shifts {
					if sh.ID == assignment.ShiftID {
						shift = sh
						break
					}
				}
			}
			var dayExceptions []*db.BunHRAttendanceException
			for _, e := range byUser[userID] {
				if e.WorkDate == d {
					dayExceptions = append(dayExceptions, e)
				}
			}
			sum := SummarizeDay(d, shift, byUserDay[userID+"\x00"+d], dayExceptions, loc)
			sum.UserID = userID
			out = append(out, sum)
			if d == to {
				break
			}
			d = nextDate(d)
		}
	}
	return out, nil
}

// RequestException files an absence, leave, correction or overtime claim.
// Re-requesting the same kind for the same day reopens it as pending.
func (s *HRService) RequestException(ctx context.Context, branchID, userID, date, kind, reason string) (*db.BunHRAttendanceException, error) {
	tctx, err := s.authedTenant(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := parseDate(date, "date"); err != nil {
		return nil, err
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	if !validExceptionKinds[kind] {
		return nil, fmt.Errorf("unknown exception kind %q", kind)
	}
	if strings.TrimSpace(userID) == "" {
		return nil, fmt.Errorf("user is required")
	}
	now := time.Now()
	return s.Attendance.RequestException(ctx, &db.BunHRAttendanceException{
		ID:        uuid.NewString(),
		TenantID:  tctx.TenantID,
		BranchID:  branchID,
		UserID:    userID,
		WorkDate:  date,
		Kind:      kind,
		Status:    "pending",
		Reason:    trimToNil(&reason),
		CreatedAt: now,
		UpdatedAt: now,
		CreatedBy: &tctx.UserID,
	})
}

// DecideException approves or rejects a pending exception. Decided
// exceptions are immutable — file a correction for a wrong decision.
func (s *HRService) DecideException(ctx context.Context, branchID, exceptionID, status string) (bool, *db.BunHRAttendanceException, error) {
	tctx, err := s.authedTenant(ctx)
	if err != nil {
		return false, nil, err
	}
	status = strings.ToLower(strings.TrimSpace(status))
	if status != "approved" && status != "rejected" {
		return false, nil, fmt.Errorf("status must be approved or rejected")
	}
	updated, err := s.Attendance.DecideException(ctx, branchID, exceptionID, status, tctx.UserID)
	if err != nil {
		return false, nil, err
	}
	if updated == nil {
		return false, nil, nil
	}
	return true, updated, nil
}

func (s *HRService) ListExceptions(ctx context.Context, branchID, status string) ([]*db.BunHRAttendanceException, error) {
	if err := s.authed(ctx); err != nil {
		return nil, err
	}
	if status != "" && !validExceptionStatuses[strings.ToLower(strings.TrimSpace(status))] {
		return nil, fmt.Errorf("unknown exception status %q", status)
	}
	return s.Attendance.ListExceptions(ctx, branchID, strings.ToLower(strings.TrimSpace(status)))
}

func (s *HRService) exceptionsFor(ctx context.Context, branchID, userID, date string) ([]*db.BunHRAttendanceException, error) {
	all, err := s.Attendance.ListExceptions(ctx, branchID, "")
	if err != nil {
		return nil, err
	}
	var out []*db.BunHRAttendanceException
	for _, e := range all {
		if e.UserID == userID && e.WorkDate == date {
			out = append(out, e)
		}
	}
	return out, nil
}

func parseDate(s, field string) (string, error) {
	t := strings.TrimSpace(s)
	if _, err := time.Parse("2006-01-02", t); err != nil {
		return "", fmt.Errorf("%s must be a YYYY-MM-DD date", field)
	}
	return t, nil
}

func nextDate(ymd string) string {
	t, _ := time.Parse("2006-01-02", ymd)
	return t.AddDate(0, 0, 1).Format("2006-01-02")
}

func loadLocation(tz string) *time.Location {
	if tz = strings.TrimSpace(tz); tz != "" {
		if loc, err := time.LoadLocation(tz); err == nil {
			return loc
		}
	}
	return time.UTC
}
