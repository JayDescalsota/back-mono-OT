package db

import (
	"time"

	"github.com/uptrace/bun"
)

// BunBranchHours defines operating hours for a clinic branch (never booked directly).
type BunBranchHours struct {
	bun.BaseModel  `bun:"table:booking_branch_hours"`
	ID             string    `bun:"id,pk" json:"id"`
	TenantID       string    `bun:"tenant_id" json:"tenant_id"`
	BranchID       string    `bun:"branch_id" json:"branch_id"`
	RecurrenceRule string    `bun:"recurrence_rule" json:"recurrence_rule"`
	OpenTime       time.Time `bun:"open_time" json:"open_time"`
	CloseTime      time.Time `bun:"close_time" json:"close_time"`
	EffectiveFrom  time.Time `bun:"effective_from" json:"effective_from"`
	EffectiveUntil time.Time `bun:"effective_until,nullzero" json:"effective_until"`
	IsActive       bool      `bun:"is_active" json:"is_active"`
	SlotCapacity   *int      `bun:"slot_capacity" json:"slot_capacity"`

	CreatedAt     time.Time `bun:"created_at" json:"-"`
	UpdatedAt     time.Time `bun:"updated_at" json:"-"`
	CreatedBy     *string   `bun:"created_by" json:"-"`
	CreatedAction string    `bun:"created_action" json:"-"`
	UpdatedBy     *string   `bun:"updated_by" json:"-"`
	UpdatedAction string    `bun:"updated_action" json:"-"`
}

func (BunBranchHours) IsEntity() {}

// BunBranchSpecialHours is a date-specific override of the weekly branch
// hours (e.g. a holiday closure or a special opening window).
type BunBranchSpecialHours struct {
	bun.BaseModel `bun:"table:booking_branch_special_hours"`

	ID          string     `bun:"id,pk" json:"id"`
	TenantID    string     `bun:"tenant_id" json:"tenant_id"`
	BranchID    string     `bun:"branch_id" json:"branch_id"`
	Name        string     `bun:"name,notnull,default:''" json:"name"`
	IsYearly    bool       `bun:"is_yearly,notnull,default:false" json:"is_yearly"`
	SpecialDate time.Time  `bun:"special_date" json:"special_date"`
	IsClosed    bool       `bun:"is_closed" json:"is_closed"`
	OpenTime    *time.Time `bun:"open_time" json:"open_time"`
	CloseTime   *time.Time `bun:"close_time" json:"close_time"`
	IsActive    bool       `bun:"is_active" json:"is_active"`

	CreatedAt     time.Time `bun:"created_at" json:"-"`
	UpdatedAt     time.Time `bun:"updated_at" json:"-"`
	CreatedBy     *string   `bun:"created_by" json:"-"`
	CreatedAction string    `bun:"created_action" json:"-"`
	UpdatedBy     *string   `bun:"updated_by" json:"-"`
	UpdatedAction string    `bun:"updated_action" json:"-"`
}

func (BunBranchSpecialHours) IsEntity() {}

// BunPractitionerSpecialHours is a date-specific override of a
// practitioner's weekly availability (e.g. leave or special cover hours).
type BunPractitionerSpecialHours struct {
	bun.BaseModel `bun:"table:booking_practitioner_special_hours"`

	ID             string     `bun:"id,pk" json:"id"`
	TenantID       string     `bun:"tenant_id" json:"tenant_id"`
	PractitionerID string     `bun:"practitioner_id" json:"practitioner_id"`
	Name           string     `bun:"name,notnull,default:''" json:"name"`
	IsYearly       bool       `bun:"is_yearly,notnull,default:false" json:"is_yearly"`
	SpecialDate    time.Time  `bun:"special_date" json:"special_date"`
	IsClosed       bool       `bun:"is_closed" json:"is_closed"`
	OpenTime       *time.Time `bun:"open_time" json:"open_time"`
	CloseTime      *time.Time `bun:"close_time" json:"close_time"`
	IsActive       bool       `bun:"is_active" json:"is_active"`

	CreatedAt     time.Time `bun:"created_at" json:"-"`
	UpdatedAt     time.Time `bun:"updated_at" json:"-"`
	CreatedBy     *string   `bun:"created_by" json:"-"`
	CreatedAction string    `bun:"created_action" json:"-"`
	UpdatedBy     *string   `bun:"updated_by" json:"-"`
	UpdatedAction string    `bun:"updated_action" json:"-"`
}

