package graph

import (
	bookingservice "github.com/clinicmanager/services/booking/service"
	messagingservice "github.com/clinicmanager/services/messaging/service"
	notificationservice "github.com/clinicmanager/services/notification/service"
	patientservice "github.com/clinicmanager/services/patient/service"
	paymentservice "github.com/clinicmanager/services/payment/service"
	templateservice "github.com/clinicmanager/services/template/service"
	tenantservice "github.com/clinicmanager/services/tenant/service"
	userservice "github.com/clinicmanager/services/user/service"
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
	}
}
