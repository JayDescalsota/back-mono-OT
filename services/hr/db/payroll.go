package db

import (
	"time"

	"github.com/uptrace/bun"
)

// BunHRSalaryStructure maps to hr_salary_structures: one person's pay basis
// over an effective date range. Allowances/deductions are JSON lists of
// {name, amount}; tax_rate is a fraction (0.05 = 5%) on taxable income.
type BunHRSalaryStructure struct {
	bun.BaseModel `bun:"table:hr_salary_structures"`

	ID            string  `bun:"id,pk"                        json:"id"`
	TenantID      string  `bun:"tenant_id,notnull"            json:"tenantId"`
	BranchID      string  `bun:"branch_id,notnull"            json:"branchId"`
	UserID        string  `bun:"user_id,notnull"               json:"userId"`
	BaseRate      float64 `bun:"base_rate,notnull,default:0"   json:"baseRate"`
	RateType      string  `bun:"rate_type,notnull,default:'monthly'" json:"rateType"`
	Allowances    string  `bun:"allowances,notnull,default:'[]'" json:"allowances"`
	Deductions    string  `bun:"deductions,notnull,default:'[]'" json:"deductions"`
	TaxRate       float64 `bun:"tax_rate,notnull,default:0"   json:"taxRate"`
	EffectiveFrom string  `bun:"effective_from,notnull"       json:"effectiveFrom"`
	EffectiveTo   *string `bun:"effective_to"                 json:"effectiveTo,omitempty"`
	IsActive      bool    `bun:"is_active,notnull,default:true" json:"isActive"`

	CreatedAt     time.Time `bun:"created_at" json:"-"`
	UpdatedAt     time.Time `bun:"updated_at" json:"-"`
	CreatedBy     *string   `bun:"created_by" json:"-"`
	UpdatedBy     *string   `bun:"updated_by" json:"-"`
	CreatedAction string    `bun:"created_action" json:"-"`
	UpdatedAction string    `bun:"updated_action" json:"-"`
}

func (BunHRSalaryStructure) IsEntity() {}

// BunHRPayrollRun maps to hr_payroll_runs: a computed, snapshot pay period.
// draft → review → approved → locked. Only draft runs can be recomputed or
// deleted; review runs can be recomputed; approved/locked runs are immutable.
type BunHRPayrollRun struct {
	bun.BaseModel `bun:"table:hr_payroll_runs"`

	ID          string     `bun:"id,pk"            json:"id"`
	TenantID    string     `bun:"tenant_id,notnull" json:"tenantId"`
	BranchID    string     `bun:"branch_id,notnull" json:"branchId"`
	PeriodStart string     `bun:"period_start,notnull" json:"periodStart"`
	PeriodEnd   string     `bun:"period_end,notnull"   json:"periodEnd"`
	Status      string     `bun:"status,notnull,default:'draft'" json:"status"`
	ComputedBy  *string    `bun:"computed_by"      json:"computedBy,omitempty"`
	ApprovedBy  *string    `bun:"approved_by"      json:"approvedBy,omitempty"`
	LockedAt    *time.Time `bun:"locked_at"        json:"lockedAt,omitempty"`

	CreatedAt     time.Time `bun:"created_at" json:"-"`
	UpdatedAt     time.Time `bun:"updated_at" json:"-"`
	CreatedAction string    `bun:"created_action" json:"-"`
	UpdatedAction string    `bun:"updated_action" json:"-"`
}

func (BunHRPayrollRun) IsEntity() {}

// BunHRPayslip maps to hr_payslips: one person's frozen computation for a
// run. LineItems is the JSON breakdown shown on the payslip; amounts are
// snapshots — editing inputs later never changes a stored payslip.
type BunHRPayslip struct {
	bun.BaseModel `bun:"table:hr_payslips"`

	ID              string  `bun:"id,pk"            json:"id"`
	RunID           string  `bun:"run_id,notnull"    json:"runId"`
	TenantID        string  `bun:"tenant_id,notnull" json:"tenantId"`
	BranchID        string  `bun:"branch_id,notnull" json:"branchId"`
	UserID          string  `bun:"user_id,notnull"   json:"userId"`
	Gross           float64 `bun:"gross,notnull,default:0" json:"gross"`
	DeductionsTotal float64 `bun:"deductions_total,notnull,default:0" json:"deductionsTotal"`
	Tax             float64 `bun:"tax,notnull,default:0"    json:"tax"`
	Net             float64 `bun:"net,notnull,default:0"    json:"net"`
	RegularHours    float64 `bun:"regular_hours,notnull,default:0" json:"regularHours"`
	OvertimeHours   float64 `bun:"overtime_hours,notnull,default:0" json:"overtimeHours"`
	DaysCredited    int     `bun:"days_credited,notnull,default:0" json:"daysCredited"`
	LineItems       string  `bun:"line_items,notnull,default:'[]'" json:"lineItems"`

	CreatedAt time.Time `bun:"created_at" json:"-"`
}

func (BunHRPayslip) IsEntity() {}