func (BunPractitionerSpecialHours) IsEntity() {}

// BunPractitionerBranch defines practitioner branch affiliation.
type BunPractitionerBranch struct {
	bun.BaseModel  `bun:"table:booking_practitioner_branches"`
	ID             string    `bun:"id,pk" json:"id"`
	TenantID       string    `bun:"tenant_id" json:"tenant_id"`
	PractitionerID string    `bun:"practitioner_id" json:"practitioner_id"`
	BranchID       string    `bun:"branch_id" json:"branch_id"`
	Role           *string   `bun:"role" json:"role"`
	IsPrimary      bool      `bun:"is_primary" json:"is_primary"`
	IsActive       bool      `bun:"is_active" json:"is_active"`
	JoinedAt       time.Time `bun:"joined_at" json:"joined_at"`

	CreatedAt     time.Time `bun:"created_at" json:"-"`
	UpdatedAt     time.Time `bun:"updated_at" json:"-"`
	CreatedBy     *string   `bun:"created_by" json:"-"`
	CreatedAction string    `bun:"created_action" json:"-"`
	UpdatedBy     *string   `bun:"updated_by" json:"-"`
	UpdatedAction string    `bun:"updated_action" json:"-"`
}

func (BunPractitionerBranch) IsEntity() {}

// BunPractitionerAvailability represents practitioner-managed availability shifts ("When am I available to work?").
type BunPractitionerAvailability struct {
	bun.BaseModel  `bun:"table:booking_practitioner_availabilities"`
	ID             string    `bun:"id,pk" json:"id"`
	TenantID       string    `bun:"tenant_id" json:"tenant_id"`
	PractitionerID string    `bun:"practitioner_id" json:"practitioner_id"`
	RecurrenceRule string    `bun:"recurrence_rule" json:"recurrence_rule"`
	AvailableFrom  time.Time `bun:"available_from" json:"available_from"`
	AvailableTo    time.Time `bun:"available_to" json:"available_to"`
	EffectiveFrom  time.Time `bun:"effective_from" json:"effective_from"`
	EffectiveUntil time.Time `bun:"effective_until,nullzero" json:"effective_until"`
	Status         string    `bun:"status" json:"status"` // ACTIVE / INACTIVE
	IsActive       bool      `bun:"is_active" json:"is_active"`

	CreatedAt     time.Time `bun:"created_at" json:"-"`
	UpdatedAt     time.Time `bun:"updated_at" json:"-"`
	CreatedBy     *string   `bun:"created_by" json:"-"`
	CreatedAction string    `bun:"created_action" json:"-"`
	UpdatedBy     *string   `bun:"updated_by" json:"-"`
	UpdatedAction string    `bun:"updated_action" json:"-"`
}

func (BunPractitionerAvailability) IsEntity() {}

// BunScheduleTemplate defines recurring schedules that patients can book (PractitionerID nullable for clinic-first).
type BunScheduleTemplate struct {
	bun.BaseModel  `bun:"table:booking_schedule_templates"`
	ID             string    `bun:"id,pk" json:"id"`
	TenantID       string    `bun:"tenant_id" json:"tenant_id"`
	BranchID       string    `bun:"branch_id" json:"branch_id"`
	PractitionerID *string   `bun:"practitioner_id" json:"practitioner_id"` // Nullable for clinic-first
	RecurrenceRule string    `bun:"recurrence_rule" json:"recurrence_rule"`
	StartTime      time.Time `bun:"start_time" json:"start_time"`
	EndTime        time.Time `bun:"end_time" json:"end_time"`
	SlotDuration   int       `bun:"slot_duration" json:"slot_duration"`     // Minutes
	BufferDuration int       `bun:"buffer_duration" json:"buffer_duration"` // Minutes
	Capacity       int       `bun:"capacity" json:"capacity"`
	BookedCount    int       `bun:"booked_count" json:"booked_count"`
	EffectiveFrom  time.Time `bun:"effective_from" json:"effective_from"`
	EffectiveUntil time.Time `bun:"effective_until,nullzero" json:"effective_until"`
	Status         string    `bun:"status" json:"status"` // ACTIVE / INACTIVE / DRAFT
	IsActive       bool      `bun:"is_active" json:"is_active"`

	CreatedAt     time.Time `bun:"created_at" json:"-"`
	UpdatedAt     time.Time `bun:"updated_at" json:"-"`
	CreatedBy     *string   `bun:"created_by" json:"-"`
	CreatedAction string    `bun:"created_action" json:"-"`
	UpdatedBy     *string   `bun:"updated_by" json:"-"`
	UpdatedAction string    `bun:"updated_action" json:"-"`
}

