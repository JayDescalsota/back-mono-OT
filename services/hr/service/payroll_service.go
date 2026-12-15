package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/clinicmanager/services/hr/db"
	"github.com/google/uuid"
)

// Payroll statuses: draft → review → approved → locked.
const (
	PayrollDraft    = "draft"
	PayrollReview   = "review"
	PayrollApproved = "approved"
	PayrollLocked   = "locked"
)

// OvertimeMultiplier is the v1 overtime pay policy: overtime hours pay
// 1.25x the hourly-equivalent rate. Daily rates assume an 8-hour day for
// OT conversion. Both are documented assumptions, not law — revisit when
// computed tax tables land.
const overtimeMultiplier = 1.25

const hoursPerDay = 8.0

// PayLine is one labelled amount on a payslip. Positive amounts add to pay,
// negative amounts deduct. The breakdown is stored verbatim on the payslip
// so history never changes when inputs do.
type PayLine struct {
	Label  string  `json:"label"`
	Amount float64 `json:"amount"`
}

// ComputedPay is one person's unfrozen computation for a period.
type ComputedPay struct {
	UserID          string
	StructureID     string
	Gross           float64
	DeductionsTotal float64
	Tax             float64
	Net             float64
	RegularHours    float64
	OvertimeHours   float64
	DaysCredited    int
	Lines           []PayLine
}

type PayComponent struct {
	Name   string  `json:"name"`
	Amount float64 `json:"amount"`
}

func round2(f float64) float64 {
	if f < 0 {
		return -round2(-f)
	}
	return float64(int(f*100+0.5)) / 100
}

func sumComponents(raw string) ([]PayComponent, float64, error) {
	t := strings.TrimSpace(raw)
	if t == "" || t == "[]" {
		return nil, 0, nil
	}
	var list []PayComponent
	if err := json.Unmarshal([]byte(t), &list); err != nil {
		return nil, 0, fmt.Errorf("invalid pay component list: %q", raw)
	}
	var total float64
	for _, c := range list {
		total += c.Amount
	}
	return list, total, nil
}

// workStatuses counts toward credited days (paid) for monthly/daily staff.
func isCreditedDay(status string) bool {
	switch status {
	case AttendancePresent, AttendanceLate, AttendanceOpen, AttendanceOnLeave:
		return true
	}
	return false
}

// scheduledDay reports whether the day counts toward the denominator for
// monthly pro-rating: days with an assigned shift that is not a rest day.
func isScheduledDay(status string) bool {
	return status != AttendanceNoShift && status != AttendanceRestDay
}

// ComputePeriodPay runs the v1 payroll math for a set of users over a
// closed date range. Users without an active salary structure covering the
// period end are skipped (returned separately) — payroll never invents a
// rate. All money rounds to centavos at each step.
func (s *HRService) ComputePeriodPay(ctx context.Context, branchID string, userIDs []string, from, to, timezone string) ([]ComputedPay, []string, error) {
	if err := s.authed(ctx); err != nil {
		return nil, nil, err
	}
	if _, err := parseDate(from, "from"); err != nil {
		return nil, nil, err
	}
	if _, err := parseDate(to, "to"); err != nil {
		return nil, nil, err
	}
	if to < from {
		return nil, nil, fmt.Errorf("to must not precede from")
	}
	loc := loadLocation(timezone)

	summaries, err := s.AttendanceRange(ctx, branchID, userIDs, from, to, timezone)
	if err != nil {
		return nil, nil, err
	}
	byUser := map[string][]AttendanceSummary{}
	for _, sum := range summaries {
		byUser[sum.UserID] = append(byUser[sum.UserID], sum)
	}
	records, err := s.Attendance.ListAttendanceRange(ctx, branchID, from, to)
	if err != nil {
		return nil, nil, err
	}
	hoursByUserDay := map[string]float64{}
	for _, r := range records {
		if r.ClockIn == nil || r.ClockOut == nil || r.ClockOut.Before(*r.ClockIn) {
			continue
		}
		hoursByUserDay[r.UserID+"\x00"+r.WorkDate] = r.ClockOut.Sub(*r.ClockIn).Hours()
	}

	var out []ComputedPay
	var skipped []string
	for _, userID := range userIDs {
		st, err := s.Payroll.StructureForDate(ctx, branchID, userID, to)
		if err != nil {
			return nil, nil, err
		}
		if st == nil {
			skipped = append(skipped, userID)
			continue
		}
		pay, err := computeUserPay(st, byUser[userID], hoursByUserDay, userID, loc)
		if err != nil {
			return nil, nil, err
		}
		out = append(out, pay)
	}
	return out, skipped, nil
}

