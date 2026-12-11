// Package service runs the outbox delivery loop: claim due rows, deliver
// them over SMTP, retry with backoff, dead-letter the hopeless ones.
package service

import (
	"context"
	"log"
	"time"

	"github.com/clinicmanager/services/mail/repository"
)

// Mailer delivers a single email. The production implementation is
// SMTPMailer in cmd/server; tests use a fake.
type Mailer interface {
	Send(to, subject, body string) error
}

// Defaults for the poll loop.
const (
	DefaultPollInterval = 5 * time.Second
	DefaultBatchSize    = 20
)

// Run polls the outbox until ctx is canceled. It is designed to be started as
// a goroutine next to the HTTP server: one process, one poller, and the
// SKIP LOCKED claim keeps it correct even if a second instance ever appears.
func Run(ctx context.Context, repo repository.OutboxRepository, mailer Mailer, interval time.Duration, batchSize int) {
	if interval <= 0 {
		interval = DefaultPollInterval
	}
	if batchSize <= 0 {
		batchSize = DefaultBatchSize
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			log.Printf("mail outbox worker stopped")
			return
		case <-ticker.C:
			poll(ctx, repo, mailer, batchSize)
		}
	}
}

// poll is one tick: recover rows whose previous delivery died mid-flight,
// then claim a batch and deliver each row. Nothing here can panic out of the
// loop — every failure path just logs and lets the next tick try again.
func poll(ctx context.Context, repo repository.OutboxRepository, mailer Mailer, batchSize int) {
	if n, err := repo.ReclaimStale(ctx, repository.StaleWindow); err != nil {
		log.Printf("mail outbox stale reclaim failed: %v", err)
	} else if n > 0 {
		log.Printf("mail outbox reclaimed %d rows stuck in sending", n)
	}

	rows, err := repo.ClaimBatch(ctx, batchSize)
	if err != nil {
		log.Printf("mail outbox claim failed: %v", err)
		return
	}

	for _, m := range rows {
		if err := mailer.Send(m.ToAddr, m.Subject, m.Body); err != nil {
			if failErr := repo.Fail(ctx, m.ID, err.Error()); failErr != nil {
				// The row stays 'sending' and will be reclaimed as stale, so
				// the retry schedule is never lost even if this write fails.
				log.Printf("mail outbox fail-mark failed id=%s err=%v", m.ID, failErr)
			}
			log.Printf("mail outbox send failed: kind=%s to=%s attempt=%d err=%v", m.Kind, m.ToAddr, m.Attempts, err)
			continue
		}
		if sentErr := repo.MarkSent(ctx, []string{m.ID}); sentErr != nil {
			// Delivered but unmarked: the stale reclaim will hand it back and
			// re-send. A duplicate is less harmful than a lost invite.
			log.Printf("mail outbox sent but mark-sent failed id=%s err=%v (will re-send after reclaim)", m.ID, sentErr)
		}
	}
}