func (BunScheduleTemplate) IsEntity() {}

// BunAppointmentType maps to the booking_appointment_types lookup table used
// by the New Appointment modal (booking type, attendees, typical duration,
// scheduling notes).
type BunAppointmentType struct {
	bun.BaseModel `bun:"table:booking_appointment_types"`

	ID              string `bun:"id,pk"                    json:"id"`
	Code            string `bun:"code,notnull,unique"       json:"code"`
	Name            string `bun:"name,notnull"              json:"name"`
	Attendees       string `bun:"attendees,notnull,default:''" json:"attendees"`
	TypicalDuration string `bun:"typical_duration,notnull,default:''" json:"typicalDuration"`
	SchedulingNotes string `bun:"scheduling_notes,notnull,default:''" json:"schedulingNotes"`
	DisciplineMode  string `bun:"discipline_mode,notnull,default:'hidden'" json:"disciplineMode"`
	// OwnerTenantID is nil for global services shared by every clinic; a
	// clinic-created service carries its tenant and stays private to it.
	OwnerTenantID *string `bun:"owner_tenant_id" json:"ownerTenantId"`
	SortOrder     int     `bun:"sort_order,notnull,default:0" json:"sortOrder"`
	IsActive      bool    `bun:"is_active,notnull,default:true" json:"isActive"`

	CreatedAt time.Time  `bun:"created_at" json:"-"`
	UpdatedAt *time.Time `bun:"updated_at" json:"-"`
}

func (BunAppointmentType) IsEntity() {}

// BunTherapyDiscipline maps to the booking_disciplines lookup table. Each
// discipline is a single row with a stable ID shared by every appointment
// type that offers it.
type BunTherapyDiscipline struct {
	bun.BaseModel `bun:"table:booking_disciplines"`

	ID        string `bun:"id,pk"                     json:"id"`
	Code      string `bun:"code,notnull,unique"     json:"code"`
	Name      string `bun:"name,notnull"            json:"name"`
	SortOrder int    `bun:"sort_order,notnull,default:0" json:"sortOrder"`
	IsActive  bool   `bun:"is_active,notnull,default:true" json:"isActive"`

	CreatedAt time.Time  `bun:"created_at" json:"-"`
	UpdatedAt *time.Time `bun:"updated_at" json:"-"`
}

func (BunTherapyDiscipline) IsEntity() {}

type BunAppointmentSlot struct {
	bun.BaseModel      `bun:"table:booking_appointment_slots"`
	ID                 string    `bun:"id,pk" json:"id"`
	TenantID           string    `bun:"tenant_id" json:"tenant_id"`
	ScheduleTemplateID string    `bun:"schedule_template_id" json:"schedule_template_id"`
	BranchID           string    `bun:"branch_id" json:"branch_id"`
	PractitionerID     *string   `bun:"practitioner_id" json:"practitioner_id"` // Nullable
	StartAt            time.Time `bun:"start_at" json:"start_at"`
	EndAt              time.Time `bun:"end_at" json:"end_at"`
	Capacity           int       `bun:"capacity" json:"capacity"`
	BookedCount        int       `bun:"booked_count" json:"booked_count"`
	Status             string    `bun:"status" json:"status"` // AVAILABLE / BLOCKED / CANCELLED
	GeneratedAt        time.Time `bun:"generated_at" json:"generated_at"`
	IsActive           bool      `bun:"is_active" json:"is_active"`

	CreatedAt     time.Time `bun:"created_at" json:"-"`
	UpdatedAt     time.Time `bun:"updated_at" json:"-"`
	CreatedBy     *string   `bun:"created_by" json:"-"`
	CreatedAction string    `bun:"created_action" json:"-"`
	UpdatedBy     *string   `bun:"updated_by" json:"-"`
	UpdatedAction string    `bun:"updated_action" json:"-"`
}