func computeUserPay(st *db.BunHRSalaryStructure, days []AttendanceSummary, hoursByUserDay map[string]float64, userID string, _ *time.Location) (ComputedPay, error) {
	allowList, allowTotal, err := sumComponents(st.Allowances)
	if err != nil {
		return ComputedPay{}, err
	}
	deductList, deductTotal, err := sumComponents(st.Deductions)
	if err != nil {
		return ComputedPay{}, err
	}

	var credited, scheduled int
	var overtimeHours float64
	for _, d := range days {
		if isCreditedDay(d.Status) {
			credited++
		}
		if isScheduledDay(d.Status) {
			scheduled++
		}
		overtimeHours += float64(d.OvertimeMinutes) / 60
	}
	var totalHours float64
	for _, d := range days {
		totalHours += hoursByUserDay[userID+"\x00"+d.Date]
	}
	regularHours := totalHours - overtimeHours
	if regularHours < 0 {
		regularHours = 0
	}

	var base float64
	var baseLabel string
	switch strings.ToLower(strings.TrimSpace(st.RateType)) {
	case "hourly":
		base = regularHours*st.BaseRate + overtimeHours*st.BaseRate*overtimeMultiplier
		baseLabel = fmt.Sprintf("Hourly %.2fh @ %.2f + %.2fh OT x%.2f", regularHours, st.BaseRate, overtimeHours, overtimeMultiplier)
	case "daily":
		base = float64(credited)*st.BaseRate + overtimeHours*(st.BaseRate/hoursPerDay)*overtimeMultiplier
		baseLabel = fmt.Sprintf("Daily %dd @ %.2f + %.2fh OT", credited, st.BaseRate, overtimeHours)
	default: // monthly
		if scheduled == 0 {
			base = st.BaseRate
			baseLabel = fmt.Sprintf("Monthly base (unscheduled) %.2f", st.BaseRate)
		} else {
			base = st.BaseRate * float64(credited) / float64(scheduled)
			baseLabel = fmt.Sprintf("Monthly %.2f x %d/%d days", st.BaseRate, credited, scheduled)
		}
	}

	gross := round2(base + allowTotal)
	taxable := gross - deductTotal
	if taxable < 0 {
		taxable = 0
	}
	tax := round2(taxable * st.TaxRate)
	net := round2(taxable - tax)

	lines := []PayLine{{Label: baseLabel, Amount: round2(base)}}
	for _, a := range allowList {
		lines = append(lines, PayLine{Label: "Allowance: " + a.Name, Amount: round2(a.Amount)})
	}
	for _, d := range deductList {
		lines = append(lines, PayLine{Label: "Deduction: " + d.Name, Amount: -round2(d.Amount)})
	}
	if st.TaxRate > 0 {
		lines = append(lines, PayLine{Label: fmt.Sprintf("Tax (%.2f%%)", st.TaxRate*100), Amount: -tax})
	}

	return ComputedPay{
		UserID:          userID,
		StructureID:     st.ID,
		Gross:           gross,
		DeductionsTotal: round2(deductTotal),
		Tax:             tax,
		Net:             net,
		RegularHours:    round2(regularHours),
		OvertimeHours:   round2(overtimeHours),
		DaysCredited:    credited,
		Lines:           lines,
	}, nil
}

// UpsertSalaryStructure creates or replaces a salary structure row.
func (s *HRService) UpsertSalaryStructure(ctx context.Context, branchID, userID string, baseRate float64, rateType string, allowances, deductions []PayComponent, taxRate float64, from, to string) (*db.BunHRSalaryStructure, error) {
	tctx, err := s.authedTenant(ctx)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(userID) == "" {
		return nil, fmt.Errorf("user is required")
	}
	rateType = strings.ToLower(strings.TrimSpace(rateType))
	if rateType != "monthly" && rateType != "hourly" && rateType != "daily" {
		return nil, fmt.Errorf("rate type must be monthly, hourly or daily")
	}
	if baseRate < 0 || taxRate < 0 || taxRate > 1 {
		return nil, fmt.Errorf("base rate must be >= 0 and tax rate between 0 and 1")
	}
	from, err = parseDate(from, "from")
	if err != nil {
		return nil, err
	}
	var toPtr *string
	if strings.TrimSpace(to) != "" {
		t, err := parseDate(to, "to")
		if err != nil {
			return nil, err
		}
		if t < from {
			return nil, fmt.Errorf("effective_to must not precede effective_from")
		}
		toPtr = &t
	}
	allowJSON, err := json.Marshal(nonNilComponents(allowances))
	if err != nil {
		return nil, err
	}
	deductJSON, err := json.Marshal(nonNilComponents(deductions))
	if err != nil {
		return nil, err
	}
	now := time.Now()
	m := &db.BunHRSalaryStructure{
		ID:            uuid.NewString(),
		TenantID:      tctx.TenantID,
		BranchID:      branchID,
		UserID:        userID,
		BaseRate:      round2(baseRate),
		RateType:      rateType,
		Allowances:    string(allowJSON),
		Deductions:    string(deductJSON),
		TaxRate:       taxRate,
		EffectiveFrom: from,
		EffectiveTo:   toPtr,
		IsActive:      true,
		CreatedAt:     now,
		UpdatedAt:     now,
		CreatedAction: "CREATE",
		UpdatedAction: "CREATE",
	}
	m.CreatedBy = &tctx.UserID
	m.UpdatedBy = &tctx.UserID
	return s.Payroll.UpsertSalaryStructure(ctx, m)
}

