package db

import (
	"time"

	"github.com/uptrace/bun"
)

// BunHRStaffProfile maps to the hr_staff_profiles table: employment facts
// for one person on one branch. Identity lives in users + assignments; this
// table never duplicates it — user_id is the join key, and the HR roster is
// the set of active profiles on a branch.
type BunHRStaffProfile struct {
	bun.BaseModel `bun:"table:hr_staff_profiles"`

	ID             string  `bun:"id,pk"                          json:"id"`
	TenantID       string  `bun:"tenant_id,notnull"              json:"tenantId"`
	BranchID       string  `bun:"branch_id,notnull"              json:"branchId"`
	UserID         string  `bun:"user_id,notnull"                json:"userId"`
	EmployeeNo     *string `bun:"employee_no"                    json:"employeeNo,omitempty"`
	JobTitle       *string `bun:"job_title"                      json:"jobTitle,omitempty"`
	EmploymentType string  `bun:"employment_type,notnull,default:'full-time'" json:"employmentType"`
	// Dates are YYYY-MM-DD strings (TEXT), matching the rest of the schema's
	// string-typed timestamps; validated in the service.
	HireDate        *string `bun:"hire_date"                     json:"hireDate,omitempty"`
	TerminationDate *string `bun:"termination_date"             json:"terminationDate,omitempty"`
	Status          string  `bun:"status,notnull,default:'active'" json:"status"`

	CreatedAt     time.Time `bun:"created_at" json:"-"`
	UpdatedAt     time.Time `bun:"updated_at" json:"-"`
	CreatedBy     *string   `bun:"created_by" json:"-"`
	UpdatedBy     *string   `bun:"updated_by" json:"-"`
	CreatedAction string    `bun:"created_action" json:"-"`
	UpdatedAction string    `bun:"updated_action" json:"-"`
}

func (BunHRStaffProfile) IsEntity() {}
