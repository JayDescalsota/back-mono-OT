package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/uptrace/bun"

	bookingrepo "github.com/clinicmanager/services/booking/repository"
	bookingservice "github.com/clinicmanager/services/booking/service"
	hrrepo "github.com/clinicmanager/services/hr/repository"
	hrservice "github.com/clinicmanager/services/hr/service"
	mailrepo "github.com/clinicmanager/services/mail/repository"
	messagingrepo "github.com/clinicmanager/services/messaging/repository"
	messagingservice "github.com/clinicmanager/services/messaging/service"
	notificationrepo "github.com/clinicmanager/services/notification/repository"
	notificationservice "github.com/clinicmanager/services/notification/service"
	patientrepo "github.com/clinicmanager/services/patient/repository"
	patientservice "github.com/clinicmanager/services/patient/service"
	paymentrepo "github.com/clinicmanager/services/payment/repository"
	paymentservice "github.com/clinicmanager/services/payment/service"
	templaterepo "github.com/clinicmanager/services/template/repository"
	templateservice "github.com/clinicmanager/services/template/service"
	tenantrepo "github.com/clinicmanager/services/tenant/repository"
	tenantservice "github.com/clinicmanager/services/tenant/service"
	userrepo "github.com/clinicmanager/services/user/repository"
	userservice "github.com/clinicmanager/services/user/service"
	sharedCtx "github.com/clinicmanager/shared/context"
	sharedDB "github.com/clinicmanager/shared/db"
	"github.com/clinicmanager/shared/gcs"
	"github.com/clinicmanager/shared/logger"
)

// Token lifetimes for auth sessions. Short access tokens limit damage if
// leaked; long refresh tokens keep users signed in for a week.
const (
	accessTokenTTL  = 15 * time.Minute
	refreshTokenTTL = 7 * 24 * time.Hour
)

// Repositories groups every domain's database access in one place.
// Rule: ONLY repositories may touch the database. Services and GraphQL
// resolvers never see *bun.DB — they go through these.
type Repositories struct {
	Users         *userrepo.UserRepo
	Tenants       *tenantrepo.TenantRepo
	Patients      *patientrepo.PatientRepository
	Bookings      *bookingrepo.BookingRepository
	Messaging     *messagingrepo.MessagingRepository
	Payments      paymentrepo.PaymentRepository
	Templates     *templaterepo.TemplateRepo
	Notifications *notificationrepo.NotificationRepository
	Mail          *mailrepo.OutboxRepo
	HR            *hrrepo.HRRepositoryImpl
	HRAttendance  *hrrepo.HRAttendanceRepositoryImpl
	HRPayroll     *hrrepo.HRPayrollRepositoryImpl
}

// newRepositories builds one repository per domain on the shared DB pool.
// All domains read/write the same Postgres database; table prefixes
// (users_*, tenant_*, booking_*, …) keep their rows apart.
func newRepositories(db *bun.DB) Repositories {
	dbSet := sharedDB.NewDBSet(db)
	return Repositories{
		Users:         userrepo.NewUserRepo(dbSet),
		Tenants:       tenantrepo.NewTenantRepo(dbSet),
		Patients:      patientrepo.NewPatientRepository(dbSet),
		Bookings:      bookingrepo.NewBookingRepository(dbSet),
		Messaging:     messagingrepo.NewMessagingRepository(dbSet),
		Payments:      paymentrepo.NewPaymentRepository(dbSet),
		Templates:     templaterepo.NewTemplateRepo(dbSet),
		Notifications: notificationrepo.NewNotificationRepository(dbSet),
		Mail:          mailrepo.NewOutboxRepo(db),
		HR:            hrrepo.NewHRRepository(dbSet),
		HRAttendance:  hrrepo.NewHRAttendanceRepository(dbSet),
		HRPayroll:     hrrepo.NewHRPayrollRepository(dbSet),
	}
}

// Services groups every domain's business logic in one place.
// Each service only talks to its own repository (plus Redis for cache).
type Services struct {
	Auth          *userservice.AuthService
	Users         *userservice.UserService
	Tenants       *tenantservice.TenantService
	Patients      *patientservice.PatientService
	Bookings      *bookingservice.BookingService
	Messaging     *messagingservice.MessagingService
	Payments      *paymentservice.PaymentService
	Templates     *templateservice.TemplateService
	Notifications *notificationservice.NotificationService
	Hr            *hrservice.HRService
}