func nonNilComponents(in []PayComponent) []PayComponent {
	if in == nil {
		return []PayComponent{}
	}
	return in
}

func (s *HRService) ListSalaryStructures(ctx context.Context, branchID string) ([]*db.BunHRSalaryStructure, error) {
	if err := s.authed(ctx); err != nil {
		return nil, err
	}
	return s.Payroll.ListSalaryStructures(ctx, branchID)
}

// CreatePayrollRun snapshots a computed run as a draft. A period runs once:
// re-running an existing period is an explicit recompute, never a silent
// second draft.
func (s *HRService) CreatePayrollRun(ctx context.Context, branchID, from, to string, userIDs []string, timezone string) (*db.BunHRPayrollRun, error) {
	tctx, err := s.authedTenant(ctx)
	if err != nil {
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
	existing, err := s.Payroll.FindPayrollRunByPeriod(ctx, branchID, from, to)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, fmt.Errorf("a payroll run already exists for this period: recompute it instead")
	}
	computed, _, err := s.ComputePeriodPay(ctx, branchID, userIDs, from, to, timezone)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	run := &db.BunHRPayrollRun{
		ID:            uuid.NewString(),
		TenantID:      tctx.TenantID,
		BranchID:      branchID,
		PeriodStart:   from,
		PeriodEnd:     to,
		Status:        PayrollDraft,
		ComputedBy:    &tctx.UserID,
		CreatedAt:     now,
		UpdatedAt:     now,
		CreatedAction: "CREATE",
		UpdatedAction: "CREATE",
	}
	if _, err := s.Payroll.CreatePayrollRun(ctx, run); err != nil {
		return nil, err
	}
	if err := s.storeComputedPayslips(ctx, tctx.TenantID, branchID, run.ID, computed); err != nil {
		return nil, err
	}
	return s.Payroll.FindPayrollRun(ctx, branchID, run.ID)
}

func (s *HRService) storeComputedPayslips(ctx context.Context, tenantID, branchID, runID string, computed []ComputedPay) error {
	slips := make([]*db.BunHRPayslip, 0, len(computed))
	for _, c := range computed {
		lines, err := json.Marshal(c.Lines)
		if err != nil {
			return err
		}
		slips = append(slips, &db.BunHRPayslip{
			ID:              uuid.NewString(),
			RunID:           runID,
			TenantID:        tenantID,
			BranchID:        branchID,
			UserID:          c.UserID,
			Gross:           c.Gross,
			DeductionsTotal: c.DeductionsTotal,
			Tax:             c.Tax,
			Net:             c.Net,
			RegularHours:    c.RegularHours,
			OvertimeHours:   c.OvertimeHours,
			DaysCredited:    c.DaysCredited,
			LineItems:       string(lines),
			CreatedAt:       time.Now(),
		})
	}
	return s.Payroll.ReplacePayslips(ctx, runID, slips)
}

// mutableRun loads a run and refuses to touch approved/locked ones.
func (s *HRService) mutableRun(ctx context.Context, branchID, runID string, allow []string) (*db.BunHRPayrollRun, error) {
	run, err := s.Payroll.FindPayrollRun(ctx, branchID, runID)
	if err != nil {
		return nil, err
	}
	if run == nil {
		return nil, fmt.Errorf("payroll run not found")
	}
	for _, status := range allow {
		if run.Status == status {
			return run, nil
		}
	}
	return nil, fmt.Errorf("payroll run is %s and can no longer be changed", run.Status)
}

