package service

import (
	"testing"
	"time"
)

func TestParseTimeRejectsMalformedRFC3339(t *testing.T) {
	if _, err := parseTime("not-a-timestamp"); err == nil {
		t.Fatal("parseTime() accepted malformed RFC3339 input")
	}
}

func TestSameCalendarDayInLocationUsesBranchDate(t *testing.T) {
	location, err := time.LoadLocation("Asia/Manila")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, time.January, 1, 1, 0, 0, 0, time.UTC)
	now := time.Date(2025, time.December, 31, 17, 0, 0, 0, time.UTC)

	if !sameCalendarDayInLocation(start, now, location) {
		t.Fatal("timestamps on the same branch-local day were treated as different days")
	}
	if sameCalendarDayInLocation(start, now, time.UTC) {
		t.Fatal("timestamps on different UTC dates were treated as the same day")
	}
}
