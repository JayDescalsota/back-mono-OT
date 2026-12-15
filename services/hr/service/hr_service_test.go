package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/clinicmanager/services/hr/db"
	"github.com/clinicmanager/services/hr/repository"
	sharedCtx "github.com/clinicmanager/shared/context"
)

type fakeHRRepo struct {
	profiles map[string]*db.BunHRStaffProfile // key: branchID + "\x00" + userID
	upserted []*db.BunHRStaffProfile
	statuses [][3]string
}

func (f *fakeHRRepo) key(branchID, userID string) string {
	return branchID + "\x00" + userID
}

func (f *fakeHRRepo) FindStaffProfile(ctx context.Context, branchID, userID string) (*db.BunHRStaffProfile, error) {
	return f.profiles[f.key(branchID, userID)], nil
}

func (f *fakeHRRepo) ListStaffProfiles(ctx context.Context, branchID string) ([]*db.BunHRStaffProfile, error) {
	return nil, nil
}

func (f *fakeHRRepo) UpsertStaffProfile(ctx context.Context, m *db.BunHRStaffProfile) (*db.BunHRStaffProfile, error) {
	if f.profiles == nil {
		f.profiles = map[string]*db.BunHRStaffProfile{}
	}
	f.profiles[f.key(m.BranchID, m.UserID)] = m
	f.upserted = append(f.upserted, m)
	return m, nil
}

func (f *fakeHRRepo) SetStaffProfileStatus(ctx context.Context, branchID, userID, status string) (*db.BunHRStaffProfile, error) {
	m := f.profiles[f.key(branchID, userID)]
	if m == nil {
		return nil, nil
	}
	m.Status = status
	f.statuses = append(f.statuses, [3]string{branchID, userID, status})
	return m, nil
}

var _ repository.HRRepository = (*fakeHRRepo)(nil)

// stubPayrollRepo stands in for the payroll repository in non-payroll tests.
type stubPayrollRepo struct {
	repository.HRPayrollRepository
}

type fakeAttendanceRepo struct {
	repository.HRAttendanceRepository
	shifts     []*db.BunHRShift
	assignFor  map[string]*db.BunHRShiftAssignment // key branch + "\x00" + user + "\x00" + date
	records    []*db.BunHRAttendanceRecord
	exceptions []*db.BunHRAttendanceException
}

func (f *fakeAttendanceRepo) ListShifts(ctx context.Context, branchID string) ([]*db.BunHRShift, error) {
	return f.shifts, nil
}

func (f *fakeAttendanceRepo) ShiftAssignmentForDate(ctx context.Context, branchID, userID, date string) (*db.BunHRShiftAssignment, error) {
	return f.assignFor[branchID+"\x00"+userID+"\x00"+date], nil
}

func (f *fakeAttendanceRepo) ListAttendanceRange(ctx context.Context, branchID, from, to string) ([]*db.BunHRAttendanceRecord, error) {
	return f.records, nil
}

func (f *fakeAttendanceRepo) ListExceptions(ctx context.Context, branchID, status string) ([]*db.BunHRAttendanceException, error) {
	return f.exceptions, nil
}

type fakePayrollRepo struct {
	repository.HRPayrollRepository
	structure *db.BunHRSalaryStructure
}

func (f *fakePayrollRepo) StructureForDate(ctx context.Context, branchID, userID, date string) (*db.BunHRSalaryStructure, error) {
	return f.structure, nil
}

// stubAttendanceRepo satisfies the attendance repository for tests that only
// exercise staff logic; attendance tests below use the sqlmock variant.
type stubAttendanceRepo struct {
	repository.HRAttendanceRepository
}

func newSvc(f *fakeHRRepo) *HRService {
	return NewHRService(f, stubAttendanceRepo{}, stubPayrollRepo{})
}

func strptr(s string) *string { return &s }

func hrCtx() context.Context {
	ctx := sharedCtx.SetUserID(context.Background(), "caller-1")
	return sharedCtx.SetTenantID(ctx, "tenant-1")
}

func TestUpsertStaffProfileStampsScopeAndDefaults(t *testing.T) {
	f := &fakeHRRepo{}
	svc := newSvc(f)

	got, err := svc.UpsertStaffProfile(hrCtx(), "b1", HRStaffInput{UserID: "u1", JobTitle: strptr("Therapist")})
	if err != nil {
		t.Fatalf("UpsertStaffProfile: %v", err)
	}
	if got.TenantID != "tenant-1" || got.BranchID != "b1" || got.UserID != "u1" {
		t.Fatalf("scope stamped wrong: %+v", got)
	}
	if got.EmploymentType != "full-time" || got.Status != "active" {
		t.Fatalf("defaults wrong: %+v", got)
	}
	if got.CreatedBy == nil || *got.CreatedBy != "caller-1" {
		t.Fatalf("actor missing: %+v", got)
	}
}

