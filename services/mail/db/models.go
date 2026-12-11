// Package db holds the data models for the email outbox domain.
package db

import (
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

// Outbox row statuses. Lifecycle: pending → sending → sent, or back to
// pending with a growing backoff, or failed (dead-lettered after MaxAttempts).
const (
	StatusPending = "pending"
	StatusSending = "sending"
	StatusSent    = "sent"
	StatusFailed  = "failed"
)

// Mail kinds, one per mail path in the app. They are data, not an enum, so a
// new mail path never needs a migration.
const (
	KindInvite        = "invite"
	KindVerifyEmail   = "verify_email"
	KindResetPassword = "reset_password"
	KindAccountSetup  = "account_setup"
)

// BunEmailOutbox maps to the email_outbox table. A row is a delivery
// obligation: once it is committed, the worker owns getting it through (or
// dead-lettering it), independently of whatever request created it.
type BunEmailOutbox struct {
	bun.BaseModel `bun:"table:email_outbox"`

	ID            string     `bun:"id,pk"          json:"id"`
	ToAddr        string     `bun:"to_addr,notnull" json:"toAddr"`
	Subject       string     `bun:"subject,notnull" json:"subject"`
	Body          string     `bun:"body,notnull"    json:"-"`
	Kind          string     `bun:"kind,notnull"    json:"kind"`
	RefID         *string    `bun:"ref_id"          json:"-"`
	Status        string     `bun:"status,notnull,default:'pending'" json:"status"`
	Attempts      int        `bun:"attempts,notnull,default:0" json:"attempts"`
	LastError     *string    `bun:"last_error"      json:"lastError"`
	NextAttemptAt time.Time  `bun:"next_attempt_at,notnull" json:"nextAttemptAt"`
	SentAt        *time.Time `bun:"sent_at"         json:"sentAt"`

	CreatedAt time.Time `bun:"created_at" json:"createdAt"`
	UpdatedAt time.Time `bun:"updated_at" json:"updatedAt"`
}

func newOutboxID() string { return uuid.NewString() }

// NewOutboxRow builds a row ready to be enqueued. NextAttemptAt is set to now
// so the worker picks it up on its next tick.
func NewOutboxRow(toAddr, subject, body, kind string, refID *string) *BunEmailOutbox {
	now := time.Now()
	return &BunEmailOutbox{
		ID:            newOutboxID(),
		ToAddr:        toAddr,
		Subject:       subject,
		Body:          body,
		Kind:          kind,
		RefID:         refID,
		Status:        StatusPending,
		NextAttemptAt: now,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
}
