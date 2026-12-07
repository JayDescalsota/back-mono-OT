package db

import (
	"time"

	"github.com/uptrace/bun"
)

// BunPaymentWallet is one patient's prepaid credit wallet per branch.
// Balances are always derived from the ledger, never stored.
type BunPaymentWallet struct {
	bun.BaseModel `bun:"table:payment_wallets"`

	ID        string `bun:"id,pk"              json:"id"`
	TenantID  string `bun:"tenant_id,notnull" json:"tenantId"`
	BranchID  string `bun:"branch_id,notnull" json:"branchId"`
	PatientID string `bun:"patient_id,notnull" json:"patientId"`

	CreatedAt time.Time  `bun:"created_at" json:"-"`
	UpdatedAt *time.Time `bun:"updated_at" json:"-"`
}

func (BunPaymentWallet) IsEntity() {}

// BunPaymentHold reserves credits when an upfront session starts.
// Released on cancel, captured (as a consumption ledger entry) on complete.
type BunPaymentHold struct {
	bun.BaseModel `bun:"table:payment_holds"`

	ID            string `bun:"id,pk"              json:"id"`
	TenantID      string `bun:"tenant_id,notnull" json:"tenantId"`
	BranchID      string `bun:"branch_id,notnull" json:"branchId"`
	WalletID      string `bun:"wallet_id,notnull" json:"walletId"`
	AppointmentID string `bun:"appointment_id,notnull" json:"appointmentId"`
	AmountCents   int    `bun:"amount_centavos,notnull" json:"amountCents"`
	Status        string `bun:"status,notnull,default:'held'" json:"status"`

	CreatedAt  time.Time  `bun:"created_at" json:"-"`
	CapturedAt *time.Time `bun:"captured_at" json:"-"`
	ReleasedAt *time.Time `bun:"released_at" json:"-"`
}

func (BunPaymentHold) IsEntity() {}

// BunPaymentLedger is the append-only money trail. type is one of:
// top_up | consumption | refund | adjustment. Amounts are signed centavos
// and balance_after_centavos snapshots the wallet balance after posting.
type BunPaymentLedger struct {
	bun.BaseModel `bun:"table:payment_ledger"`

	ID            string  `bun:"id,pk"              json:"id"`
	TenantID      string  `bun:"tenant_id,notnull" json:"tenantId"`
	BranchID      string  `bun:"branch_id,notnull" json:"branchId"`
	WalletID      string  `bun:"wallet_id,notnull" json:"walletId"`
	Type          string  `bun:"type,notnull"       json:"type"`
	AmountCents   int     `bun:"amount_centavos,notnull" json:"amountCents"`
	BalanceAfter  int     `bun:"balance_after_centavos,notnull" json:"balanceAfterCents"`
	AppointmentID *string `bun:"appointment_id"    json:"appointmentId,omitempty"`
	ProviderRef   string  `bun:"provider_ref,notnull,default:''" json:"providerRef"`
	Note          string  `bun:"note,notnull,default:''" json:"note"`

	CreatedAt time.Time `bun:"created_at" json:"-"`
}

func (BunPaymentLedger) IsEntity() {}

// BunPaymentBill is raised when a session completes and settled from the
// patient's credit wallet. Status is unpaid | paid | void.
type BunPaymentBill struct {
	bun.BaseModel `bun:"table:payment_bills"`

	ID            string  `bun:"id,pk"              json:"id"`
	TenantID      string  `bun:"tenant_id,notnull" json:"tenantId"`
	BranchID      string  `bun:"branch_id,notnull" json:"branchId"`
	PatientID     string  `bun:"patient_id,notnull" json:"patientId"`
	AppointmentID *string `bun:"appointment_id"    json:"appointmentId,omitempty"`
	Description   string  `bun:"description,notnull,default:''" json:"description"`
	AmountCents   int     `bun:"amount_centavos,notnull" json:"amountCents"`
	PaidCents     int     `bun:"paid_centavos,notnull,default:0" json:"paidCents"`
	Status        string  `bun:"status,notnull,default:'unpaid'" json:"status"`
	// PaymentMethod is credit or cash once settled, empty while unpaid.
	PaymentMethod string `bun:"payment_method,notnull,default:''" json:"paymentMethod"`

	CreatedAt   time.Time  `bun:"created_at" json:"-"`
	PaidAt      *time.Time `bun:"paid_at" json:"-"`
	ServiceDate *time.Time `bun:"-" json:"serviceDate,omitempty"`
}

func (BunPaymentBill) IsEntity() {}

// BillWithPatient is a bill plus the patient's display name, for the cashier
// billing list.
type BillWithPatient struct {
	BunPaymentBill
	PatientName string `bun:"patient_name" json:"patientName"`
}

