package service

import (
	"fmt"
	"strings"
	"time"

	"github.com/clinicmanager/services/hr/db"
)

// Attendance statuses surfaced by DailySummary.
const (
	AttendancePresent = "present"
	AttendanceLate    = "late"
	AttendanceAbsent  = "absent"
	AttendanceOnLeave = "on-leave"
	AttendanceRestDay = "rest-day"
	AttendanceNoShift = "no-shift"
	AttendanceOpen    = "open"
)

// AttendanceSummary is one person's computed day. Lateness, undertime and
// overtime are DERIVED from shift windows and clock times — never stored —
// so shift edits recompute cleanly.
type AttendanceSummary struct {
	UserID               string
	Date                 string
	ShiftID              *string
	ShiftName            *string
	ClockIn              *string
	ClockOut             *string
	LateMinutes          int
	UndertimeMinutes     int
	OvertimeMinutes      int
	Status               string
	HasPendingCorrection bool
}

var validExceptionKinds = map[string]bool{
	"absence": true, "leave": true, "correction": true, "overtime": true,
}

var validExceptionStatuses = map[string]bool{
	"pending": true, "approved": true, "rejected": true,
}

var validWeekdays = map[string]bool{
	"Sunday": true, "Monday": true, "Tuesday": true, "Wednesday": true,
	"Thursday": true, "Friday": true, "Saturday": true,
}

// parseShiftTime validates HH:MM and returns minutes since midnight.
func parseShiftTime(s, field string) (int, error) {
	t := strings.TrimSpace(s)
	parsed, err := time.Parse("15:04", t)
	if err != nil {
		return 0, fmt.Errorf("%s must be HH:MM", field)
	}
	return parsed.Hour()*60 + parsed.Minute(), nil
}

func parseRestDays(s string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, part := range strings.Split(s, ",") {
		day := strings.TrimSpace(part)
		if day == "" {
			continue
		}
		// Accept "sat"/"Saturday" (case-insensitive) and normalize.
		normalized := strings.ToUpper(day[:1]) + strings.ToLower(day[1:])
		if len(day) == 3 {
			for full := range validWeekdays {
				if strings.EqualFold(full[:3], day) {
					normalized = full
					break
				}
			}
		}
		if !validWeekdays[normalized] {
			return nil, fmt.Errorf("unknown weekday %q in rest days", day)
		}
		out[normalized] = true
	}
	return out, nil
}

// wallMinutes extracts wall-clock minutes of a timestamp in loc.
func wallMinutes(t time.Time, loc *time.Location) int {
	inLoc := t.In(loc)
	return inLoc.Hour()*60 + inLoc.Minute()
}

// formatClock renders a clock timestamp for the API, preserving instants.
func formatClock(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format(time.RFC3339)
	return &s
}

// SummarizeDay computes one person's day from shift, record and exceptions.
// Pure function of its inputs (branch timezone supplied by the caller) so
// payroll and reports share identical math, covered by unit tests.
func SummarizeDay(date string, shift *db.BunHRShift, record *db.BunHRAttendanceRecord, exceptions []*db.BunHRAttendanceException, loc *time.Location) AttendanceSummary {
	if loc == nil {
		loc = time.UTC
	}
	s := AttendanceSummary{Date: date, Status: AttendanceNoShift}

	day, err := time.Parse("2006-01-02", date)
	if err != nil {
		s.Status = AttendanceAbsent
		return s
	}

	// Approved leave/absence wins over everything except an actual record?
	// No: an approved leave excuses the day even when a stray clock exists.
	for _, e := range exceptions {
		if e == nil || e.Status != "approved" {
			continue
		}
		switch e.Kind {
		case "leave":
			s.Status = AttendanceOnLeave
			return s
		case "absence":
			s.Status = AttendanceAbsent
			return s
		}
	}
	for _, e := range exceptions {
		if e != nil && e.Kind == "correction" && e.Status == "pending" {
			s.HasPendingCorrection = true
		}
	}

	if shift == nil || !shift.IsActive {
		return s
	}
	s.ShiftID = &shift.ID
	s.ShiftName = &shift.Name

	rest, err := parseRestDays(shift.RestDays)
	if err == nil && rest[day.Weekday().String()] {
		s.Status = AttendanceRestDay
		return s
	}

	start, err := parseShiftTime(shift.StartTime, "startTime")
	if err != nil {
		s.Status = AttendanceAbsent
		return s
	}
	end, err := parseShiftTime(shift.EndTime, "endTime")
	if err != nil {
		s.Status = AttendanceAbsent
		return s
	}
	if end <= start {
		end += 24 * 60 // overnight span
	}

	if record == nil || record.ClockIn == nil {
		s.Status = AttendanceAbsent
		if record != nil {
			s.ClockIn = formatClock(record.ClockIn)
			s.ClockOut = formatClock(record.ClockOut)
		}
		return s
	}
	s.ClockIn = formatClock(record.ClockIn)
	s.ClockOut = formatClock(record.ClockOut)

	inMinutes := wallMinutes(*record.ClockIn, loc)
	// Overnight shifts: a clock-in after midnight belongs to the span.
	if end > 24*60 && inMinutes < start-12*60 {
		inMinutes += 24 * 60
	}
	if late := inMinutes - (start + shift.GraceMinutes); late > 0 {
		s.LateMinutes = late
	}

	if record.ClockOut == nil {
		s.Status = AttendanceOpen
		return s
	}
	outMinutes := wallMinutes(*record.ClockOut, loc)
	if end > 24*60 && outMinutes < start {
		outMinutes += 24 * 60
	}
	if under := end - outMinutes; under > 0 {
		// Only count undertime when they actually showed up.
		s.UndertimeMinutes = under
	}
	if over := outMinutes - end; over > 0 {
		s.OvertimeMinutes = over
	}

	if s.LateMinutes > 0 {
		s.Status = AttendanceLate
	} else {
		s.Status = AttendancePresent
	}
	return s
}
