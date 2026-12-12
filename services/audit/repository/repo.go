// Package repository provides async batch inserts and query access for
// user_activity_logs — the structured audit trail for GraphQL mutations.
package repository

import (
	"context"
	"sync"
	"time"

	"github.com/clinicmanager/services/audit/db"
	"github.com/clinicmanager/shared/logger"
	"github.com/uptrace/bun"
)

const (
	// BatchFlushInterval controls how often the background goroutine
	// flushes buffered rows to the database.
	BatchFlushInterval = 2 * time.Second

	// BatchSize controls how many rows are collected before a flush.
	BatchSize = 50
)

// Outbox is an async, batched writer for audit logs. It is designed to be
// called from HTTP middleware — the caller never blocks on database latency.
type Outbox struct {
	raw  *bun.DB
	ch   chan *db.BunUserActivityLog
	done chan struct{}
	wg   sync.WaitGroup
}

// NewOutbox creates a background goroutine that drains the channel and
// batch-inserts rows into user_activity_logs. The caller owns the returned
// *bun.DB but must call Close() when the application shuts down.
func NewOutbox(raw *bun.DB) *Outbox {
	o := &Outbox{
		raw:  raw,
		ch:   make(chan *db.BunUserActivityLog, 1000),
		done: make(chan struct{}),
	}
	o.wg.Add(1)
	go o.flushLoop()
	return o
}

// Log posts an audit row to the buffer. If the buffer is full the call
// logs to stdio instead — this is the fallback path so middleware latency
// stays zero even under extreme load.
func (o *Outbox) Log(row *db.BunUserActivityLog) {
	select {
	case o.ch <- row:
	default:
		// Buffer full — degrade gracefully. Log to stdio instead of
		// blocking the HTTP handler.
		logger.Warn(context.Background(), "audit buffer full, dropping to stdio",
			"op", row.OpName,
			"user", *row.UserID,
			"status", row.Status,
		)
	}
}

// Close drains remaining items and stops the flush goroutine.
// The flush goroutine owns the channel — Close only signals shutdown and
// waits for it to exit, so no row is lost or processed twice.
func (o *Outbox) Close() {
	close(o.done)
	o.wg.Wait()
}

// flushLoop wakes periodically or when a batch is ready, whichever comes first.
func (o *Outbox) flushLoop() {
	defer o.wg.Done()
	ticker := time.NewTicker(BatchFlushInterval)
	defer ticker.Stop()

	var buf []*db.BunUserActivityLog

	for {
		select {
		case <-o.done:
			// Drain remaining
			for len(o.ch) > 0 {
				buf = append(buf, <-o.ch)
			}
			o.insertBatch(buf)
			return
		case row := <-o.ch:
			buf = append(buf, row)
			if len(buf) >= BatchSize {
				o.insertBatch(buf)
				buf = buf[:0]
			}
		case <-ticker.C:
			if len(buf) > 0 {
				o.insertBatch(buf)
				buf = buf[:0]
			}
		}
	}
}

// insertBatch writes a batch of rows. It wraps the entire batch in a
// transaction so either all rows succeed or none do.
func (o *Outbox) insertBatch(rows []*db.BunUserActivityLog) {
	if len(rows) == 0 {
		return
	}

	tx, err := o.raw.Begin()
	if err != nil {
		logger.Error(context.Background(), "audit batch transaction failed", "error", err)
		return
	}
	defer tx.Rollback()

	q := tx.NewInsert().Model(&rows)
	res, err := q.Exec(context.Background())
	if err != nil {
		logger.Error(context.Background(), "audit batch insert failed", "error", err, "batchSize", len(rows))
		return
	}
	_ = res // RowsAffected not needed — insert err is nil means success.

	if err := tx.Commit(); err != nil {
		logger.Error(context.Background(), "audit batch commit failed", "error", err)
	}
}

// QueryLogs reads the last N entries for the admin activity endpoint.
type ActivityLogQuery struct {
	Limit  int
	Offset int
	From   *time.Time // optional lower bound
	To     *time.Time // optional upper bound
	UserID *string    // optional filter
}

// ActivityLogRow is the shape returned by ListActivityLogs.
type ActivityLogRow struct {
	ID         string    `json:"id"`
	UserID     *string   `json:"userId"`
	BranchID   *string   `json:"branchId"`
	AppID      *string   `json:"appId"`
	IP         string    `json:"ip"`
	OpName     string    `json:"opName"`
	DurationMs int64     `json:"durationMs"`
	CreatedAt  time.Time `json:"createdAt"`
	Status     int       `json:"status"`
}

// ListActivityLogs queries the audit trail with pagination and filters.
func (o *Outbox) ListActivityLogs(ctx context.Context, q ActivityLogQuery) ([]ActivityLogRow, error) {
	// Initialize to an empty slice so the JSON response is `[]` instead of `null`.
	rows := make([]ActivityLogRow, 0)
	query := o.raw.NewSelect().
		Model((*db.BunUserActivityLog)(nil)).
		Column("id", "user_id", "branch_id", "app_id", "ip", "op_name", "duration_ms", "created_at", "status").
		Order("created_at DESC").
		Limit(q.Limit).
		Offset(q.Offset)

	if q.From != nil {
		query = query.Where("created_at >= ?", *q.From)
	}
	if q.To != nil {
		query = query.Where("created_at <= ?", *q.To)
	}
	if q.UserID != nil && *q.UserID != "" {
		query = query.Where("user_id = ?", *q.UserID)
	}

	err := query.Scan(ctx, &rows)
	return rows, err
}