// RecomputePayrollRun recomputes a draft (or review) run in place.
func (s *HRService) RecomputePayrollRun(ctx context.Context, branchID, runID string, userIDs []string, timezone string) (*db.BunHRPayrollRun, error) {
	tctx, err := s.authedTenant(ctx)
	if err != nil {
		return nil, err
	}
	run, err := s.mutableRun(ctx, branchID, runID, []string{PayrollDraft, PayrollReview})
	if err != nil {
		return nil, err
	}
	computed, _, err := s.ComputePeriodPay(ctx, branchID, userIDs, run.PeriodStart, run.PeriodEnd, timezone)
	if err != nil {
		return nil, err
	}
	if err := s.storeComputedPayslips(ctx, tctx.TenantID, branchID, run.ID, computed); err != nil {
		return nil, err
	}
	run.UpdatedAt = time.Now()
	run.UpdatedAction = "RECOMPUTE"
	if _, err := s.Payroll.UpdatePayrollRun(ctx, run); err != nil {
		return nil, err
	}
	return run, nil
}

// TransitionPayrollRun moves a run along draft → review → approved → locked.
func (s *HRService) TransitionPayrollRun(ctx context.Context, branchID, runID, to string) (*db.BunHRPayrollRun, error) {
	tctx, err := s.authedTenant(ctx)
	if err != nil {
		return nil, err
	}
	allowedNext := map[string][]string{
		PayrollDraft:    {PayrollReview},
		PayrollReview:   {PayrollApproved},
		PayrollApproved: {PayrollLocked},
	}
	run, err := s.Payroll.FindPayrollRun(ctx, branchID, runID)
	if err != nil {
		return nil, err
	}
	if run == nil {
		return nil, fmt.Errorf("payroll run not found")
	}
	nexts, ok := allowedNext[run.Status]
	if !ok {
		return nil, fmt.Errorf("payroll run is %s and can no longer be changed", run.Status)
	}
	allowed := false
	for _, n := range nexts {
		if n == to {
			allowed = true
			break
		}
	}
	if !allowed {
		return nil, fmt.Errorf("cannot move payroll run from %s to %s", run.Status, to)
	}
	run.Status = to
	if to == PayrollApproved {
		run.ApprovedBy = &tctx.UserID
	}
	if to == PayrollLocked {
		now := time.Now()
		run.LockedAt = &now
	}
	run.UpdatedAt = time.Now()
	run.UpdatedAction = "STATUS:" + to
	if _, err := s.Payroll.UpdatePayrollRun(ctx, run); err != nil {
		return nil, err
	}
	return run, nil
}

// DeletePayrollRun removes a draft run and its payslips. Anything further
// along is history and stays.
func (s *HRService) DeletePayrollRun(ctx context.Context, branchID, runID string) error {
	if _, err := s.mutableRun(ctx, branchID, runID, []string{PayrollDraft}); err != nil {
		return err
	}
	return s.Payroll.DeletePayrollRun(ctx, branchID, runID)
}

// PayslipForUserInRun fetches one person's slip inside one run, or nil.
// Used by the per-user payslip path so the response never carries a
// coworker's numbers.
func (s *HRService) PayslipForUserInRun(ctx context.Context, runID, userID string) (*db.BunHRPayslip, error) {
	if err := s.authed(ctx); err != nil {
		return nil, err
	}
	return s.Payroll.FindPayslip(ctx, runID, userID)
}

// PayrollRunBranch resolves the branch owning a run without requiring
// payroll read: the run id alone is enough to route. Callers gate the data.
func (s *HRService) PayrollRunBranch(ctx context.Context, runID string) (string, error) {
	run, err := s.Payroll.FindPayrollRunByID(ctx, runID)
	if err != nil || run == nil {
		return "", err
	}
	return run.BranchID, nil
}

func (s *HRService) ListPayrollRuns(ctx context.Context, branchID string) ([]*db.BunHRPayrollRun, error) {
	if err := s.authed(ctx); err != nil {
		return nil, err
	}
	return s.Payroll.ListPayrollRuns(ctx, branchID)
}

func (s *HRService) ListPayslips(ctx context.Context, branchID, runID string) ([]*db.BunHRPayslip, error) {
	if err := s.authed(ctx); err != nil {
		return nil, err
	}
	if _, err := s.Payroll.FindPayrollRun(ctx, branchID, runID); err != nil {
		return nil, err
	}
	return s.Payroll.ListPayslips(ctx, branchID, runID)
}

func (s *HRService) ListPayslipsForUser(ctx context.Context, branchID, userID string) ([]*db.BunHRPayslip, error) {
	if err := s.authed(ctx); err != nil {
		return nil, err
	}
	return s.Payroll.ListPayslipsForUser(ctx, branchID, userID)
}