func (BunAppointmentSlot) IsEntity() {}

// BunAppointment represents patient bookings against appointment slots.
type BunAppointment struct {
	bun.BaseModel      `bun:"table:booking_appointments"`
	ID                 string     `bun:"id,pk" json:"id"`
	TenantID           string     `bun:"tenant_id" json:"tenant_id"`
	AppointmentSlotID  *string    `bun:"appointment_slot_id" json:"appointment_slot_id"`
	BranchID           string     `bun:"branch_id" json:"branch_id"`
	RoomID             *string    `bun:"room_id" json:"room_id"`
	PatientID          *string    `bun:"patient_id" json:"patient_id"`
	PractitionerID     *string    `bun:"practitioner_id" json:"practitioner_id"`
	AppointmentTypeID  *string    `bun:"appointment_type_id" json:"appointment_type_id"`
	DisciplineID       *string    `bun:"discipline_id" json:"discipline_id"`
	PriceCents         int        `bun:"price_centavos,notnull,default:0" json:"price_centavos"`
	StartAt            time.Time  `bun:"start_at" json:"start_at"`
	EndAt              time.Time  `bun:"end_at" json:"end_at"`
	Status             string     `bun:"status" json:"status"` // PENDING / CONFIRMED / IN_PROGRESS / DONE / CANCELLED / RESCHEDULED
	Notes              string     `bun:"notes" json:"notes"`
	CancellationReason string     `bun:"cancellation_reason" json:"cancellation_reason"`
	CancelledAt        *time.Time `bun:"cancelled_at" json:"cancelled_at"`
	RescheduledFromID  *string    `bun:"rescheduled_from_id" json:"rescheduled_from_id"`
	RescheduledToID    *string    `bun:"rescheduled_to_id" json:"rescheduled_to_id"`
	RescheduleReason   string     `bun:"reschedule_reason" json:"reschedule_reason"`

	CreatedAt     time.Time `bun:"created_at" json:"-"`
	UpdatedAt     time.Time `bun:"updated_at" json:"-"`
	CreatedBy     *string   `bun:"created_by" json:"-"`
	CreatedAction string    `bun:"created_action" json:"-"`
	UpdatedBy     *string   `bun:"updated_by" json:"-"`
	UpdatedAction string    `bun:"updated_action" json:"-"`
}

func (BunAppointment) IsEntity() {}

// BunScheduleException represents one-time schedule overrides (vacation, lunch, holiday, emergency closure).
type BunScheduleException struct {
	bun.BaseModel      `bun:"table:booking_schedule_exceptions"`
	ID                 string    `bun:"id,pk" json:"id"`
	TenantID           string    `bun:"tenant_id" json:"tenant_id"`
	ScheduleTemplateID *string   `bun:"schedule_template_id" json:"schedule_template_id"`
	AppointmentSlotID  *string   `bun:"appointment_slot_id" json:"appointment_slot_id"`
	PractitionerID     *string   `bun:"practitioner_id" json:"practitioner_id"`
	Type               string    `bun:"type" json:"type"` // VACATION / LUNCH_BREAK / HOLIDAY / EMERGENCY_CLOSURE / OVERRIDE
	Reason             string    `bun:"reason" json:"reason"`
	StartAt            time.Time `bun:"start_at" json:"start_at"`
	EndAt              time.Time `bun:"end_at" json:"end_at"`
	Status             string    `bun:"status" json:"status"` // ACTIVE / CANCELLED
	IsActive           bool      `bun:"is_active" json:"is_active"`

	CreatedAt     time.Time `bun:"created_at" json:"-"`
	UpdatedAt     time.Time `bun:"updated_at" json:"-"`
	CreatedBy     *string   `bun:"created_by" json:"-"`
	CreatedAction string    `bun:"created_action" json:"-"`
	UpdatedBy     *string   `bun:"updated_by" json:"-"`
	UpdatedAction string    `bun:"updated_action" json:"-"`
}