func TestUpsertStaffProfileRejectsBadEnums(t *testing.T) {
	f := &fakeHRRepo{}
	svc := newSvc(f)

	if _, err := svc.UpsertStaffProfile(hrCtx(), "b1", HRStaffInput{UserID: "u1", EmploymentType: strptr("owner")}); err == nil {
		t.Fatal("expected error for unknown employment type")
	}
	if _, err := svc.UpsertStaffProfile(hrCtx(), "b1", HRStaffInput{UserID: "u1", Status: strptr("ghost")}); err == nil {
		t.Fatal("expected error for unknown status")
	}
	if _, err := svc.UpsertStaffProfile(hrCtx(), "b1", HRStaffInput{UserID: "u1", HireDate: strptr("not-a-date")}); err == nil {
		t.Fatal("expected error for malformed hire date")
	}
}

func TestUpsertStaffProfileRequiresAuthAndTenant(t *testing.T) {
	f := &fakeHRRepo{}
	svc := newSvc(f)

	if _, err := svc.UpsertStaffProfile(context.Background(), "b1", HRStaffInput{UserID: "u1"}); err == nil {
		t.Fatal("expected error without authentication")
	}
	ctx := sharedCtx.SetUserID(context.Background(), "caller-1")
	if _, err := svc.UpsertStaffProfile(ctx, "b1", HRStaffInput{UserID: "u1"}); err == nil {
		t.Fatal("expected error without tenant context")
	}
}

func TestIsEnrolledOnlyCountsActive(t *testing.T) {
	f := &fakeHRRepo{profiles: map[string]*db.BunHRStaffProfile{
		"b1\x00u-active":     {BranchID: "b1", UserID: "u-active", Status: "active"},
		"b1\x00u-leave":      {BranchID: "b1", UserID: "u-leave", Status: "on_leave"},
		"b1\x00u-terminated": {BranchID: "b1", UserID: "u-terminated", Status: "terminated"},
	}}
	svc := newSvc(f)

	ok, err := svc.IsEnrolled(hrCtx(), "b1", "u-active")
	if err != nil || !ok {
		t.Fatalf("active enrollment should count: %v %v", ok, err)
	}
	for _, u := range []string{"u-leave", "u-terminated", "u-unknown"} {
		ok, err := svc.IsEnrolled(hrCtx(), "b1", u)
		if err != nil || ok {
			t.Fatalf("non-active enrollment must not count (%s): %v %v", u, ok, err)
		}
	}
}

func TestSetStaffStatusValidates(t *testing.T) {
	f := &fakeHRRepo{profiles: map[string]*db.BunHRStaffProfile{
		"b1\x00u1": {BranchID: "b1", UserID: "u1", Status: "active"},
	}}
	svc := newSvc(f)

	got, err := svc.SetStaffStatus(hrCtx(), "b1", "u1", "terminated")
	if err != nil || got.Status != "terminated" {
		t.Fatalf("status change failed: %+v %v", got, err)
	}
	if _, err := svc.SetStaffStatus(hrCtx(), "b1", "u1", "ghost"); err == nil {
		t.Fatal("expected error for unknown status")
	}
	if !strings.Contains(f.statuses[0][2], "terminated") {
		t.Fatalf("status change not persisted: %+v", f.statuses)
	}
}

func timePtr(h, m int) *time.Time {
	t := time.Date(2026, 1, 15, h, m, 0, 0, time.UTC)
	return &t
}

