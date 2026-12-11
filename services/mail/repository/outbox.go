// Package repository owns every SQL statement for the email outbox.
package repository

import (
	"context"
	"time"

	"github.com/uptrace/bun"

	"github.com/clinicmanager/services/mail/db"
)

// Retry policy: exponential backoff from BaseBackoff (doubling per attempt)
// up to MaxBackoff; after MaxAttempts the row is dead-lettered (status
// 'failed') and left for a human — the worker never retries a dead letter.
const (
	BaseBackoff   = time.Minute
	MaxBackoff    = 6 * time.Hour
	MaxAttempts   = 10
	StaleWindow   = 5 * time.Minute // 'sending' rows older than this are presumed crashed
	errorLogLimit = 500             // last_error is a diagnostic snippet, not a blob
)

// planRetry is the pure heart of the retry policy. attempts is the number of
// delivery attempts already made (the claim increments it).
func planRetry(attempts int) (status string, delay time.Duration) {
	if attempts >= MaxAttempts {
		return db.StatusFailed, 0
	}
	delay = BaseBackoff
	for i := 1; i < attempts; i++ {
		delay *= 2
		if delay > MaxBackoff {
			delay = MaxBackoff
			break
		}
	}
	return db.StatusPending, delay
}

// OutboxRepository is what mail producers (tenant, auth services) and the
// worker depend on. Producers may hold only this interface; the concrete
// OutboxRepo is built once in main wiring.
type OutboxRepository interface {
	// Enqueue adds a standalone mail obligation (no surrounding business row).
	Enqueue(ctx context.Context, row *db.BunEmailOutbox) error

	// EnqueueAtomic runs the caller's business write and the outbox insert in
	// ONE database transaction — the actual transactional-outbox guarantee:
	// if either fails, neither happens, so a committed business row can never
	// be missing its mail, and an enqueued mail can never lack its row.
	EnqueueAtomic(ctx context.Context, row *db.BunEmailOutbox, write func(ctx context.Context, tx bun.Tx) error) error

	// ClaimBatch atomically grabs up to limit due pending rows (FOR UPDATE
	// SKIP LOCKED, so multiple workers would not collide) and marks them
	// 'sending' with attempts incremented.
	ClaimBatch(ctx context.Context, limit int) ([]*db.BunEmailOutbox, error)

	// MarkSent finalizes delivered rows.
	MarkSent(ctx context.Context, ids []string) error

	// Fail records the delivery error and schedules the next attempt with
	// backoff, or dead-letters the row after MaxAttempts.
	Fail(ctx context.Context, id string, errMsg string) error

	// ReclaimStale returns rows stuck in 'sending' (the worker died mid-send)
	// to 'pending' so they get another chance.
	ReclaimStale(ctx context.Context, olderThan time.Duration) (int64, error)
}

// OutboxRepo is the Postgres implementation. One shared pool: the outbox and
// the business tables it joins with live in the same database, which is what
// makes EnqueueAtomic a single local transaction.
type OutboxRepo struct {
	db *bun.DB
}

func NewOutboxRepo(d *bun.DB) *OutboxRepo {
	return &OutboxRepo{db: d}
}

func (r *OutboxRepo) Enqueue(ctx context.Context, row *db.BunEmailOutbox) error {
	_, err := r.db.NewInsert().Model(row).Exec(ctx)
	return err
}

func (r *OutboxRepo) EnqueueAtomic(ctx context.Context, row *db.BunEmailOutbox, write func(ctx context.Context, tx bun.Tx) error) error {
	return r.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := write(ctx, tx); err != nil {
			return err
		}
		_, err := tx.NewInsert().Model(row).Exec(ctx)
		return err
	})
}

func (r *OutboxRepo) ClaimBatch(ctx context.Context, limit int) ([]*db.BunEmailOutbox, error) {
	if limit <= 0 {
		limit = 1
	}
	var rows []*db.BunEmailOutbox
	const query = `
		UPDATE email_outbox
		SET status = 'sending',
		    attempts = attempts + 1,
		    updated_at = NOW()
		WHERE id IN (
			SELECT id FROM email_outbox
			WHERE status = 'pending' AND next_attempt_at <= NOW()
			ORDER BY next_attempt_at
			FOR UPDATE SKIP LOCKED
			LIMIT ?
		)
		RETURNING *`
	err := r.db.NewRaw(query, limit).Scan(ctx, &rows)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *OutboxRepo) MarkSent(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := r.db.NewUpdate().Model((*db.BunEmailOutbox)(nil)).
		Set("status = ?", db.StatusSent).
		Set("sent_at = NOW()").
		Set("updated_at = NOW()").
		Where("id IN (?)", bun.In(ids)).
		Exec(ctx)
	return err
}

func (r *OutboxRepo) Fail(ctx context.Context, id string, errMsg string) error {
	if len(errMsg) > errorLogLimit {
		errMsg = errMsg[:errorLogLimit]
	}
	row := new(db.BunEmailOutbox)
	if err := r.db.NewSelect().Model(row).Where("id = ?", id).Scan(ctx); err != nil {
		return err
	}
	status, delay := planRetry(row.Attempts)
	next := time.Now()
	if delay > 0 {
		next = next.Add(delay)
	}
	_, err := r.db.NewUpdate().Model(row).
		Set("status = ?", status).
		Set("last_error = ?", errMsg).
		Set("next_attempt_at = ?", next).
		Set("updated_at = NOW()").
		Where("id = ?", id).
		Exec(ctx)
	return err
}

func (r *OutboxRepo) ReclaimStale(ctx context.Context, olderThan time.Duration) (int64, error) {
	res, err := r.db.NewUpdate().Model((*db.BunEmailOutbox)(nil)).
		Set("status = ?", db.StatusPending).
		Set("updated_at = NOW()").
		Where("status = ?", db.StatusSending).
		Where("updated_at < NOW() - (? * INTERVAL '1 minute')", int64(olderThan.Minutes())).
		Exec(ctx)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
