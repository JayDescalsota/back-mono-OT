package db

import (
	"time"

	"github.com/uptrace/bun"
)

// BunHRShift maps to hr_shifts: a named work window on a branch.
// Times are HH:MM strings; overnight spans are allowed (end <= start means
// the shift crosses midnight). rest_days is a comma list of weekday names.
type BunHRShift struct {
	bun.BaseModel `bun:"table:hr_shifts"`

	ID           string `bun:"id,pk"                        json:"id"`
	TenantID     string `bun:"tenant_id,notnull"            json:"tenantId"`
	BranchID     string `bun:"branch_id,notnull"            json:"branchId"`
	Name         string `bun:"name,notnull"                 json:"name"`
	StartTime    string `bun:"start_time,notnull"           json:"startTime"`
	EndTime      string `bun:"end_time,notnull"             json:"endTime"`
	GraceMinutes int    `bun:"grace_minutes,notnull,default:0" json:"graceMinutes"`
	RestDays     string `bun:"rest_days,notnull,default:''" json:"restDays"`
	IsActive     bool   `bun:"is_active,notnull,default:true" json:"isActive"`

	CreatedAt     time.Time `bun:"created_at" json:"-"`
	UpdatedAt     time.Time `bun:"updated_at" json:"-"`
	CreatedBy     *string   `bun:"created_by" json:"-"`
	UpdatedBy     *string   `bun:"updated_by" json:"-"`
	CreatedAction string    `bun:"created_action" json:"-"`
	UpdatedAction string    `bun:"updated_action" json:"-"`
}

func (BunHRShift) IsEntity() {}

// BunHRShiftAssignment maps to hr_shift_assignments: which shift a person
// works over a date range. Ranges may overlap history; the effective row for
// a date is the one with the latest effective_from on or before that date.
type BunHRShiftAssignment struct {
	bun.BaseModel `bun:"table:hr_shift_assignments"`

	ID            string  `bun:"id,pk"            json:"id"`
	TenantID      string  `bun:"tenant_id,notnull" json:"tenantId"`
	BranchID      string  `bun:"branch_id,notnull" json:"branchId"`
	UserID        string  `bun:"user_id,notnull"   json:"userId"`
	ShiftID       string  `bun:"shift_id,notnull"  json:"shiftId"`
	EffectiveFrom string  `bun:"effective_from,notnull" json:"effectiveFrom"`
	EffectiveTo   *string `bun:"effective_to"      json:"effectiveTo,omitempty"`

	CreatedAt time.Time `bun:"created_at" json:"-"`
}

func (BunHRShiftAssignment) IsEntity() {}

// BunHRAttendanceRecord maps to hr_attendance_records: one row per person per
// day with actual clock times. Lateness/undertime/overtime are DERIVED at
// read time from the shift — never stored — so shift edits recompute cleanly.
type BunHRAttendanceRecord struct {
	bun.BaseModel `bun:"table:hr_attendance_records"`

	ID       string     `bun:"id,pk"            json:"id"`
	TenantID string     `bun:"tenant_id,notnull" json:"tenantId"`
	BranchID string     `bun:"branch_id,notnull" json:"branchId"`
	UserID   string     `bun:"user_id,notnull"   json:"userId"`
	WorkDate string     `bun:"work_date,notnull" json:"workDate"`
	ShiftID  *string    `bun:"shift_id"          json:"shiftId,omitempty"`
	ClockIn  *time.Time `bun:"clock_in"          json:"clockIn,omitempty"`
	ClockOut *time.Time `bun:"clock_out"         json:"clockOut,omitempty"`
	Source   string     `bun:"source,notnull,default:'manual'" json:"source"`
	Note     *string    `bun:"note"              json:"note,omitempty"`

	CreatedAt     time.Time `bun:"created_at" json:"-"`
	UpdatedAt     time.Time `bun:"updated_at" json:"-"`
	CreatedBy     *string   `bun:"created_by" json:"-"`
	UpdatedBy     *string   `bun:"updated_by" json:"-"`
	CreatedAction string    `bun:"created_action" json:"-"`
	UpdatedAction string    `bun:"updated_action" json:"-"`
}

func (BunHRAttendanceRecord) IsEntity() {}

// BunHRAttendanceException maps to hr_attendance_exceptions: absences,
// leaves, corrections and overtime claims awaiting (or granted) approval.
type BunHRAttendanceException struct {
	bun.BaseModel `bun:"table:hr_attendance_exceptions"`

	ID        string     `bun:"id,pk"            json:"id"`
	TenantID  string     `bun:"tenant_id,notnull" json:"tenantId"`
	BranchID  string     `bun:"branch_id,notnull" json:"branchId"`
	UserID    string     `bun:"user_id,notnull"   json:"userId"`
	WorkDate  string     `bun:"work_date,notnull" json:"workDate"`
	Kind      string     `bun:"kind,notnull,default:'absence'" json:"kind"`
	Status    string     `bun:"status,notnull,default:'pending'" json:"status"`
	Reason    *string    `bun:"reason"            json:"reason,omitempty"`
	DecidedBy *string    `bun:"decided_by"        json:"decidedBy,omitempty"`
	DecidedAt *time.Time `bun:"decided_at"        json:"decidedAt,omitempty"`

	CreatedAt time.Time `bun:"created_at" json:"-"`
	UpdatedAt time.Time `bun:"updated_at" json:"-"`
	CreatedBy *string   `bun:"created_by" json:"-"`
}

func (BunHRAttendanceException) IsEntity() {}