func TestSummarizeDayCoversCoreCases(t *testing.T) {
	shift := &db.BunHRShift{ID: "s1", Name: "Day", StartTime: "09:00", EndTime: "18:00", GraceMinutes: 15, IsActive: true}
	loc := time.UTC

	t.Run("present on time", func(t *testing.T) {
		rec := &db.BunHRAttendanceRecord{ClockIn: timePtr(8, 55), ClockOut: timePtr(18, 5)}
		got := SummarizeDay("2026-01-15", shift, rec, nil, loc)
		if got.Status != AttendancePresent || got.LateMinutes != 0 {
			t.Fatalf("got %+v", got)
		}
		if got.OvertimeMinutes != 5 {
			t.Fatalf("expected 5m overtime, got %+v", got)
		}
	})

	t.Run("late beyond grace", func(t *testing.T) {
		rec := &db.BunHRAttendanceRecord{ClockIn: timePtr(9, 20), ClockOut: timePtr(18, 0)}
		got := SummarizeDay("2026-01-15", shift, rec, nil, loc)
		if got.Status != AttendanceLate || got.LateMinutes != 5 {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("grace absorbs small lateness", func(t *testing.T) {
		rec := &db.BunHRAttendanceRecord{ClockIn: timePtr(9, 10), ClockOut: timePtr(18, 0)}
		got := SummarizeDay("2026-01-15", shift, rec, nil, loc)
		if got.Status != AttendancePresent || got.LateMinutes != 0 {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("undertime on early out", func(t *testing.T) {
		rec := &db.BunHRAttendanceRecord{ClockIn: timePtr(9, 0), ClockOut: timePtr(17, 0)}
		got := SummarizeDay("2026-01-15", shift, rec, nil, loc)
		if got.Status != AttendancePresent || got.UndertimeMinutes != 60 {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("open when not clocked out", func(t *testing.T) {
		rec := &db.BunHRAttendanceRecord{ClockIn: timePtr(9, 0)}
		got := SummarizeDay("2026-01-15", shift, rec, nil, loc)
		if got.Status != AttendanceOpen {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("absent without record", func(t *testing.T) {
		got := SummarizeDay("2026-01-15", shift, nil, nil, loc)
		if got.Status != AttendanceAbsent {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("no shift assigned", func(t *testing.T) {
		rec := &db.BunHRAttendanceRecord{ClockIn: timePtr(9, 0)}
		got := SummarizeDay("2026-01-15", nil, rec, nil, loc)
		if got.Status != AttendanceNoShift {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("rest day", func(t *testing.T) {
		restShift := &db.BunHRShift{ID: "s2", Name: "Flex", StartTime: "09:00", EndTime: "18:00", RestDays: "Thursday", IsActive: true}
		got := SummarizeDay("2026-01-15", restShift, nil, nil, loc) // 2026-01-15 is a Thursday
		if got.Status != AttendanceRestDay {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("approved leave excuses", func(t *testing.T) {
		exc := &db.BunHRAttendanceException{Kind: "leave", Status: "approved"}
		got := SummarizeDay("2026-01-15", shift, nil, []*db.BunHRAttendanceException{exc}, loc)
		if got.Status != AttendanceOnLeave {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("pending correction flagged but day still computed", func(t *testing.T) {
		exc := &db.BunHRAttendanceException{Kind: "correction", Status: "pending"}
		rec := &db.BunHRAttendanceRecord{ClockIn: timePtr(9, 40), ClockOut: timePtr(18, 0)}
		got := SummarizeDay("2026-01-15", shift, rec, []*db.BunHRAttendanceException{exc}, loc)
		if got.Status != AttendanceLate || !got.HasPendingCorrection {
			t.Fatalf("got %+v", got)
		}
	})
}

func TestSummarizeDayOvernightShift(t *testing.T) {
	shift := &db.BunHRShift{ID: "n1", Name: "Night", StartTime: "22:00", EndTime: "06:00", IsActive: true}
	loc := time.UTC

	t.Run("on time across midnight", func(t *testing.T) {
		in := time.Date(2026, 1, 15, 22, 0, 0, 0, time.UTC)
		out := time.Date(2026, 1, 16, 6, 0, 0, 0, time.UTC)
		rec := &db.BunHRAttendanceRecord{ClockIn: &in, ClockOut: &out}
		got := SummarizeDay("2026-01-15", shift, rec, nil, loc)
		if got.Status != AttendancePresent || got.LateMinutes != 0 || got.OvertimeMinutes != 0 {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("late night arrival and early morning out", func(t *testing.T) {
		in := time.Date(2026, 1, 15, 22, 30, 0, 0, time.UTC)
		out := time.Date(2026, 1, 16, 5, 0, 0, 0, time.UTC)
		rec := &db.BunHRAttendanceRecord{ClockIn: &in, ClockOut: &out}
		got := SummarizeDay("2026-01-15", shift, rec, nil, loc)
		if got.Status != AttendanceLate || got.LateMinutes != 30 {
			t.Fatalf("got %+v", got)
		}
		if got.UndertimeMinutes != 60 {
			t.Fatalf("expected 60m undertime, got %+v", got)
		}
	})
}

func TestRecordAttendanceValidates(t *testing.T) {
	f := &fakeHRRepo{}
	svc := newSvc(f)

	in := time.Date(2026, 1, 15, 9, 0, 0, 0, time.UTC)
	out := time.Date(2026, 1, 15, 8, 0, 0, 0, time.UTC)
	if _, err := svc.RecordAttendance(hrCtx(), "b1", "u1", "2026-01-15", &in, &out, nil); err == nil {
		t.Fatal("expected error when clock-out precedes clock-in")
	}
	if _, err := svc.RecordAttendance(hrCtx(), "b1", "u1", "15-01-2026", &in, nil, nil); err == nil {
		t.Fatal("expected error for malformed date")
	}
}

func TestDecideExceptionValidates(t *testing.T) {
	f := &fakeHRRepo{}
	svc := newSvc(f)

	if _, _, err := svc.DecideException(hrCtx(), "b1", "e1", "maybe"); err == nil {
		t.Fatal("expected error for unknown decision")
	}
}

func computeTestSetup() (*HRService, *fakeAttendanceRepo) {
	shift := &db.BunHRShift{ID: "s1", Name: "Day", StartTime: "09:00", EndTime: "18:00", GraceMinutes: 15, IsActive: true}
	att := &fakeAttendanceRepo{
		shifts: []*db.BunHRShift{shift},
		assignFor: map[string]*db.BunHRShiftAssignment{
			"b1\x00u1\x002026-01-12": {ShiftID: "s1"},
			"b1\x00u1\x002026-01-13": {ShiftID: "s1"},
			"b1\x00u1\x002026-01-14": {ShiftID: "s1"},
			"b1\x00u1\x002026-01-15": {ShiftID: "s1"},
			"b1\x00u1\x002026-01-16": {ShiftID: "s1"},
		},
	}
	// 2026-01-12..16 are Mon–Fri. Clock 9:00–18:00 UTC every day.
	for _, day := range []string{"2026-01-12", "2026-01-13", "2026-01-14", "2026-01-15", "2026-01-16"} {
		in := time.Date(2026, 1, 15, 9, 0, 0, 0, time.UTC)
		out := time.Date(2026, 1, 15, 18, 0, 0, 0, time.UTC)
		att.records = append(att.records, &db.BunHRAttendanceRecord{
			UserID:   day, // placeholder, fixed below
			WorkDate: day, ClockIn: &in, ClockOut: &out,
		})
	}
	for _, r := range att.records {
		r.UserID = "u1"
	}
	svc := NewHRService(&fakeHRRepo{}, att, &fakePayrollRepo{})
	return svc, att
}

func TestComputePeriodPayMonthly(t *testing.T) {
	svc, att := computeTestSetup()
	svc.Payroll = &fakePayrollRepo{structure: &db.BunHRSalaryStructure{
		ID: "st1", BaseRate: 30000, RateType: "monthly",
		Allowances: `[{"name":"Transport","amount":2000}]`,
		Deductions: `[{"name":"SSS","amount":1000}]`,
		TaxRate:    0.05,
	}}

	got, skipped, err := svc.ComputePeriodPay(hrCtx(), "b1", []string{"u1"}, "2026-01-12", "2026-01-16", "UTC")
	if err != nil {
		t.Fatal(err)
	}
	if len(skipped) != 0 || len(got) != 1 {
		t.Fatalf("expected one computation, got %+v skipped %v", got, skipped)
	}
	p := got[0]
	// base 30000 x 5/5 days + 2000 allowance = 32000 gross; taxable 31000;
	// tax 5% = 1550; net 29450.
	if p.Gross != 32000 || p.DeductionsTotal != 1000 || p.Tax != 1550 || p.Net != 29450 {
		t.Fatalf("wrong monthly math: %+v", p)
	}
	if p.DaysCredited != 5 || p.RegularHours != 45 || p.OvertimeHours != 0 {
		t.Fatalf("wrong attendance roll-up: %+v", p)
	}
	_ = att
}

func TestComputePeriodPayHourly(t *testing.T) {
	svc, _ := computeTestSetup()
	svc.Payroll = &fakePayrollRepo{structure: &db.BunHRSalaryStructure{
		ID: "st1", BaseRate: 200, RateType: "hourly",
		Allowances: "[]", Deductions: "[]", TaxRate: 0.10,
	}}

	got, _, err := svc.ComputePeriodPay(hrCtx(), "b1", []string{"u1"}, "2026-01-12", "2026-01-16", "UTC")
	if err != nil {
		t.Fatal(err)
	}
	p := got[0]
	// 45h x 200 = 9000 gross; tax 10% = 900; net 8100.
	if p.Gross != 9000 || p.Tax != 900 || p.Net != 8100 {
		t.Fatalf("wrong hourly math: %+v", p)
	}
}

func TestComputePeriodPaySkipsUnstructured(t *testing.T) {
	svc, _ := computeTestSetup()
	svc.Payroll = &fakePayrollRepo{structure: nil}

	_, skipped, err := svc.ComputePeriodPay(hrCtx(), "b1", []string{"u-noplan"}, "2026-01-12", "2026-01-16", "UTC")
	if err != nil {
		t.Fatal(err)
	}
	if len(skipped) != 1 || skipped[0] != "u-noplan" {
		t.Fatalf("structure-less users must be reported, got %v", skipped)
	}
}
