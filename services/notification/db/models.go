package db

import (
	"time"

	"github.com/uptrace/bun"
)

// BunNotification is one inbox entry for one recipient.
type BunNotification struct {
	bun.BaseModel `bun:"table:notifications"`

	ID          string     `bun:"id,pk" json:"id"`
	TenantID    string     `bun:"tenant_id" json:"tenant_id"`
	BranchID    string     `bun:"branch_id" json:"branch_id"`
	RecipientID string     `bun:"recipient_id" json:"recipient_id"`
	Type        string     `bun:"type" json:"type"`
	Module      string     `bun:"module" json:"module"`
	Action      string     `bun:"action" json:"action"`
	Title       string     `bun:"title" json:"title"`
	Body        string     `bun:"body" json:"body"`
	EntityType  *string    `bun:"entity_type" json:"entity_type"`
	EntityID    *string    `bun:"entity_id" json:"entity_id"`
	ReadAt      *time.Time `bun:"read_at" json:"read_at"`
	IsActive    bool       `bun:"is_active,default:true" json:"is_active"`

	CreatedAt     time.Time `bun:"created_at" json:"created_at"`
	UpdatedAt     time.Time `bun:"updated_at" json:"updated_at"`
	CreatedBy     *string   `bun:"created_by" json:"-"`
	CreatedAction string    `bun:"created_action" json:"-"`
	UpdatedBy     *string   `bun:"updated_by" json:"-"`
	UpdatedAction string    `bun:"updated_action" json:"-"`
}

func (BunNotification) IsEntity() {}

// BunNotificationPreference records whether a user has ever customised the
// checklist. Until then every topic is treated as subscribed.
type BunNotificationPreference struct {
	bun.BaseModel `bun:"table:notification_preferences"`

	TenantID   string    `bun:"tenant_id,pk"`
	UserID     string    `bun:"user_id,pk"`
	Configured bool      `bun:"configured"`
	UpdatedAt  time.Time `bun:"updated_at"`
}

// BunNotificationSubscription is one enabled topic for one user.
type BunNotificationSubscription struct {
	bun.BaseModel `bun:"table:notification_subscriptions"`

	TenantID  string    `bun:"tenant_id,pk"`
	UserID    string    `bun:"user_id,pk"`
	Module    string    `bun:"module,pk"`
	Action    string    `bun:"action,pk"`
	CreatedAt time.Time `bun:"created_at"`
}