// BillingSummary aggregates the branch's bills for the billing dashboard.
type BillingSummary struct {
	OutstandingCents   int64
	UnpaidCount        int64
	PaidCents          int64
	PaidThisMonthCents int64
	PaidPatientCount   int64
}

// BunPaymentTopUp tracks one hosted-checkout top-up from creation until the
// webhook confirms (or fails) it. Only confirmed top-ups touch the ledger.
type BunPaymentTopUp struct {
	bun.BaseModel `bun:"table:payment_topups"`

	ID                string  `bun:"id,pk"              json:"id"`
	TenantID          string  `bun:"tenant_id,notnull" json:"tenantId"`
	BranchID          string  `bun:"branch_id,notnull" json:"branchId"`
	WalletID          string  `bun:"wallet_id,notnull" json:"walletId"`
	AppointmentID     *string `bun:"appointment_id"    json:"appointmentId,omitempty"`
	AmountCents       int     `bun:"amount_centavos,notnull" json:"amountCents"`
	Provider          string  `bun:"provider,notnull,default:'paymongo'" json:"provider"`
	ProviderSessionID *string `bun:"provider_session_id,unique" json:"providerSessionId,omitempty"`
	CheckoutURL       string  `bun:"checkout_url,notnull,default:''" json:"checkoutUrl"`
	Status            string  `bun:"status,notnull,default:'pending'" json:"status"`

	CreatedAt time.Time  `bun:"created_at" json:"-"`
	PaidAt    *time.Time `bun:"paid_at" json:"-"`
}

func (BunPaymentTopUp) IsEntity() {}

// BunBranchService is the per-branch service catalog: which appointment
// types the branch offers, and at what price (centavos). Prices are
// snapshotted onto appointments at booking time.
type BunBranchService struct {
	bun.BaseModel `bun:"table:admin_branch_services"`

	ID                string  `bun:"id,pk"              json:"id"`
	TenantID          string  `bun:"tenant_id,notnull" json:"tenantId"`
	BranchID          string  `bun:"branch_id,notnull" json:"branchId"`
	AppointmentTypeID string  `bun:"appointment_type_id,notnull" json:"appointmentTypeId"`
	DisciplineID      *string `bun:"discipline_id" json:"disciplineId"`
	PriceCents        int     `bun:"price_centavos,notnull,default:0" json:"priceCents"`
	IsOffered         bool    `bun:"is_offered,notnull" json:"isOffered"`

	CreatedAt time.Time  `bun:"created_at" json:"-"`
	UpdatedAt *time.Time `bun:"updated_at" json:"-"`
}

func (BunBranchService) IsEntity() {}

// BunBranchServiceRemoval retains the state and reason when an offer is removed
// from a branch without deleting the shared appointment type or its history.
type BunBranchServiceRemoval struct {
	bun.BaseModel `bun:"table:admin_branch_service_removal_audit"`

	ID                string    `bun:"id,pk" json:"id"`
	TenantID          string    `bun:"tenant_id,notnull" json:"tenantId"`
	BranchID          string    `bun:"branch_id,notnull" json:"branchId"`
	RemovedServiceID  string    `bun:"removed_service_id,notnull" json:"removedServiceId"`
	AppointmentTypeID string    `bun:"appointment_type_id,notnull" json:"appointmentTypeId"`
	DisciplineID      *string   `bun:"discipline_id" json:"disciplineId"`
	PriceCents        int       `bun:"price_centavos,notnull" json:"priceCents"`
	IsOffered         bool      `bun:"is_offered,notnull" json:"isOffered"`
	Reason            string    `bun:"reason,notnull" json:"reason"`
	RemovedBy         string    `bun:"removed_by,notnull" json:"removedBy"`
	RemovedAt         time.Time `bun:"removed_at,notnull" json:"removedAt"`
}

func (BunBranchServiceRemoval) IsEntity() {}

// BunBranchSetting holds per-branch payment policy. payment_mode is either
// "upfront" (cannot start a session without cover) or "postpaid"
// (cannot complete a session without cover).
type BunBranchSetting struct {
	bun.BaseModel `bun:"table:admin_branch_settings"`

	BranchID    string `bun:"branch_id,pk"       json:"branchId"`
	TenantID    string `bun:"tenant_id,notnull"  json:"tenantId"`
	PaymentMode string `bun:"payment_mode,notnull,default:'upfront'" json:"paymentMode"`

	CreatedAt time.Time  `bun:"created_at" json:"-"`
	UpdatedAt *time.Time `bun:"updated_at" json:"-"`
}

func (BunBranchSetting) IsEntity() {}
