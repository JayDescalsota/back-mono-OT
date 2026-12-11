package repository

import (
	"testing"
	"time"

	"github.com/clinicmanager/services/mail/db"
)

// The retry schedule: 1m, 2m, 4m, … doubling per attempt, dead-lettered at
// MaxAttempts. These exact delays are what the admin sees in next_attempt_at.
func TestPlanRetrySchedule(t *testing.T) {
	cases := []struct {
		attempts   int
		wantStatus string
		wantDelay  time.Duration
	}{
		{1, db.StatusPending, time.Minute},
		{2, db.StatusPending, 2 * time.Minute},
		{5, db.StatusPending, 16 * time.Minute},
		{9, db.StatusPending, 256 * time.Minute},
		{MaxAttempts, db.StatusFailed, 0},
		{MaxAttempts + 1, db.StatusFailed, 0},
	}
	for _, tc := range cases {
		status, delay := planRetry(tc.attempts)
		if status != tc.wantStatus || delay != tc.wantDelay {
			t.Fatalf("planRetry(%d) = (%q, %v), want (%q, %v)", tc.attempts, status, delay, tc.wantStatus, tc.wantDelay)
		}
	}
}

func TestNewOutboxRowDefaults(t *testing.T) {
	ref := "ref-1"
	row := db.NewOutboxRow("to@x.com", "s", "b", db.KindInvite, &ref)

	if row.ID == "" || row.Status != db.StatusPending {
		t.Fatalf("row defaults wrong: %+v", row)
	}
	if row.RefID == nil || *row.RefID != "ref-1" {
		t.Fatalf("ref not set: %+v", row.RefID)
	}
	if d := time.Since(row.NextAttemptAt); d < 0 || d > time.Second {
		t.Fatalf("next attempt should be ~now: %v", d)
	}
}
