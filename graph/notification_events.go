package graph

// Event notifications are raised here, at the orchestration layer, so domain
// services stay unaware of the inbox. Delivery is best-effort: a failed
// notification must never roll back a booking or a sent message.

import (
	"context"
	"fmt"
	"time"
	_ "time/tzdata" // branch timezones must resolve even in a minimal container

	bookingdb "github.com/clinicmanager/services/booking/db"
	notificationservice "github.com/clinicmanager/services/notification/service"
)

// appointmentWhen renders the appointment start in the branch's wall-clock
// time. The database stores UTC instants; formatting them in the server's
// zone (usually UTC) would tell a Manila clinic that a 1 AM booking is 5 PM
// the day before.
func appointmentWhen(start time.Time, timezone string) string {
	location, err := time.LoadLocation(timezone)
	if err != nil || location == nil {
		return start.UTC().Format("Mon, Jan 2 2006 3:04 PM") + " UTC"
	}
	return start.In(location).Format("Mon, Jan 2 2006 3:04 PM")
}

// branchTimezone resolves the timezone used to render appointment times.
// Falls back to UTC when the branch cannot be read.
func (r *Resolver) branchTimezone(ctx context.Context, branchID string) string {
	if r.BookingService == nil || r.BookingService.BranchTimezone == nil || branchID == "" {
		return "UTC"
	}
	timezone, err := r.BookingService.BranchTimezone(ctx, branchID)
	if err != nil || timezone == "" {
		return "UTC"
	}
	return timezone
}

func (r *Resolver) notifyAppointment(
	ctx context.Context,
	appointment *bookingdb.BunAppointment,
	action, title string,
	body func(a *bookingdb.BunAppointment, when string) string,
) {
	if r.NotificationService == nil || appointment == nil || appointment.PractitionerID == nil {
		return
	}
	when := appointmentWhen(appointment.StartAt, r.branchTimezone(ctx, appointment.BranchID))
	_ = r.NotificationService.NotifyAppointment(
		ctx,
		*appointment.PractitionerID,
		notificationservice.ModuleBooking,
		action,
		title,
		body(appointment, when),
		appointment.ID,
	)
}

func (r *Resolver) notifyNewAppointment(ctx context.Context, appointment *bookingdb.BunAppointment) {
	r.notifyAppointment(ctx, appointment, notificationservice.ActionCreated, "New appointment", func(_ *bookingdb.BunAppointment, when string) string {
		return fmt.Sprintf("A new appointment was booked for %s.", when)
	})
}

func (r *Resolver) notifyConfirmedAppointment(ctx context.Context, appointment *bookingdb.BunAppointment) {
	r.notifyAppointment(ctx, appointment, notificationservice.ActionConfirmed, "Appointment confirmed", func(_ *bookingdb.BunAppointment, when string) string {
		return fmt.Sprintf("The appointment on %s is confirmed.", when)
	})
}

func (r *Resolver) notifyCancelledAppointment(ctx context.Context, appointment *bookingdb.BunAppointment) {
	r.notifyAppointment(ctx, appointment, notificationservice.ActionCancelled, "Appointment cancelled", func(a *bookingdb.BunAppointment, when string) string {
		if a.CancellationReason != "" {
			return fmt.Sprintf("The appointment on %s was cancelled: %s", when, a.CancellationReason)
		}
		return fmt.Sprintf("The appointment on %s was cancelled.", when)
	})
}

func (r *Resolver) notifyRescheduledAppointment(ctx context.Context, appointment *bookingdb.BunAppointment) {
	r.notifyAppointment(ctx, appointment, notificationservice.ActionRescheduled, "Appointment rescheduled", func(_ *bookingdb.BunAppointment, when string) string {
		return fmt.Sprintf("The appointment moved to %s.", when)
	})
}
