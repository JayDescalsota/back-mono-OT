package graph

import (
	bookingservice "github.com/clinicmanager/services/booking/service"
	hrservice "github.com/clinicmanager/services/hr/service"
	messagingservice "github.com/clinicmanager/services/messaging/service"
	notificationservice "github.com/clinicmanager/services/notification/service"
	patientservice "github.com/clinicmanager/services/patient/service"
	paymentservice "github.com/clinicmanager/services/payment/service"
	templateservice "github.com/clinicmanager/services/template/service"
	tenantservice "github.com/clinicmanager/services/tenant/service"
	userservice "github.com/clinicmanager/services/user/service"

	"github.com/clinicmanager/shared/logbuf"
	"github.com/clinicmanager/shared/resolverlog"
)

// Resolver holds all domain services for the monolith single executable schema.
type Resolver struct {
	AuthService         *userservice.AuthService
	UserService         *userservice.UserService
	TenantService       *tenantservice.TenantService
	PatientService      *patientservice.PatientService
	BookingService      *bookingservice.BookingService
	MessagingService    *messagingservice.MessagingService
	PaymentService      *paymentservice.PaymentService
	TemplateService     *templateservice.TemplateService
	NotificationService *notificationservice.NotificationService
	HRService           *hrservice.HRService
	resolverLogger      *resolverlog.Logger
}

func NewResolver(
	auth *userservice.AuthService,
	user *userservice.UserService,
	tenant *tenantservice.TenantService,
	patient *patientservice.PatientService,
	booking *bookingservice.BookingService,
	messaging *messagingservice.MessagingService,
	payment *paymentservice.PaymentService,
	template *templateservice.TemplateService,
	notification *notificationservice.NotificationService,
	hr *hrservice.HRService,
	ring *logbuf.Ring,
) *Resolver {
	return &Resolver{
		AuthService:         auth,
		UserService:         user,
		TenantService:       tenant,
		PatientService:      patient,
		BookingService:      booking,
		MessagingService:    messaging,
		PaymentService:      payment,
		TemplateService:     template,
		NotificationService: notification,
		HRService:           hr,
		resolverLogger:      resolverlog.New(ring),
	}
}