// newServices builds the business-logic layer on top of the repositories.
// Constructor arguments are the service's collaborators — nothing else.
func newServices(cfg Config, repos Repositories, redisClient *redis.Client) Services {
	auth := userservice.NewAuthService(repos.Users, cfg.JWTSecret, repos.Mail, cfg.BaseURL, accessTokenTTL, refreshTokenTTL)
	auth.FrontendURL = cfg.FrontendURL

	paymentGateway := paymentservice.NewPayMongoGateway(
		cfg.PayMongoSecretKey,
		cfg.PayMongoWebhookSecret,
		cfg.PayMongoPaymentMethods,
	)
	payments := paymentservice.NewPaymentService(repos.Payments, redisClient, paymentGateway, cfg.FrontendURL)
	payments.SuccessURL = cfg.PayMongoSuccessURL
	payments.CancelURL = cfg.PayMongoCancelURL

	tenants := tenantservice.NewTenantService(repos.Tenants, redisClient)
	tenants.MailOutbox = repos.Mail
	templateAuthorization := func(ctx context.Context, action string) error {
		scope := sharedCtx.FromContext(ctx)
		if scope.UserID == "" || scope.TenantID == "" || scope.BranchID == "" {
			return fmt.Errorf("unauthorized: active branch and user required")
		}
		assignments, err := tenants.GetAssignmentsByUserAndTenant(ctx, scope.UserID, scope.TenantID)
		if err != nil {
			return err
		}
		for _, assignment := range assignments {
			if assignment == nil || !assignment.IsActive || assignment.Branch == nil || assignment.Branch.ID != scope.BranchID || assignment.Role == nil {
				continue
			}
			permissions, err := tenants.GetPermissionsByRole(ctx, assignment.Role.ID)
			if err != nil {
				return err
			}
			for _, permission := range permissions {
				if permission.Resource != "admin.templates" {
					continue
				}
				if permission.Action == action ||
					(action == "read" && (permission.Action == "access" || permission.Action == "write")) {
					return nil
				}
			}
		}
		return fmt.Errorf("forbidden: template permission required")
	}
	serviceManagementAuthorization := func(ctx context.Context, action string) error {
		scope := sharedCtx.FromContext(ctx)
		if scope.UserID == "" || scope.TenantID == "" || scope.BranchID == "" {
			return fmt.Errorf("unauthorized: active branch and user required")
		}
		assignments, err := tenants.GetAssignmentsByUserAndTenant(ctx, scope.UserID, scope.TenantID)
		if err != nil {
			return err
		}
		for _, assignment := range assignments {
			if assignment == nil || !assignment.IsActive || assignment.Branch == nil || assignment.Branch.ID != scope.BranchID || assignment.Role == nil {
				continue
			}
			permissions, err := tenants.GetPermissionsByRole(ctx, assignment.Role.ID)
			if err != nil {
				return err
			}
			for _, permission := range permissions {
				if permission.Resource != "admin.services" {
					continue
				}
				if permission.Action == action ||
					(action == "read" && (permission.Action == "access" || permission.Action == "write")) {
					return nil
				}
			}
		}
		return fmt.Errorf("forbidden: service management permission required")
	}
	payments.ServiceManagementAuthorization = serviceManagementAuthorization
	templateMembership := func(ctx context.Context) error {
		scope := sharedCtx.FromContext(ctx)
		if scope.UserID == "" || scope.TenantID == "" || scope.BranchID == "" {
			return fmt.Errorf("unauthorized: active branch and user required")
		}
		assignments, err := tenants.GetAssignmentsByUserAndTenant(ctx, scope.UserID, scope.TenantID)
		if err != nil {
			return err
		}
		for _, assignment := range assignments {
			if assignment != nil && assignment.IsActive && assignment.Branch != nil && assignment.Branch.ID == scope.BranchID {
				return nil
			}
		}
		return fmt.Errorf("forbidden: branch membership required")
	}
	templateServiceScope := func(ctx context.Context, appointmentTypeID string, disciplineID *string) error {
		if appointmentTypeID == "" {
			return nil
		}
		appointmentType, err := repos.Bookings.GetAppointmentTypeByID(ctx, appointmentTypeID)
		if err != nil {
			return err
		}
		if appointmentType == nil || !appointmentType.IsActive {
			return fmt.Errorf("the selected service is no longer available")
		}
		if disciplineID == nil || *disciplineID == "" {
			if appointmentType.DisciplineMode == "required" {
				return fmt.Errorf("choose a discipline for this service")
			}
			return nil
		}
		discipline, err := repos.Bookings.GetTherapyDisciplineByID(ctx, *disciplineID)
		if err != nil {
			return err
		}
		if discipline == nil || !discipline.IsActive {
			return fmt.Errorf("the selected discipline is no longer available")
		}
		offered, err := repos.Bookings.ListDisciplinesByType(ctx, appointmentTypeID)
		if err != nil {
			return err
		}
		for _, candidate := range offered {
			if candidate.ID == *disciplineID {
				return nil
			}
		}
		return fmt.Errorf("the selected discipline is not offered for this service")
	}
	templates := templateservice.NewTemplateService(repos.Templates, templateAuthorization, templateMembership)
	templates.ValidateService = templateServiceScope

	bookings := bookingservice.NewBookingService(repos.Bookings, redisClient)
	bookings.Payments = payments
	bookings.ServiceCatalogAuthorization = serviceManagementAuthorization
	// A service names the roles that may provide it; those come from the
	// branch's own tenant roles, and a staff member's live role comes from
	// their assignment (booking_practitioner_branches.role is not kept in sync).
	bookings.ProviderRoleNames = func(ctx context.Context) ([]string, error) {
		scope := sharedCtx.FromContext(ctx)
		if scope.BranchID == "" {
			return nil, nil
		}
		roles, err := tenants.GetRolesByBranch(ctx, scope.BranchID)
		if err != nil {
			return nil, err
		}
		names := make([]string, 0, len(roles))
		for _, role := range roles {
			if role == nil || !role.IsActive {
				continue
			}
			names = append(names, role.Name)
		}
		return names, nil
	}
	bookings.PractitionerRoleNames = func(ctx context.Context, practitionerID string) ([]string, error) {
		scope := sharedCtx.FromContext(ctx)
		if practitionerID == "" || scope.UserID == "" || scope.TenantID == "" {
			return nil, nil
		}
		assignments, err := tenants.GetAssignmentsByUser(ctx, practitionerID)
		if err != nil {
			return nil, err
		}
		names := make([]string, 0, len(assignments))
		for _, assignment := range assignments {
			if assignment == nil || !assignment.IsActive || assignment.Role == nil {
				continue
			}
			if assignment.Branch == nil || (scope.BranchID != "" && assignment.Branch.ID != scope.BranchID) {
				continue
			}
			names = append(names, assignment.Role.Name)
		}
		return names, nil
	}
	bookings.BranchTimezone = func(ctx context.Context, branchID string) (string, error) {
		branch, err := tenants.GetBranchByID(ctx, branchID)
		if err != nil || branch == nil {
			return "", err
		}
		return branch.Timezone, nil
	}

	patients := patientservice.NewPatientService(repos.Patients, redisClient)
	templates.PatientContext = func(ctx context.Context, contextType, contextID string) (*templateservice.PatientContext, error) {
		scope := sharedCtx.FromContext(ctx)
		patientID := ""
		switch contextType {
		case "appointment":
			appointment, err := bookings.GetAppointmentByID(ctx, contextID)
			if err != nil || appointment == nil || appointment.PatientID == nil {
				return nil, err
			}
			if appointment.BranchID != scope.BranchID {
				return nil, nil
			}
			patientID = *appointment.PatientID
		case "patient":
			patientID = contextID
		default:
			return nil, nil
		}
		patient, err := patients.GetPatientByID(ctx, patientID)
		if err != nil || patient == nil {
			return nil, err
		}
		age := ageInYears(patient.DateOfBirth, time.Now())
		return &templateservice.PatientContext{Sex: patient.Gender, Age: &age}, nil
	}

	// Avatar storage: Google Cloud Storage. Required — the app refuses to
	// boot without a working client (photos have no inline fallback).
	client, err := gcs.New(cfg.GCSSAKeyFile, cfg.GCSAvatarBucket)
	if err != nil {
		logger.Error(context.Background(), "gcs avatar storage unavailable — refusing to start", "error", err.Error())
		os.Exit(1)
	}
	var avatarStore userservice.AvatarUploader = client

	return Services{
		Auth:          auth,
		Users:         userservice.NewUserService(repos.Users, sharedCtx.UserIDFromCtx, redisClient, avatarStore),
		Tenants:       tenants,
		Patients:      patients,
		Bookings:      bookings,
		Messaging:     messagingservice.NewMessagingService(repos.Messaging, redisClient),
		Payments:      payments,
		Templates:     templates,
		Notifications: notificationservice.NewNotificationService(repos.Notifications, redisClient),
		Hr:            hrservice.NewHRService(repos.HR, repos.HRAttendance, repos.HRPayroll),
	}
}

func ageInYears(birth, now time.Time) int {
	years := now.Year() - birth.Year()
	if now.Month() < birth.Month() || (now.Month() == birth.Month() && now.Day() < birth.Day()) {
		years--
	}
	if years < 0 {
		return 0
	}
	return years
}

// connectInviteFlow wires the two directions of the staff-invite handshake
// as plain function calls:
//
//	tenant --(who was invited?)--> auth : InviteEmailLookup
//	auth   --(create the account)--> tenant : UserAccounts.AcceptInvite
//
// The old microservices did both hops over HTTP between containers. Because
// everything now lives in one process, they call each other directly — no
// URLs, no network, nothing to misconfigure.
func connectInviteFlow(cfg Config, services Services) {
	services.Tenants.FrontendURL = cfg.FrontendURL
	services.Tenants.UserAccounts = &inProcessAccounts{auth: services.Auth}

	services.Auth.InviteEmailLookup = func(ctx context.Context, token string) (string, bool) {
		invite, err := services.Tenants.InviteByToken(ctx, token)
		if err != nil || invite == nil {
			return "", false
		}
		return invite.Email, true
	}
}