func (BunScheduleException) IsEntity() {}

// BunAppointmentGoal links an appointment (session) to a patient goal with a progress snapshot.
type BunAppointmentGoal struct {
	bun.BaseModel `bun:"table:booking_appointment_goals"`
	ID            string `bun:"id,pk" json:"id"`
	TenantID      string `bun:"tenant_id" json:"tenant_id"`
	AppointmentID string `bun:"appointment_id" json:"appointment_id"`
	GoalID        string `bun:"goal_id" json:"goal_id"`
	Progress      int    `bun:"progress" json:"progress"`
	Status        string `bun:"status" json:"status"`
	Notes         string `bun:"notes" json:"notes"`
	IsActive      bool   `bun:"is_active" json:"is_active"`

	CreatedAt     time.Time `bun:"created_at" json:"-"`
	UpdatedAt     time.Time `bun:"updated_at" json:"-"`
	CreatedBy     *string   `bun:"created_by" json:"-"`
	CreatedAction string    `bun:"created_action" json:"-"`
	UpdatedBy     *string   `bun:"updated_by" json:"-"`
	UpdatedAction string    `bun:"updated_action" json:"-"`
}

func (BunAppointmentGoal) IsEntity() {}

// BunBranchSlotSettings controls how appointment slot capacity is derived per branch.
type BunBranchSlotSettings struct {
	bun.BaseModel `bun:"table:booking_branch_slot_settings"`
	BranchID      string     `bun:"branch_id,pk" json:"branch_id"`
	TenantID      string     `bun:"tenant_id,notnull" json:"tenant_id"`
	SlotMode      string     `bun:"slot_mode,notnull,default:'manual'" json:"slot_mode"`  // manual | provider | room
	SlotCapacity  int        `bun:"slot_capacity,notnull,default:4" json:"slot_capacity"` // manual cap; room uses room_capacity
	CreatedAt     time.Time  `bun:"created_at" json:"-"`
	UpdatedAt     *time.Time `bun:"updated_at" json:"-"`
}

func (BunBranchSlotSettings) IsEntity() {}

// BunBranchRoom is a physical room in a branch, optionally limited to appointment types.
type BunBranchRoom struct {
	bun.BaseModel `bun:"table:booking_rooms"`
	ID            string     `bun:"id,pk" json:"id"`
	TenantID      string     `bun:"tenant_id,notnull" json:"tenant_id"`
	BranchID      string     `bun:"branch_id,notnull" json:"branch_id"`
	Name          string     `bun:"name,notnull" json:"name"`
	RoomCapacity  int        `bun:"room_capacity,notnull,default:1" json:"room_capacity"`
	IsActive      bool       `bun:"is_active,notnull,default:true" json:"is_active"`
	CreatedAt     time.Time  `bun:"created_at" json:"-"`
	UpdatedAt     *time.Time `bun:"updated_at" json:"-"`
}

func (BunBranchRoom) IsEntity() {}

// BunSoapNote holds the SOAP clinical documentation for a single appointment session.
type BunSoapNote struct {
	bun.BaseModel `bun:"table:booking_soap_notes"`
	ID            string `bun:"id,pk" json:"id"`
	TenantID      string `bun:"tenant_id" json:"tenant_id"`
	AppointmentID string `bun:"appointment_id" json:"appointment_id"`
	Subjective    string `bun:"subjective" json:"subjective"`
	Objective     string `bun:"objective" json:"objective"`
	Assessment    string `bun:"assessment" json:"assessment"`
	Plan          string `bun:"plan" json:"plan"`

	CreatedAt     time.Time `bun:"created_at" json:"-"`
	UpdatedAt     time.Time `bun:"updated_at" json:"-"`
	CreatedBy     *string   `bun:"created_by" json:"-"`
	CreatedAction string    `bun:"created_action" json:"-"`
	UpdatedBy     *string   `bun:"updated_by" json:"-"`
	UpdatedAction string    `bun:"updated_action" json:"-"`
}

func (BunSoapNote) IsEntity() {}
