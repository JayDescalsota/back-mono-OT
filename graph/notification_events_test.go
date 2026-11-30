package graph

import (
	"testing"
	"time"
)

func TestAppointmentWhenUsesBranchTimezone(t *testing.T) {
	// 2026-11-30 17:00 UTC is 1 AM on Dec 1 in Manila. Formatting in the
	// server's UTC zone would have said "Mon, Nov 30 2026 5:00 PM".
	start := time.Date(2026, 11, 30, 17, 0, 0, 0, time.UTC)

	got := appointmentWhen(start, "Asia/Manila")
	if got != "Tue, Dec 1 2026 1:00 AM" {
		t.Fatalf("expected Manila wall-clock time, got %q", got)
	}
}

func TestAppointmentWhenFallsBackToUTC(t *testing.T) {
	start := time.Date(2026, 11, 30, 17, 0, 0, 0, time.UTC)

	got := appointmentWhen(start, "Not/AZone")
	if got != "Mon, Nov 30 2026 5:00 PM UTC" {
		t.Fatalf("expected an explicit UTC label, got %q", got)
	}
}

func TestAppointmentWhenHonoursNegativeOffsets(t *testing.T) {
	start := time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC)

	got := appointmentWhen(start, "America/New_York")
	if got != "Mon, Nov 30 2026 8:00 PM" {
		t.Fatalf("expected New York wall-clock time, got %q", got)
	}
}
