package model

import "fmt"

// Topic is one subscribable notification topic, identified by the module and
// action that produced it (booking.created, messaging.received, …).
type Topic struct {
	Module      string
	Action      string
	Label       string
	Description string
}

func (t Topic) Key() string { return t.Module + "." + t.Action }

// Catalog is the single source of truth for what users can subscribe to.
// Adding an event here is what makes it appear in the preference checklist.
var Catalog = []Topic{
	{"booking", "created", "Appointment booked", "A new appointment is booked for you."},
	{"booking", "confirmed", "Appointment confirmed", "An appointment on your schedule is confirmed."},
	{"booking", "cancelled", "Appointment cancelled", "An appointment on your schedule is cancelled."},
	{"booking", "rescheduled", "Appointment rescheduled", "An appointment moves to a new time."},
	{"booking", "assigned", "Appointment assigned", "An appointment is assigned to you."},
}

// LookupTopic returns the catalog entry for a module/action pair.
func LookupTopic(module, action string) (Topic, bool) {
	for _, topic := range Catalog {
		if topic.Module == module && topic.Action == action {
			return topic, true
		}
	}
	return Topic{}, false
}

// ValidateTopic rejects module/action pairs that are not in the catalog.
func ValidateTopic(module, action string) error {
	if _, ok := LookupTopic(module, action); !ok {
		return fmt.Errorf("unknown notification topic %s.%s", module, action)
	}
	return nil
}

// ModuleLabel is a friendly name for the checklist groups.
func ModuleLabel(module string) string {
	switch module {
	case "booking":
		return "Appointments"
	default:
		return module
	}
}
