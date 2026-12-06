package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/clinicmanager/services/booking/db"
	"github.com/clinicmanager/services/booking/graph/model"
	"github.com/clinicmanager/services/booking/repository"
	"github.com/clinicmanager/shared/cache"
	sharedCtx "github.com/clinicmanager/shared/context"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

var dayToRRULE = map[int]string{
	0: "MO", 1: "TU", 2: "WE", 3: "TH", 4: "FR", 5: "SA", 6: "SU",
}

var rruleToDay = map[string]int{
	"MO": 0, "TU": 1, "WE": 2, "TH": 3, "FR": 4, "SA": 5, "SU": 6,
}

type BookingService struct {
	BookingRepository *repository.BookingRepository
	Cache             *redis.Client
	// Payments is set in wiring (monolith) to enforce prepaid credits.
	// Nil disables money checks (e.g. in unit tests).
	Payments FundsLedger
	// BranchTimezone resolves a branch's IANA timezone so branch hours are
	// read as wall-clock times. Nil falls back to UTC.
	BranchTimezone func(ctx context.Context, branchID string) (string, error)
	// ServiceCatalogAuthorization is set in wiring to protect global catalog writes.
	ServiceCatalogAuthorization func(ctx context.Context, action string) error
	// ProviderRoleNames lists the role names the active branch can offer as
	// service providers (its tenant roles). Nil skips catalog validation.
	ProviderRoleNames func(ctx context.Context) ([]string, error)
	// PractitionerRoleNames returns the live role names of one staff member in
	// the active branch. Nil skips provider-role checks.
	PractitionerRoleNames func(ctx context.Context, practitionerID string) ([]string, error)
}

// FundsLedger is the subset of the payment service that scheduling needs.
// Declared here (like userservice.Mailer) so booking doesn't import payment.
type FundsLedger interface {
	GetBranchPrice(ctx context.Context, branchID, appointmentTypeID string, disciplineID *string) (int, bool, error)
	GetBranchPaymentMode(ctx context.Context, branchID string) (string, error)
	HoldFunds(ctx context.Context, tenantID, branchID, patientID, appointmentID string, amountCents int) error
	CaptureHold(ctx context.Context, tenantID, branchID, patientID, appointmentID string, amountCents int) error
	ConsumeForAppointment(ctx context.Context, tenantID, branchID, patientID, appointmentID string, amountCents int) error
	ReleaseHold(ctx context.Context, appointmentID string) error
	// RaiseBillForAppointment raises the bill for a completed session.
	RaiseBillForAppointment(ctx context.Context, tenantID, branchID, patientID, appointmentID, description string, amountCents int) error
	// MarkBillPaidByAppointment settles it when the money was taken another way.
	MarkBillPaidByAppointment(ctx context.Context, appointmentID string) error
}

func NewBookingService(bookingRepository *repository.BookingRepository, cacheClient *redis.Client) *BookingService {
	return &BookingService{
		BookingRepository: bookingRepository,
		Cache:             cacheClient,
	}
}

// Cache helpers

func (s *BookingService) cacheGet(ctx context.Context, key string, dest interface{}) (bool, error) {
	if s.Cache == nil {
		return false, nil
	}
	val, err := s.Cache.Get(ctx, key).Bytes()
	if err != nil {
		if err == redis.Nil {
			return false, nil
		}
		return false, err
	}
	if err := json.Unmarshal(val, dest); err != nil {
		return false, err
	}
	return true, nil
}

func (s *BookingService) cacheSet(ctx context.Context, key string, val interface{}) error {
	if s.Cache == nil {
		return nil
	}
	data, err := json.Marshal(val)
	if err != nil {
		return err
	}
	return s.Cache.Set(ctx, key, data, cache.DefaultTTL).Err()
}

func (s *BookingService) cacheDel(ctx context.Context, keys ...string) {
	if s.Cache == nil {
		return
	}
	s.Cache.Del(ctx, keys...)
}

// BranchHours

func (s *BookingService) GetBranchHoursByID(ctx context.Context, id string) (*db.BunBranchHours, error) {
	ck := cache.Key("booking", "branch_hours", id)
	var cached db.BunBranchHours
	if ok, _ := s.cacheGet(ctx, ck, &cached); ok {
		return &cached, nil
	}
	m, err := s.BookingRepository.FindBranchHoursByID(ctx, id)
	if err != nil || m == nil {
		return m, err
	}
	s.cacheSet(ctx, ck, m)
	return m, nil
}

func (s *BookingService) GetBranchHoursByBranch(ctx context.Context, branchID string) ([]*db.BunBranchHours, error) {
	return s.BookingRepository.FindBranchHoursByBranch(ctx, branchID)
}

func (s *BookingService) ListBranchHours(ctx context.Context) ([]*db.BunBranchHours, error) {
	return s.BookingRepository.ListBranchHours(ctx)
}

func (s *BookingService) ListAppointmentTypes(ctx context.Context) ([]*db.BunAppointmentType, error) {
	return s.BookingRepository.ListAppointmentTypes(ctx, sharedCtx.FromContext(ctx).TenantID)
}

func (s *BookingService) ListClinicServiceCatalog(ctx context.Context) ([]*db.BunAppointmentType, error) {
	return s.BookingRepository.ListClinicServiceCatalog(ctx, sharedCtx.FromContext(ctx).TenantID)
}

func (s *BookingService) CreateAppointmentType(ctx context.Context, code, name, disciplineMode string, disciplineIDs []string) (*db.BunAppointmentType, error) {
	if s.ServiceCatalogAuthorization == nil {
		return nil, fmt.Errorf("service catalog authorization is not configured")
	}
	if err := s.ServiceCatalogAuthorization(ctx, "write"); err != nil {
		return nil, err
	}

	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("service name is required")
	}
	if utf8.RuneCountInString(name) > 120 {
		return nil, fmt.Errorf("service name must be 120 characters or fewer")
	}
	// The code is normally generated from the name in the UI; deriving it here
	// as well keeps API callers and the UI producing identical codes.
	code = normalizeCatalogCode(code)
	if code == "" {
		code = normalizeCatalogCode(name)
	}
	if code == "" || !catalogCodePattern.MatchString(code) {
		return nil, fmt.Errorf("service code must use lowercase letters, numbers, and underscores")
	}
	disciplineMode = strings.ToLower(strings.TrimSpace(disciplineMode))
	if disciplineMode != "hidden" && disciplineMode != "required" {
		return nil, fmt.Errorf("discipline mode must be hidden or required")
	}
	if disciplineMode == "required" && len(disciplineIDs) == 0 {
		return nil, fmt.Errorf("select at least one discipline for this service")
	}
	if disciplineMode == "hidden" && len(disciplineIDs) > 0 {
		return nil, fmt.Errorf("disciplines can only be selected when discipline mode is required")
	}
	tctx := sharedCtx.FromContext(ctx)
	exists, err := s.BookingRepository.AppointmentTypeCodeExists(ctx, code, tctx.TenantID)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, fmt.Errorf("a service with code %q already exists", code)
	}

	for i, disciplineID := range disciplineIDs {
		if _, err := uuid.Parse(disciplineID); err != nil {
			return nil, fmt.Errorf("invalid discipline ID %q", disciplineID)
		}
		for j := 0; j < i; j++ {
			if disciplineIDs[j] == disciplineID {
				return nil, fmt.Errorf("discipline %q was selected more than once", disciplineID)
			}
		}
		discipline, err := s.BookingRepository.GetTherapyDisciplineByID(ctx, disciplineID)
		if err != nil {
			return nil, err
		}
		if discipline == nil || !discipline.IsActive {
			return nil, fmt.Errorf("active therapy discipline not found: %s", disciplineID)
		}
	}

	sortOrder, err := s.BookingRepository.NextAppointmentTypeSortOrder(ctx)
	if err != nil {
		return nil, err
	}
	appointmentType := &db.BunAppointmentType{
		ID:             uuid.NewString(),
		Code:           code,
		Name:           name,
		DisciplineMode: disciplineMode,
		OwnerTenantID:  &tctx.TenantID,
		SortOrder:      sortOrder,
		IsActive:       true,
		CreatedAt:      time.Now().UTC(),
	}
	if err := s.BookingRepository.CreateAppointmentType(ctx, appointmentType, disciplineIDs); err != nil {
		return nil, err
	}
	return appointmentType, nil
}

// UpdateAppointmentTypeRequest edits a clinic-owned catalog service. Nil
// fields leave stored values unchanged; DisciplineIDs replaces the linked list
// when present.
type UpdateAppointmentTypeRequest struct {
	Name           *string
	DisciplineMode *string
	IsActive       *bool
	// A nil slice leaves the stored links alone; an empty slice clears them.
	DisciplineIDs []string
}

// UpdateAppointmentType edits a catalog service's name, discipline setup, or
// active state. The code stays fixed because branch service rows and templates
// already reference it.
func (s *BookingService) UpdateAppointmentType(ctx context.Context, id string, input UpdateAppointmentTypeRequest) (*db.BunAppointmentType, error) {
	if s.ServiceCatalogAuthorization == nil {
		return nil, fmt.Errorf("service catalog authorization is not configured")
	}
	if err := s.ServiceCatalogAuthorization(ctx, "write"); err != nil {
		return nil, err
	}

	existing, err := s.BookingRepository.GetAppointmentTypeByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, fmt.Errorf("appointment type not found: %s", id)
	}

	name := existing.Name
	if input.Name != nil {
		name = strings.TrimSpace(*input.Name)
		if name == "" {
			return nil, fmt.Errorf("service name is required")
		}
		if utf8.RuneCountInString(name) > 120 {
			return nil, fmt.Errorf("service name must be 120 characters or fewer")
		}
	}
	disciplineMode := existing.DisciplineMode
	if input.DisciplineMode != nil {
		disciplineMode = strings.ToLower(strings.TrimSpace(*input.DisciplineMode))
		if disciplineMode != "hidden" && disciplineMode != "required" {
			return nil, fmt.Errorf("discipline mode must be hidden or required")
		}
	}

	replaceDisciplines := input.DisciplineIDs != nil
	disciplineIDs := []string(nil)
	if replaceDisciplines {
		disciplineIDs = input.DisciplineIDs
	} else {
		linked, err := s.BookingRepository.ListDisciplinesByType(ctx, id)
		if err != nil {
			return nil, err
		}
		for _, discipline := range linked {
			disciplineIDs = append(disciplineIDs, discipline.ID)
		}
	}
	if err := s.validateAppointmentTypeDisciplines(ctx, disciplineMode, disciplineIDs); err != nil {
		return nil, err
	}

	existing.Name = name
	existing.DisciplineMode = disciplineMode
	if input.IsActive != nil {
		existing.IsActive = *input.IsActive
	}
	if existing.OwnerTenantID == nil || *existing.OwnerTenantID != sharedCtx.FromContext(ctx).TenantID {
		return nil, fmt.Errorf("only clinic-local services can be edited here")
	}
	if err := s.BookingRepository.UpdateAppointmentType(ctx, existing, disciplineIDs, replaceDisciplines); err != nil {
		return nil, err
	}
	return existing, nil
}

// validateAppointmentTypeDisciplines re-checks the discipline link rules that
// CreateAppointmentType enforces.
func (s *BookingService) validateAppointmentTypeDisciplines(ctx context.Context, disciplineMode string, disciplineIDs []string) error {
	if disciplineMode == "required" && len(disciplineIDs) == 0 {
		return fmt.Errorf("select at least one discipline for this service")
	}
	if disciplineMode == "hidden" && len(disciplineIDs) > 0 {
		return fmt.Errorf("disciplines can only be selected when discipline mode is required")
	}
	for i, disciplineID := range disciplineIDs {
		if _, err := uuid.Parse(disciplineID); err != nil {
			return fmt.Errorf("invalid discipline ID %q", disciplineID)
		}
		for j := 0; j < i; j++ {
			if disciplineIDs[j] == disciplineID {
				return fmt.Errorf("discipline %q was selected more than once", disciplineID)
			}
		}
		discipline, err := s.BookingRepository.GetTherapyDisciplineByID(ctx, disciplineID)
		if err != nil {
			return err
		}
		if discipline == nil || !discipline.IsActive {
			return fmt.Errorf("active therapy discipline not found: %s", disciplineID)
		}
	}
	return nil
}

// GetBranchProviderRule returns the branch's provider settings for one
// catalog service. Missing settings fail closed: a required service with no
// configured roles is not assignable until an admin configures it.
func (s *BookingService) GetBranchProviderRule(ctx context.Context, appointmentTypeID string) (*repository.BranchProviderRule, error) {
	branchID := sharedCtx.FromContext(ctx).BranchID
	if branchID == "" {
		return nil, fmt.Errorf("active branch is required to read service provider settings")
	}
	rule, err := s.BookingRepository.GetBranchProviderRule(ctx, branchID, appointmentTypeID)
	if err != nil {
		return nil, err
	}
	if rule == nil {
		return &repository.BranchProviderRule{RequiresProvider: true}, nil
	}
	return rule, nil
}

// SetBranchProviderRule updates the provider requirement for a branch's
// offering. Tenant role names are validated against the active branch so
// catalog entries never carry branch-specific role references.
func (s *BookingService) SetBranchProviderRule(ctx context.Context, appointmentTypeID string, requiresProvider bool, roleNames []string) (*repository.BranchProviderRule, error) {
	if s.ServiceCatalogAuthorization == nil {
		return nil, fmt.Errorf("service catalog authorization is not configured")
	}
	if err := s.ServiceCatalogAuthorization(ctx, "write"); err != nil {
		return nil, err
	}
	typeRow, err := s.BookingRepository.GetAppointmentTypeByID(ctx, appointmentTypeID)
	if err != nil {
		return nil, err
	}
	if typeRow == nil {
		return nil, fmt.Errorf("service not found")
	}
	roleNames, err = s.normalizeBranchProviderRoleNames(ctx, roleNames)
	if err != nil {
		return nil, err
	}
	if requiresProvider && len(roleNames) == 0 {
		return nil, fmt.Errorf("select at least one provider role for this service")
	}
	if !requiresProvider {
		roleNames = nil
	}
	branchID := sharedCtx.FromContext(ctx).BranchID
	if branchID == "" {
		return nil, fmt.Errorf("active branch is required to update service provider settings")
	}
	if err := s.BookingRepository.SetBranchProviderRule(ctx, branchID, appointmentTypeID, requiresProvider, roleNames); err != nil {
		return nil, err
	}
	return &repository.BranchProviderRule{RequiresProvider: requiresProvider, RoleNames: roleNames}, nil
}

func (s *BookingService) normalizeBranchProviderRoleNames(ctx context.Context, names []string) ([]string, error) {
	seen := make(map[string]bool, len(names))
	out := make([]string, 0, len(names))
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	if len(out) > 12 {
		return nil, fmt.Errorf("a service can list at most 12 provider roles")
	}
	if len(out) == 0 || s.ProviderRoleNames == nil {
		return out, nil
	}
	available, err := s.ProviderRoleNames(ctx)
	if err != nil {
		return nil, err
	}
	known := make(map[string]bool, len(available))
	for _, name := range available {
		known[name] = true
	}
	for _, name := range out {
		if !known[name] {
			return nil, fmt.Errorf("unknown role for this branch: %s", name)
		}
	}
	return out, nil
}

// PractitionerMayProvide reads the branch-specific rule, then checks the
// staff member's live assignment roles. Empty role rules fail closed.
func (s *BookingService) PractitionerMayProvide(ctx context.Context, appointmentTypeID, practitionerID string) (bool, error) {
	if appointmentTypeID == "" {
		return true, nil
	}
	rule, err := s.GetBranchProviderRule(ctx, appointmentTypeID)
	if err != nil {
		return false, err
	}
	if !rule.RequiresProvider {
		return true, nil
	}
	if len(rule.RoleNames) == 0 || practitionerID == "" {
		return false, nil
	}
	if s.PractitionerRoleNames == nil {
		// No live role source wired (unit tests): trust the caller.
		return true, nil
	}
	held, err := s.PractitionerRoleNames(ctx, practitionerID)
	if err != nil {
		return false, err
	}
	return roleNameMatches(rule.RoleNames, held), nil
}

func roleNameMatches(allowed, held []string) bool {
	if len(allowed) == 0 || len(held) == 0 {
		return false
	}
	heldSet := make(map[string]struct{}, len(held))
	for _, name := range held {
		heldSet[name] = struct{}{}
	}
	for _, name := range allowed {
		if _, ok := heldSet[name]; ok {
			return true
		}
	}
	return false
}

// validatePractitionerRole rejects a provider the service does not allow. An
// empty practitionerID is allowed: bookings may stay unassigned and be given a
// therapist later.
func (s *BookingService) validatePractitionerRole(ctx context.Context, appointmentTypeID, practitionerID string) error {
	if practitionerID == "" {
		return nil
	}
	allowed, err := s.PractitionerMayProvide(ctx, appointmentTypeID, practitionerID)
	if err != nil {
		return err
	}
	if !allowed {
		return fmt.Errorf("the selected practitioner does not have a role that provides this service")
	}
	return nil
}

// validateProviderAssignment is stricter than validatePractitionerRole:
// requiresProvider=false means the appointment must not be assigned to any
// practitioner. Use it when a client is changing/creating an assignment.
func (s *BookingService) validateProviderAssignment(ctx context.Context, appointmentTypeID, practitionerID string) error {
	if practitionerID == "" || appointmentTypeID == "" {
		return nil
	}
	rule, err := s.GetBranchProviderRule(ctx, appointmentTypeID)
	if err != nil {
		return err
	}
	if !rule.RequiresProvider {
		return fmt.Errorf("this service does not require a practitioner")
	}
	return s.validatePractitionerRole(ctx, appointmentTypeID, practitionerID)
}

// validatePractitionerForAppointment is the variant used when only the
// appointment ID is known (update / reschedule paths).
func (s *BookingService) validatePractitionerForAppointmentType(ctx context.Context, appointmentTypeID *string, practitionerID string) error {
	if appointmentTypeID == nil {
		return nil
	}
	return s.validateProviderAssignment(ctx, *appointmentTypeID, practitionerID)
}

func (s *BookingService) ListTherapyDisciplines(ctx context.Context) ([]*db.BunTherapyDiscipline, error) {
	return s.BookingRepository.ListTherapyDisciplines(ctx)
}

// CreateTherapyDiscipline adds a shared discipline to the global catalog. The
// code is derived from the name so callers only ever type the display name.
func (s *BookingService) CreateTherapyDiscipline(ctx context.Context, name string) (*db.BunTherapyDiscipline, error) {
	if s.ServiceCatalogAuthorization == nil {
		return nil, fmt.Errorf("service catalog authorization is not configured")
	}
	if err := s.ServiceCatalogAuthorization(ctx, "write"); err != nil {
		return nil, err
	}

	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("discipline name is required")
	}
	if utf8.RuneCountInString(name) > 120 {
		return nil, fmt.Errorf("discipline name must be 120 characters or fewer")
	}
	code := normalizeCatalogCode(name)
	if code == "" || !catalogCodePattern.MatchString(code) {
		return nil, fmt.Errorf("discipline name must contain letters or numbers")
	}

	exists, err := s.BookingRepository.TherapyDisciplineCodeExists(ctx, code)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, fmt.Errorf("a discipline with code %q already exists", code)
	}

	sortOrder, err := s.BookingRepository.NextTherapyDisciplineSortOrder(ctx)
	if err != nil {
		return nil, err
	}
	discipline := &db.BunTherapyDiscipline{
		ID:        uuid.NewString(),
		Code:      code,
		Name:      name,
		SortOrder: sortOrder,
		IsActive:  true,
		CreatedAt: time.Now().UTC(),
	}
	if err := s.BookingRepository.CreateTherapyDiscipline(ctx, discipline); err != nil {
		return nil, err
	}
	return discipline, nil
}

func (s *BookingService) ListDisciplinesByType(ctx context.Context, appointmentTypeID string) ([]*db.BunTherapyDiscipline, error) {
	return s.BookingRepository.ListDisciplinesByType(ctx, appointmentTypeID)
}

func (s *BookingService) CreateBranchHours(ctx context.Context, input model.BranchHoursInput) (*db.BunBranchHours, error) {
	tctx := sharedCtx.FromContext(ctx)
	now := time.Now()

	m := &db.BunBranchHours{
		ID:             uuid.NewString(),
		TenantID:       tctx.TenantID,
		BranchID:       tctx.BranchID,
		RecurrenceRule: rruleFromDay(input.DayOfWeek),
		OpenTime:       parseTimeVal(ptrStr(input.OpenTime)),
		CloseTime:      parseTimeVal(ptrStr(input.CloseTime)),
		SlotCapacity:   positiveIntPtr(input.SlotCapacity),
		EffectiveFrom:  time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC),
		IsActive:       true,
		CreatedAt:      now,
		UpdatedAt:      now,
		CreatedAction:  "CREATE",
		UpdatedAction:  "CREATE",
	}
	if err := s.BookingRepository.CreateBranchHours(ctx, m); err != nil {
		return nil, err
	}
	s.cacheDel(ctx, cache.Key("booking", "branch_hours", m.ID))
	return m, nil
}

func (s *BookingService) UpdateBranchHours(ctx context.Context, id string, input model.BranchHoursUpdateInput) (*db.BunBranchHours, error) {
	existing, err := s.BookingRepository.FindBranchHoursByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, nil
	}
	if input.DayOfWeek != nil {
		existing.RecurrenceRule = rruleFromDay(*input.DayOfWeek)
	}
	if input.OpenTime != nil {
		existing.OpenTime = parseTimeVal(*input.OpenTime)
	}
	if input.CloseTime != nil {
		existing.CloseTime = parseTimeVal(*input.CloseTime)
	}
	if input.SlotCapacity != nil {
		existing.SlotCapacity = positiveIntPtr(input.SlotCapacity)
	}
	if input.IsActive != nil {
		existing.IsActive = *input.IsActive
	}
	existing.UpdatedAt = time.Now()
	existing.UpdatedAction = "UPDATE"
	if err := s.BookingRepository.UpdateBranchHours(ctx, existing); err != nil {
		return nil, err
	}
	s.cacheDel(ctx, cache.Key("booking", "branch_hours", id))
	return existing, nil
}

func (s *BookingService) DeleteBranchHours(ctx context.Context, id string) (bool, error) {
	existing, err := s.BookingRepository.FindBranchHoursByID(ctx, id)
	if err != nil {
		return false, err
	}
	if existing == nil {
		return false, nil
	}
	existing.IsActive = false
	existing.UpdatedAt = time.Now()
	existing.UpdatedAction = "DELETE"
	if err := s.BookingRepository.UpdateBranchHours(ctx, existing); err != nil {
		return false, err
	}
	s.cacheDel(ctx, cache.Key("booking", "branch_hours", id))
	return true, nil
}

// Branch special hours (date overrides for holidays / special openings)

func (s *BookingService) GetSpecialHoursByBranch(ctx context.Context, branchID string) ([]*db.BunBranchSpecialHours, error) {
	return s.BookingRepository.FindSpecialHoursByBranch(ctx, branchID)
}

func (s *BookingService) CreateSpecialHours(ctx context.Context, input model.BranchSpecialHoursInput) (*db.BunBranchSpecialHours, error) {
	tctx := sharedCtx.FromContext(ctx)
	if tctx.TenantID == "" {
		return nil, fmt.Errorf("missing tenant context")
	}
	date, err := resolveSpecialDate(input)
	if err != nil {
		return nil, err
	}
	if !input.IsClosed {
		if input.OpenTime == nil || input.CloseTime == nil {
			return nil, fmt.Errorf("set both an open and a close time, or mark the day as closed")
		}
		if !parseTimeVal(*input.OpenTime).Before(parseTimeVal(*input.CloseTime)) {
			return nil, fmt.Errorf("closing time must be after opening time")
		}
	}

	now := time.Now()
	m := &db.BunBranchSpecialHours{
		ID:            uuid.NewString(),
		TenantID:      tctx.TenantID,
		BranchID:      tctx.BranchID,
		Name:          strings.TrimSpace(input.Name),
		IsYearly:      input.IsYearly,
		SpecialDate:   date,
		IsClosed:      input.IsClosed,
		IsActive:      true,
		CreatedAt:     now,
		UpdatedAt:     now,
		CreatedAction: "CREATE",
		UpdatedAction: "CREATE",
	}
	if !input.IsClosed {
		open := parseTimeVal(*input.OpenTime)
		close := parseTimeVal(*input.CloseTime)
		m.OpenTime = &open
		m.CloseTime = &close
	}
	if err := s.BookingRepository.CreateSpecialHours(ctx, m); err != nil {
		return nil, err
	}
	return m, nil
}

func (s *BookingService) UpdateSpecialHours(ctx context.Context, id string, input model.BranchSpecialHoursInput) (*db.BunBranchSpecialHours, error) {
	existing, err := s.BookingRepository.FindSpecialHoursByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, fmt.Errorf("special schedule not found")
	}
	date, err := resolveSpecialDate(input)
	if err != nil {
		return nil, err
	}
	if !input.IsClosed {
		if input.OpenTime == nil || input.CloseTime == nil {
			return nil, fmt.Errorf("set both an open and a close time, or mark the day as closed")
		}
		if !parseTimeVal(*input.OpenTime).Before(parseTimeVal(*input.CloseTime)) {
			return nil, fmt.Errorf("closing time must be after opening time")
		}
	}

	existing.Name = strings.TrimSpace(input.Name)
	existing.IsYearly = input.IsYearly
	existing.SpecialDate = date
	existing.IsClosed = input.IsClosed
	if input.IsClosed {
		existing.OpenTime = nil
		existing.CloseTime = nil
	} else {
		open := parseTimeVal(*input.OpenTime)
		close := parseTimeVal(*input.CloseTime)
		existing.OpenTime = &open
		existing.CloseTime = &close
	}
	existing.UpdatedAt = time.Now()
	existing.UpdatedAction = "UPDATE"
	if err := s.BookingRepository.UpdateSpecialHours(ctx, existing); err != nil {
		return nil, err
	}
	return existing, nil
}

func (s *BookingService) DeleteSpecialHours(ctx context.Context, id string) (bool, error) {
	existing, err := s.BookingRepository.FindSpecialHoursByID(ctx, id)
	if err != nil {
		return false, err
	}
	if existing == nil {
		return false, nil
	}
	existing.IsActive = false
	existing.UpdatedAt = time.Now()
	existing.UpdatedAction = "DELETE"
	if err := s.BookingRepository.UpdateSpecialHours(ctx, existing); err != nil {
		return false, err
	}
	return true, nil
}

// Practitioner special hours (per-staff date overrides: leave / special cover)

func (s *BookingService) GetPractitionerSpecialHours(ctx context.Context, practitionerID string) ([]*db.BunPractitionerSpecialHours, error) {
	return s.BookingRepository.FindPractitionerSpecialHoursByPractitioner(ctx, practitionerID)
}

func (s *BookingService) GetPractitionerSpecialHoursByBranch(ctx context.Context, branchID string) ([]*db.BunPractitionerSpecialHours, error) {
	return s.BookingRepository.FindPractitionerSpecialHoursByBranch(ctx, branchID)
}

func (s *BookingService) CreatePractitionerSpecialHours(ctx context.Context, practitionerID string, input model.PractitionerSpecialHoursInput) (*db.BunPractitionerSpecialHours, error) {
	tctx := sharedCtx.FromContext(ctx)
	if tctx.TenantID == "" {
		return nil, fmt.Errorf("missing tenant context")
	}
	if practitionerID == "" {
		return nil, fmt.Errorf("practitioner is required")
	}
	date, err := resolveSpecialDate(model.BranchSpecialHoursInput{
		Name:      input.Name,
		Month:     input.Month,
		Day:       input.Day,
		IsYearly:  input.IsYearly,
		Year:      input.Year,
		IsClosed:  input.IsClosed,
		OpenTime:  input.OpenTime,
		CloseTime: input.CloseTime,
	})
	if err != nil {
		return nil, err
	}
	if !input.IsClosed {
		if input.OpenTime == nil || input.CloseTime == nil {
			return nil, fmt.Errorf("set both an open and a close time, or mark the day as closed")
		}
		if !parseTimeVal(*input.OpenTime).Before(parseTimeVal(*input.CloseTime)) {
			return nil, fmt.Errorf("closing time must be after opening time")
		}
	}

	now := time.Now()
	m := &db.BunPractitionerSpecialHours{
		ID:             uuid.NewString(),
		TenantID:       tctx.TenantID,
		PractitionerID: practitionerID,
		Name:           strings.TrimSpace(input.Name),
		IsYearly:       input.IsYearly,
		SpecialDate:    date,
		IsClosed:       input.IsClosed,
		IsActive:       true,
		CreatedAt:      now,
		UpdatedAt:      now,
		CreatedAction:  "CREATE",
		UpdatedAction:  "CREATE",
	}
	if !input.IsClosed {
		open := parseTimeVal(*input.OpenTime)
		close := parseTimeVal(*input.CloseTime)
		m.OpenTime = &open
		m.CloseTime = &close
	}
	if err := s.BookingRepository.CreatePractitionerSpecialHours(ctx, m); err != nil {
		return nil, err
	}
	return m, nil
}

func (s *BookingService) UpdatePractitionerSpecialHours(ctx context.Context, id string, input model.PractitionerSpecialHoursInput) (*db.BunPractitionerSpecialHours, error) {
	existing, err := s.BookingRepository.FindPractitionerSpecialHoursByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, fmt.Errorf("special schedule not found")
	}
	date, err := resolveSpecialDate(model.BranchSpecialHoursInput{
		Name:      input.Name,
		Month:     input.Month,
		Day:       input.Day,
		IsYearly:  input.IsYearly,
		Year:      input.Year,
		IsClosed:  input.IsClosed,
		OpenTime:  input.OpenTime,
		CloseTime: input.CloseTime,
	})
	if err != nil {
		return nil, err
	}
	if !input.IsClosed {
		if input.OpenTime == nil || input.CloseTime == nil {
			return nil, fmt.Errorf("set both an open and a close time, or mark the day as closed")
		}
		if !parseTimeVal(*input.OpenTime).Before(parseTimeVal(*input.CloseTime)) {
			return nil, fmt.Errorf("closing time must be after opening time")
		}
	}

	existing.Name = strings.TrimSpace(input.Name)
	existing.IsYearly = input.IsYearly
	existing.SpecialDate = date
	existing.IsClosed = input.IsClosed
	if input.IsClosed {
		existing.OpenTime = nil
		existing.CloseTime = nil
	} else {
		open := parseTimeVal(*input.OpenTime)
		close := parseTimeVal(*input.CloseTime)
		existing.OpenTime = &open
		existing.CloseTime = &close
	}
	existing.UpdatedAt = time.Now()
	existing.UpdatedAction = "UPDATE"
	if err := s.BookingRepository.UpdatePractitionerSpecialHours(ctx, existing); err != nil {
		return nil, err
	}
	return existing, nil
}

func (s *BookingService) DeletePractitionerSpecialHours(ctx context.Context, id string) (bool, error) {
	existing, err := s.BookingRepository.FindPractitionerSpecialHoursByID(ctx, id)
	if err != nil {
		return false, err
	}
	if existing == nil {
		return false, nil
	}
	existing.IsActive = false
	existing.UpdatedAt = time.Now()
	existing.UpdatedAction = "DELETE"
	if err := s.BookingRepository.UpdatePractitionerSpecialHours(ctx, existing); err != nil {
		return false, err
	}
	return true, nil
}

// resolveSpecialDate turns a month/day pair into a stored date. Yearly
// entries use a leap year (2000) as a stable placeholder so Feb 29 is valid;
// one-off entries use the given year (defaulting to the upcoming occurrence).
func resolveSpecialDate(input model.BranchSpecialHoursInput) (time.Time, error) {
	if input.Month < 1 || input.Month > 12 {
		return time.Time{}, fmt.Errorf("month must be between 1 and 12")
	}
	if input.Day < 1 || input.Day > 31 {
		return time.Time{}, fmt.Errorf("day must be between 1 and 31")
	}
	year := time.Now().UTC().Year()
	if input.IsYearly {
		year = 2000
	} else if input.Year != nil && *input.Year >= 1900 && *input.Year <= 2100 {
		year = *input.Year
	}
	date := time.Date(year, time.Month(input.Month), input.Day, 0, 0, 0, 0, time.UTC)
	if date.Month() != time.Month(input.Month) || date.Day() != input.Day {
		return time.Time{}, fmt.Errorf("that day does not exist in the selected month")
	}
	if !input.IsYearly && input.Year == nil {
		today := time.Now().UTC().Truncate(24 * time.Hour)
		if date.Before(today) {
			date = date.AddDate(1, 0, 0)
		}
	}
	return date, nil
}

// specialHoursMatchDay reports whether a stored special schedule applies to
// the given date: yearly rows match month/day, one-off rows match the date.
func specialHoursMatchDay(row *db.BunBranchSpecialHours, date time.Time) bool {
	return specialDateMatchesDay(row.IsYearly, row.SpecialDate, date)
}

// specialDateMatchesDay is the shared matcher behind branch and practitioner
// specials: yearly entries repeat on month/day, one-offs match the full date.
func specialDateMatchesDay(isYearly bool, specialDate, date time.Time) bool {
	if isYearly {
		return specialDate.Month() == date.Month() && specialDate.Day() == date.Day()
	}
	return specialDate.Format("2006-01-02") == date.Format("2006-01-02")
}

// Branch hours enforcement
//
// booking_branch_hours stores operating windows as wall-clock times (the date
// part is a placeholder). Appointments must fit entirely inside one of the
// branch's active windows for the local weekday. A date-specific override
// (booking_branch_special_hours) replaces the weekly window for that date.

var dayNames = []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"}

// branchLocation resolves the branch's timezone, falling back to UTC.
func (s *BookingService) branchLocation(ctx context.Context, branchID string) *time.Location {
	if s.BranchTimezone == nil {
		return time.UTC
	}
	name, err := s.BranchTimezone(ctx, branchID)
	if err != nil || name == "" {
		return time.UTC
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}

// wallClockMinutes reads the hour/minute stored for a branch-hours row. Rows
// are normalised to UTC wall-clock on write, so UTC is the reference here.
func wallClockMinutes(t time.Time) int {
	u := t.UTC()
	return u.Hour()*60 + u.Minute()
}

func formatMinutes(m int) string {
	return fmt.Sprintf("%02d:%02d", m/60, m%60)
}

// validateWithinBranchHours rejects appointments outside the branch's
// configured operating hours. Branches without active hours stay
// unrestricted, so existing data keeps working.
func (s *BookingService) validateWithinBranchHours(ctx context.Context, branchID string, startAt, endAt time.Time) error {
	if branchID == "" {
		return nil
	}

	loc := s.branchLocation(ctx, branchID)
	localStart := startAt.In(loc)
	localEnd := endAt.In(loc)
	if localStart.Year() != localEnd.Year() || localStart.YearDay() != localEnd.YearDay() {
		return fmt.Errorf("appointments must start and end on the same day within branch hours")
	}
	startMin := localStart.Hour()*60 + localStart.Minute()
	endMin := localEnd.Hour()*60 + localEnd.Minute()

	// A date-specific override (holiday / special opening) wins over the
	// weekly schedule for that day.
	specials, err := s.BookingRepository.FindSpecialHoursByBranch(ctx, branchID)
	if err != nil {
		return err
	}
	dateKey := localStart.Format("2006-01-02")
	for _, sp := range specials {
		if !specialHoursMatchDay(sp, localStart) {
			continue
		}
		if sp.IsClosed {
			return fmt.Errorf("branch is closed on %s (%s)", dateKey, sp.Name)
		}
		if sp.OpenTime == nil || sp.CloseTime == nil {
			return nil // special opening with no time limit
		}
		openMin := wallClockMinutes(*sp.OpenTime)
		closeMin := wallClockMinutes(*sp.CloseTime)
		if closeMin > openMin && startMin >= openMin && endMin <= closeMin {
			return nil
		}
		return fmt.Errorf("appointment %s-%s is outside special hours on %s (%s-%s)",
			formatMinutes(startMin), formatMinutes(endMin), dateKey,
			formatMinutes(openMin), formatMinutes(closeMin))
	}

	hours, err := s.BookingRepository.FindBranchHoursByBranch(ctx, branchID)
	if err != nil {
		return err
	}

	active := make([]*db.BunBranchHours, 0, len(hours))
	for _, h := range hours {
		if h.IsActive && !h.OpenTime.IsZero() && !h.CloseTime.IsZero() && h.RecurrenceRule != "" {
			active = append(active, h)
		}
	}
	if len(active) == 0 {
		return nil
	}

	day := (int(localStart.Weekday()) + 6) % 7 // Monday=0 … Sunday=6

	var windows []string
	for _, h := range active {
		if !ruleCoversDay(h.RecurrenceRule, day) {
			continue
		}
		openMin := wallClockMinutes(h.OpenTime)
		closeMin := wallClockMinutes(h.CloseTime)
		if closeMin <= openMin {
			continue
		}
		if startMin >= openMin && endMin <= closeMin {
			return nil
		}
		windows = append(windows, formatMinutes(openMin)+"-"+formatMinutes(closeMin))
	}

	if len(windows) == 0 {
		return fmt.Errorf("branch is closed on %s", dayNames[day])
	}
	return fmt.Errorf("appointment %s-%s is outside branch hours on %s (%s)",
		formatMinutes(startMin), formatMinutes(endMin), dayNames[day], strings.Join(windows, ", "))
}

// PractitionerBranch

func (s *BookingService) GetPractitionerBranchByID(ctx context.Context, id string) (*db.BunPractitionerBranch, error) {
	ck := cache.Key("booking", "practitioner_branch", id)
	var cached db.BunPractitionerBranch
	if ok, _ := s.cacheGet(ctx, ck, &cached); ok {
		return &cached, nil
	}
	m, err := s.BookingRepository.FindPractitionerBranchByID(ctx, id)
	if err != nil || m == nil {
		return m, err
	}
	s.cacheSet(ctx, ck, m)
	return m, nil
}

func (s *BookingService) GetPractitionerBranchesByBranch(ctx context.Context, branchID, role string) ([]*db.BunPractitionerBranch, error) {
	if role != "" {
		return s.BookingRepository.FindPractitionerBranchesByBranchAndRole(ctx, branchID, role)
	}
	return s.BookingRepository.FindPractitionerBranchesByBranch(ctx, branchID)
}

func (s *BookingService) ListPractitionerBranches(ctx context.Context) ([]*db.BunPractitionerBranch, error) {
	return s.BookingRepository.ListPractitionerBranches(ctx)
}

func (s *BookingService) CreatePractitionerBranch(ctx context.Context, input model.PractitionerBranchInput) (*db.BunPractitionerBranch, error) {
	tctx := sharedCtx.FromContext(ctx)
	now := time.Now()

	m := &db.BunPractitionerBranch{
		ID:             uuid.NewString(),
		TenantID:       tctx.TenantID,
		PractitionerID: input.PractitionerID,
		BranchID:       tctx.BranchID,
		Role:           input.Role,
		IsActive:       true,
		JoinedAt:       now,
		CreatedAt:      now,
		UpdatedAt:      now,
		CreatedAction:  "CREATE",
		UpdatedAction:  "CREATE",
	}
	if err := s.BookingRepository.CreatePractitionerBranch(ctx, m); err != nil {
		return nil, err
	}
	s.cacheDel(ctx, cache.Key("booking", "practitioner_branch", m.ID))
	return m, nil
}

func (s *BookingService) DeletePractitionerBranch(ctx context.Context, id string) (bool, error) {
	existing, err := s.BookingRepository.FindPractitionerBranchByID(ctx, id)
	if err != nil {
		return false, err
	}
	if existing == nil {
		return false, nil
	}
	existing.IsActive = false
	existing.UpdatedAt = time.Now()
	existing.UpdatedAction = "DELETE"
	if err := s.BookingRepository.UpdatePractitionerBranch(ctx, existing); err != nil {
		return false, err
	}
	s.cacheDel(ctx, cache.Key("booking", "practitioner_branch", id))
	return true, nil
}

// PractitionerAvailability

func (s *BookingService) GetPractitionerAvailabilityByID(ctx context.Context, id string) (*db.BunPractitionerAvailability, error) {
	ck := cache.Key("booking", "practitioner_availability", id)
	var cached db.BunPractitionerAvailability
	if ok, _ := s.cacheGet(ctx, ck, &cached); ok {
		return &cached, nil
	}
	m, err := s.BookingRepository.FindPractitionerAvailabilityByID(ctx, id)
	if err != nil || m == nil {
		return m, err
	}
	s.cacheSet(ctx, ck, m)
	return m, nil
}

func (s *BookingService) GetPractitionerAvailabilities(ctx context.Context, branchID, practitionerID *string) ([]*db.BunPractitionerAvailability, error) {
	if branchID != nil && *branchID != "" {
		return s.BookingRepository.FindPractitionerAvailabilitiesByBranch(ctx, *branchID)
	}
	if practitionerID != nil && *practitionerID != "" {
		return s.BookingRepository.FindPractitionerAvailabilitiesByPractitioner(ctx, *practitionerID)
	}
	return s.BookingRepository.ListPractitionerAvailabilities(ctx)
}

func (s *BookingService) CreatePractitionerAvailability(ctx context.Context, input model.PractitionerAvailabilityInput) (*db.BunPractitionerAvailability, error) {
	tctx := sharedCtx.FromContext(ctx)
	if input.DayOfWeek < 0 || input.DayOfWeek > 6 {
		return nil, fmt.Errorf("day_of_week must be between 0 (Monday) and 6 (Sunday)")
	}
	now := time.Now()
	from := parseTimeVal(input.OpenTime)
	to := parseTimeVal(input.CloseTime)
	if !from.Before(to) {
		return nil, fmt.Errorf("closing time must be after opening time")
	}

	m := &db.BunPractitionerAvailability{
		ID:             uuid.NewString(),
		TenantID:       tctx.TenantID,
		PractitionerID: input.PractitionerID,
		RecurrenceRule: rruleFromDay(input.DayOfWeek),
		AvailableFrom:  from,
		AvailableTo:    to,
		EffectiveFrom:  time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC),
		Status:         "ACTIVE",
		IsActive:       true,
		CreatedAt:      now,
		UpdatedAt:      now,
		CreatedAction:  "CREATE",
		UpdatedAction:  "CREATE",
	}
	if err := s.BookingRepository.CreatePractitionerAvailability(ctx, m); err != nil {
		return nil, err
	}
	s.cacheDel(ctx, cache.Key("booking", "practitioner_availability", m.ID))
	return m, nil
}

func (s *BookingService) UpdatePractitionerAvailability(ctx context.Context, id string, input model.PractitionerAvailabilityUpdateInput) (*db.BunPractitionerAvailability, error) {
	existing, err := s.BookingRepository.FindPractitionerAvailabilityByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, fmt.Errorf("practitioner availability not found")
	}
	if input.DayOfWeek != nil {
		if *input.DayOfWeek < 0 || *input.DayOfWeek > 6 {
			return nil, fmt.Errorf("day_of_week must be between 0 (Monday) and 6 (Sunday)")
		}
		existing.RecurrenceRule = rruleFromDay(*input.DayOfWeek)
	}
	if input.OpenTime != nil {
		existing.AvailableFrom = parseTimeVal(*input.OpenTime)
	}
	if input.CloseTime != nil {
		existing.AvailableTo = parseTimeVal(*input.CloseTime)
	}
	if !existing.AvailableFrom.Before(existing.AvailableTo) {
		return nil, fmt.Errorf("closing time must be after opening time")
	}
	if input.IsActive != nil {
		existing.IsActive = *input.IsActive
		if *input.IsActive {
			existing.Status = "ACTIVE"
		} else {
			existing.Status = "INACTIVE"
		}
	}
	existing.UpdatedAt = time.Now()
	existing.UpdatedAction = "UPDATE"
	if err := s.BookingRepository.UpdatePractitionerAvailability(ctx, existing); err != nil {
		return nil, err
	}
	s.cacheDel(ctx, cache.Key("booking", "practitioner_availability", id))
	return existing, nil
}

func (s *BookingService) DeletePractitionerAvailability(ctx context.Context, id string) (bool, error) {
	existing, err := s.BookingRepository.FindPractitionerAvailabilityByID(ctx, id)
	if err != nil {
		return false, err
	}
	if existing == nil {
		return false, nil
	}
	existing.IsActive = false
	existing.Status = "INACTIVE"
	existing.UpdatedAt = time.Now()
	existing.UpdatedAction = "DELETE"
	if err := s.BookingRepository.UpdatePractitionerAvailability(ctx, existing); err != nil {
		return false, err
	}
	s.cacheDel(ctx, cache.Key("booking", "practitioner_availability", id))
	return true, nil
}

// PractitionerHours

// GetPractitionerHours returns the active weekly working rows for one
// practitioner. Rows may cover several weekdays (BYDAY=MO,TU,…).
func (s *BookingService) GetPractitionerHours(ctx context.Context, practitionerID string) ([]*db.BunPractitionerAvailability, error) {
	return s.BookingRepository.FindPractitionerAvailabilitiesByPractitioner(ctx, practitionerID)
}

// SetPractitionerHours replaces a practitioner's weekly schedule with one
// row per given weekday. Passing no days clears the schedule, which means
// "no working days" — the practitioner cannot be booked at all.
func (s *BookingService) SetPractitionerHours(ctx context.Context, practitionerID string, days []model.PractitionerDayInput) ([]*db.BunPractitionerAvailability, error) {
	tctx := sharedCtx.FromContext(ctx)

	existing, err := s.BookingRepository.FindPractitionerAvailabilitiesByPractitioner(ctx, practitionerID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	for _, row := range existing {
		if !row.IsActive {
			continue
		}
		row.IsActive = false
		row.Status = "INACTIVE"
		row.UpdatedAt = now
		row.UpdatedAction = "DELETE"
		if err := s.BookingRepository.UpdatePractitionerAvailability(ctx, row); err != nil {
			return nil, err
		}
		s.cacheDel(ctx, cache.Key("booking", "practitioner_availability", row.ID))
	}

	seen := map[int]bool{}
	out := make([]*db.BunPractitionerAvailability, 0, len(days))
	for _, day := range days {
		if day.DayOfWeek < 0 || day.DayOfWeek > 6 || seen[day.DayOfWeek] {
			continue
		}
		open := parseTimeVal(day.OpenTime)
		close := parseTimeVal(day.CloseTime)
		if !open.Before(close) {
			return nil, fmt.Errorf("%s: closing time must be after opening time", dayNames[day.DayOfWeek])
		}
		seen[day.DayOfWeek] = true
		row := &db.BunPractitionerAvailability{
			ID:             uuid.NewString(),
			TenantID:       tctx.TenantID,
			PractitionerID: practitionerID,
			RecurrenceRule: rruleFromDay(day.DayOfWeek),
			AvailableFrom:  open,
			AvailableTo:    close,
			EffectiveFrom:  time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC),
			Status:         "ACTIVE",
			IsActive:       true,
			CreatedAt:      now,
			UpdatedAt:      now,
			CreatedAction:  "SET_HOURS",
			UpdatedAction:  "SET_HOURS",
		}
		if err := s.BookingRepository.CreatePractitionerAvailability(ctx, row); err != nil {
			return nil, err
		}
		s.cacheDel(ctx, cache.Key("booking", "practitioner_availability", row.ID))
		out = append(out, row)
	}
	return out, nil
}

// validateWithinPractitionerHours rejects appointments outside a
// practitioner's own working schedule. A practitioner with no working days on
// file is not bookable at all — Staff Directory shows those days as "Day off",
// and "Unscheduled days cannot be booked with this staff member".
func (s *BookingService) validateWithinPractitionerHours(ctx context.Context, branchID, practitionerID string, startAt, endAt time.Time) error {
	if practitionerID == "" {
		return nil
	}
	rows, err := s.BookingRepository.FindPractitionerAvailabilitiesByPractitioner(ctx, practitionerID)
	if err != nil {
		return err
	}
	active := make([]*db.BunPractitionerAvailability, 0, len(rows))
	for _, row := range rows {
		if row.IsActive && row.Status == "ACTIVE" && !row.AvailableFrom.IsZero() && !row.AvailableTo.IsZero() && row.RecurrenceRule != "" {
			active = append(active, row)
		}
	}

	loc := s.branchLocation(ctx, branchID)
	localStart := startAt.In(loc)
	localEnd := endAt.In(loc)
	if localStart.Year() != localEnd.Year() || localStart.YearDay() != localEnd.YearDay() {
		return fmt.Errorf("appointments must start and end on the same day")
	}

	day := (int(localStart.Weekday()) + 6) % 7
	startMin := localStart.Hour()*60 + localStart.Minute()
	endMin := localEnd.Hour()*60 + localEnd.Minute()

	// A practitioner special (leave / special cover) wins over the weekly
	// schedule for that date, same as branch specials do for branch hours.
	specials, err := s.BookingRepository.FindPractitionerSpecialHoursByPractitioner(ctx, practitionerID)
	if err != nil {
		return err
	}
	dateKey := localStart.Format("2006-01-02")
	for _, sp := range specials {
		if !specialDateMatchesDay(sp.IsYearly, sp.SpecialDate, localStart) {
			continue
		}
		if sp.IsClosed {
			name := strings.TrimSpace(sp.Name)
			if name == "" {
				name = "time off"
			}
			return fmt.Errorf("practitioner is unavailable on %s (%s)", dateKey, name)
		}
		if sp.OpenTime == nil || sp.CloseTime == nil {
			return nil // special opening with no time limit
		}
		openMin := wallClockMinutes(*sp.OpenTime)
		closeMin := wallClockMinutes(*sp.CloseTime)
		if closeMin > openMin && startMin >= openMin && endMin <= closeMin {
			return nil
		}
		return fmt.Errorf("appointment %s-%s is outside practitioner special hours on %s (%s-%s)",
			formatMinutes(startMin), formatMinutes(endMin), dateKey,
			formatMinutes(openMin), formatMinutes(closeMin))
	}

	var windows []string
	for _, row := range active {
		if !ruleCoversDay(row.RecurrenceRule, day) {
			continue
		}
		openMin := wallClockMinutes(row.AvailableFrom)
		closeMin := wallClockMinutes(row.AvailableTo)
		if closeMin <= openMin {
			continue
		}
		if startMin >= openMin && endMin <= closeMin {
			return nil
		}
		windows = append(windows, formatMinutes(openMin)+"-"+formatMinutes(closeMin))
	}

	if len(windows) == 0 {
		return fmt.Errorf("practitioner is not scheduled on %s", dayNames[day])
	}
	return fmt.Errorf("practitioner is only scheduled %s on %s", strings.Join(windows, ", "), dayNames[day])
}

// ScheduleTemplate

func (s *BookingService) GetScheduleTemplateByID(ctx context.Context, id string) (*db.BunScheduleTemplate, error) {
	ck := cache.Key("booking", "schedule_template", id)
	var cached db.BunScheduleTemplate
	if ok, _ := s.cacheGet(ctx, ck, &cached); ok {
		return &cached, nil
	}
	m, err := s.BookingRepository.FindScheduleTemplateByID(ctx, id)
	if err != nil || m == nil {
		return m, err
	}
	s.cacheSet(ctx, ck, m)
	return m, nil
}

func (s *BookingService) GetScheduleTemplates(ctx context.Context, branchID, practitionerID *string) ([]*db.BunScheduleTemplate, error) {
	if branchID != nil && *branchID != "" {
		return s.BookingRepository.FindScheduleTemplatesByBranch(ctx, *branchID)
	}
	if practitionerID != nil && *practitionerID != "" {
		return s.BookingRepository.FindScheduleTemplatesByPractitioner(ctx, *practitionerID)
	}
	return s.BookingRepository.ListScheduleTemplates(ctx)
}

func (s *BookingService) CreateScheduleTemplate(ctx context.Context, input model.ScheduleTemplateInput) (*db.BunScheduleTemplate, error) {
	tctx := sharedCtx.FromContext(ctx)
	now := time.Now()

	var practitionerID *string
	if input.PractitionerID != "" {
		practitionerID = &input.PractitionerID
	}

	m := &db.BunScheduleTemplate{
		ID:             uuid.NewString(),
		TenantID:       tctx.TenantID,
		BranchID:       tctx.BranchID,
		PractitionerID: practitionerID,
		RecurrenceRule: rruleFromDay(input.DayOfWeek),
		SlotDuration:   input.SlotDurationMinutes,
		BufferDuration: 0,
		Capacity:       1,
		BookedCount:    0,
		Status:         "ACTIVE",
		IsActive:       true,
		CreatedAt:      now,
		UpdatedAt:      now,
		CreatedAction:  "CREATE",
		UpdatedAction:  "CREATE",
	}
	if t, err := time.Parse("15:04", input.StartTime); err == nil {
		m.StartTime = time.Date(2000, 1, 1, t.Hour(), t.Minute(), 0, 0, time.UTC)
	} else if t, err := time.Parse("15:04:05", input.StartTime); err == nil {
		m.StartTime = time.Date(2000, 1, 1, t.Hour(), t.Minute(), t.Second(), 0, time.UTC)
	}
	if t, err := time.Parse("15:04", input.EndTime); err == nil {
		m.EndTime = time.Date(2000, 1, 1, t.Hour(), t.Minute(), 0, 0, time.UTC)
	} else if t, err := time.Parse("15:04:05", input.EndTime); err == nil {
		m.EndTime = time.Date(2000, 1, 1, t.Hour(), t.Minute(), t.Second(), 0, time.UTC)
	}
	effFrom := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	m.EffectiveFrom = effFrom

	if err := s.BookingRepository.CreateScheduleTemplate(ctx, m); err != nil {
		return nil, err
	}
	s.cacheDel(ctx, cache.Key("booking", "schedule_template", m.ID))
	return m, nil
}

func (s *BookingService) UpdateScheduleTemplate(ctx context.Context, id string, input model.ScheduleTemplateUpdateInput) (*db.BunScheduleTemplate, error) {
	existing, err := s.BookingRepository.FindScheduleTemplateByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, nil
	}
	if input.DayOfWeek != nil {
		existing.RecurrenceRule = rruleFromDay(*input.DayOfWeek)
	}
	if input.StartTime != nil {
		if t, err := time.Parse("15:04", *input.StartTime); err == nil {
			existing.StartTime = time.Date(2000, 1, 1, t.Hour(), t.Minute(), 0, 0, time.UTC)
		}
	}
	if input.EndTime != nil {
		if t, err := time.Parse("15:04", *input.EndTime); err == nil {
			existing.EndTime = time.Date(2000, 1, 1, t.Hour(), t.Minute(), 0, 0, time.UTC)
		}
	}
	if input.SlotDurationMinutes != nil {
		existing.SlotDuration = *input.SlotDurationMinutes
	}
	if input.IsActive != nil {
		existing.IsActive = *input.IsActive
	}
	existing.UpdatedAt = time.Now()
	existing.UpdatedAction = "UPDATE"

	if err := s.BookingRepository.UpdateScheduleTemplate(ctx, existing); err != nil {
		return nil, err
	}
	s.cacheDel(ctx, cache.Key("booking", "schedule_template", id))
	return existing, nil
}

func (s *BookingService) DeleteScheduleTemplate(ctx context.Context, id string) (bool, error) {
	existing, err := s.BookingRepository.FindScheduleTemplateByID(ctx, id)
	if err != nil {
		return false, err
	}
	if existing == nil {
		return false, nil
	}
	existing.IsActive = false
	existing.Status = "INACTIVE"
	existing.UpdatedAt = time.Now()
	existing.UpdatedAction = "DELETE"
	if err := s.BookingRepository.UpdateScheduleTemplate(ctx, existing); err != nil {
		return false, err
	}
	s.cacheDel(ctx, cache.Key("booking", "schedule_template", id))
	return true, nil
}

// AppointmentSlot

func (s *BookingService) GetAppointmentSlotByID(ctx context.Context, id string) (*db.BunAppointmentSlot, error) {
	ck := cache.Key("booking", "appointment_slot", id)
	var cached db.BunAppointmentSlot
	if ok, _ := s.cacheGet(ctx, ck, &cached); ok {
		return &cached, nil
	}
	m, err := s.BookingRepository.FindAppointmentSlotByID(ctx, id)
	if err != nil || m == nil {
		return m, err
	}
	s.cacheSet(ctx, ck, m)
	return m, nil
}

func (s *BookingService) GetAppointmentSlots(ctx context.Context, filter model.AppointmentSlotsFilter) ([]*db.BunAppointmentSlot, error) {
	return s.BookingRepository.FindAppointmentSlotsByFilter(ctx, filter.BranchID, filter.PractitionerID, filter.SlotDate, filter.Status)
}

func (s *BookingService) GenerateSlots(ctx context.Context, branchID, practitionerID, date string) ([]*db.BunAppointmentSlot, error) {
	tctx := sharedCtx.FromContext(ctx)
	now := time.Now()

	templates, err := s.BookingRepository.FindScheduleTemplatesByBranch(ctx, branchID)
	if err != nil {
		return nil, err
	}

	var slots []*db.BunAppointmentSlot
	for _, tmpl := range templates {
		if tmpl.PractitionerID != nil && *tmpl.PractitionerID != practitionerID {
			continue
		}
		if !tmpl.IsActive || tmpl.Status != "ACTIVE" {
			continue
		}

		start := tmpl.StartTime
		end := tmpl.EndTime
		dur := tmpl.SlotDuration

		for start.Before(end) {
			slotEnd := start.Add(time.Duration(dur) * time.Minute)
			if slotEnd.After(end) {
				break
			}

			var pid *string
			if tmpl.PractitionerID != nil {
				pid = tmpl.PractitionerID
			}

			slot := &db.BunAppointmentSlot{
				ID:                 uuid.NewString(),
				TenantID:           tctx.TenantID,
				ScheduleTemplateID: tmpl.ID,
				BranchID:           branchID,
				PractitionerID:     pid,
				StartAt:            start,
				EndAt:              slotEnd,
				Capacity:           tmpl.Capacity,
				BookedCount:        0,
				Status:             "AVAILABLE",
				GeneratedAt:        now,
				IsActive:           true,
				CreatedAt:          now,
				UpdatedAt:          now,
				CreatedAction:      "GENERATE",
				UpdatedAction:      "GENERATE",
			}
			if err := s.BookingRepository.CreateAppointmentSlot(ctx, slot); err != nil {
				return nil, err
			}
			slots = append(slots, slot)

			start = slotEnd.Add(time.Duration(tmpl.BufferDuration) * time.Minute)
		}
	}
	for _, sl := range slots {
		s.cacheDel(ctx, cache.Key("booking", "appointment_slot", sl.ID))
	}
	return slots, nil
}

func (s *BookingService) UpdateSlotStatus(ctx context.Context, id, status string) (*db.BunAppointmentSlot, error) {
	slot, err := s.BookingRepository.FindAppointmentSlotByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if slot == nil {
		return nil, nil
	}
	slot.Status = status
	slot.UpdatedAt = time.Now()
	slot.UpdatedAction = "UPDATE_STATUS"
	if err := s.BookingRepository.UpdateAppointmentSlot(ctx, slot); err != nil {
		return nil, err
	}
	s.cacheDel(ctx, cache.Key("booking", "appointment_slot", id))
	return slot, nil
}

// Appointment

func (s *BookingService) GetAppointmentByID(ctx context.Context, id string) (*db.BunAppointment, error) {
	ck := cache.Key("booking", "appointment", id)
	var cached db.BunAppointment
	if ok, _ := s.cacheGet(ctx, ck, &cached); ok {
		return &cached, nil
	}
	m, err := s.BookingRepository.FindAppointmentByID(ctx, id)
	if err != nil || m == nil {
		return m, err
	}
	s.cacheSet(ctx, ck, m)
	return m, nil
}

func (s *BookingService) GetAppointments(ctx context.Context, filter model.AppointmentsFilter) ([]*db.BunAppointment, error) {
	return s.BookingRepository.FindAppointmentsByFilter(ctx, filter.BranchID, filter.PatientID, filter.PractitionerID, filter.Status, filter.ScheduledStart, filter.ScheduledEnd)
}

func (s *BookingService) CreateAppointment(ctx context.Context, input model.AppointmentInput) (*db.BunAppointment, error) {
	tctx := sharedCtx.FromContext(ctx)
	if tctx.TenantID == "" {
		return nil, fmt.Errorf("missing tenant context")
	}
	if tctx.BranchID == "" {
		return nil, fmt.Errorf("missing branch context")
	}
	now := time.Now()

	var patientID *string
	if input.PatientID != "" {
		patientID = &input.PatientID
	}
	var practitionerID *string
	if input.PractitionerID != nil && *input.PractitionerID != "" {
		practitionerID = input.PractitionerID
	}
	startAt, err := parseTime(input.ScheduledStart)
	if err != nil {
		return nil, fmt.Errorf("invalid scheduled_start: %w", err)
	}
	endAt, err := parseTime(input.ScheduledEnd)
	if err != nil {
		return nil, fmt.Errorf("invalid scheduled_end: %w", err)
	}

	if err := s.validateWithinBranchHours(ctx, tctx.BranchID, startAt, endAt); err != nil {
		return nil, err
	}
	if err := s.validateWithinPractitionerHours(ctx, tctx.BranchID, ptrStr(practitionerID), startAt, endAt); err != nil {
		return nil, err
	}
	// The provider role check needs the chosen service, so it runs after the
	// appointment type is resolved below.

	notes := ""
	if input.Note != nil {
		notes = *input.Note
	}

	var appointmentTypeID *string
	var selectedAppointmentType *db.BunAppointmentType
	if input.AppointmentTypeID != nil && *input.AppointmentTypeID != "" {
		t, err := s.BookingRepository.GetAppointmentTypeByID(ctx, *input.AppointmentTypeID)
		if err != nil {
			return nil, err
		}
		if t == nil {
			return nil, fmt.Errorf("appointment type not found: %s", *input.AppointmentTypeID)
		}
		selectedAppointmentType = t
		appointmentTypeID = &t.ID
		// A service may only be provided by staff holding one of its roles.
		if err := s.validateProviderAssignment(ctx, t.ID, ptrStr(practitionerID)); err != nil {
			return nil, err
		}
	}

	var disciplineID *string
	if input.DisciplineID != nil && *input.DisciplineID != "" {
		d, err := s.BookingRepository.GetTherapyDisciplineByID(ctx, *input.DisciplineID)
		if err != nil {
			return nil, err
		}
		if d == nil {
			return nil, fmt.Errorf("therapy discipline not found: %s", *input.DisciplineID)
		}
		if input.AppointmentTypeID != nil && *input.AppointmentTypeID != "" {
			offered, err := s.BookingRepository.ListDisciplinesByType(ctx, *input.AppointmentTypeID)
			if err != nil {
				return nil, err
			}
			linked := false
			for _, o := range offered {
				if o.ID == d.ID {
					linked = true
					break
				}
			}
			if !linked {
				return nil, fmt.Errorf("discipline is not offered for the selected appointment type")
			}
		}
		disciplineID = &d.ID
	}

	if selectedAppointmentType != nil && selectedAppointmentType.DisciplineMode == "required" && disciplineID == nil {
		return nil, fmt.Errorf("discipline is required for the selected appointment type")
	}

	priceCents := 0
	if appointmentTypeID != nil && s.Payments != nil {
		// Snapshot the branch's price now; later catalog changes must not
		// rewrite what this booking owes.
		priceDisciplineID := (*string)(nil)
		if selectedAppointmentType != nil && selectedAppointmentType.DisciplineMode == "required" {
			priceDisciplineID = disciplineID
		}
		price, offered, err := s.Payments.GetBranchPrice(ctx, tctx.BranchID, *appointmentTypeID, priceDisciplineID)
		if err != nil {
			return nil, fmt.Errorf("unable to get branch service price: %w", err)
		}
		if !offered {
			return nil, fmt.Errorf("selected service is not offered for this branch and discipline")
		}
		priceCents = price
	}

	if err := s.validateSlotCapacity(ctx, tctx.BranchID, input.RoomID, appointmentTypeID, startAt, endAt, nil); err != nil {
		return nil, err
	}
	m := &db.BunAppointment{
		ID:                uuid.NewString(),
		TenantID:          tctx.TenantID,
		AppointmentSlotID: input.SlotID,
		BranchID:          tctx.BranchID,
		RoomID:            normalizeRoomID(input.RoomID),
		PatientID:         patientID,
		PractitionerID:    practitionerID,
		AppointmentTypeID: appointmentTypeID,
		DisciplineID:      disciplineID,
		PriceCents:        priceCents,
		StartAt:           startAt,
		EndAt:             endAt,
		Status:            "PENDING",
		Notes:             notes,
		CreatedAt:         now,
		UpdatedAt:         now,
		CreatedAction:     "CREATE",
		UpdatedAction:     "CREATE",
	}
	if err := s.BookingRepository.CreateAppointment(ctx, m); err != nil {
		return nil, err
	}
	s.cacheDel(ctx, cache.Key("booking", "appointment", m.ID))
	return m, nil
}

func (s *BookingService) UpdateAppointment(ctx context.Context, id string, input model.AppointmentUpdateInput) (*db.BunAppointment, error) {
	existing, err := s.BookingRepository.FindAppointmentByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, nil
	}
	if input.Status != nil {
		existing.Status = *input.Status
	}
	if input.Note != nil {
		existing.Notes = *input.Note
	}
	if input.PractitionerID != nil {
		if *input.PractitionerID == "" {
			return nil, fmt.Errorf("practitioner is required")
		}
		if existing.Status != "PENDING" && existing.Status != "CONFIRMED" {
			return nil, fmt.Errorf("cannot change practitioner for appointment in status %s", existing.Status)
		}
		if *input.PractitionerID != ptrStr(existing.PractitionerID) {
			if err := s.validateWithinPractitionerHours(
				ctx,
				existing.BranchID,
				*input.PractitionerID,
				existing.StartAt,
				existing.EndAt,
			); err != nil {
				return nil, err
			}
			// The service decides which roles may provide it.
			if err := s.validatePractitionerForAppointmentType(ctx, existing.AppointmentTypeID, *input.PractitionerID); err != nil {
				return nil, err
			}
			existing.PractitionerID = input.PractitionerID
		}
	}
	if input.RoomID != nil {
		if existing.Status != "PENDING" && existing.Status != "CONFIRMED" {
			return nil, fmt.Errorf("cannot change room for appointment in status %s", existing.Status)
		}
		// Validates room-mode requirement, service fit and capacity, ignoring this booking itself.
		if err := s.validateSlotCapacity(ctx, existing.BranchID, input.RoomID, existing.AppointmentTypeID, existing.StartAt, existing.EndAt, &existing.ID); err != nil {
			return nil, err
		}
		existing.RoomID = normalizeRoomID(input.RoomID)
	}
	existing.UpdatedAt = time.Now()
	existing.UpdatedAction = "UPDATE"
	if err := s.BookingRepository.UpdateAppointment(ctx, existing); err != nil {
		return nil, err
	}
	s.cacheDel(ctx, cache.Key("booking", "appointment", id))
	return existing, nil
}

func (s *BookingService) ConfirmAppointment(ctx context.Context, id string) (*db.BunAppointment, error) {
	existing, err := s.BookingRepository.FindAppointmentByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, nil
	}
	if existing.Status != "PENDING" {
		return nil, fmt.Errorf("cannot confirm appointment in status %s", existing.Status)
	}
	existing.Status = "CONFIRMED"
	existing.UpdatedAt = time.Now()
	existing.UpdatedAction = "CONFIRM"
	if err := s.BookingRepository.UpdateAppointment(ctx, existing); err != nil {
		return nil, err
	}
	s.cacheDel(ctx, cache.Key("booking", "appointment", id))
	return existing, nil
}

func (s *BookingService) StartAppointment(ctx context.Context, id string, goalIDs []string) (*db.BunAppointment, error) {
	existing, err := s.BookingRepository.FindAppointmentByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, nil
	}
	if existing.Status != "CONFIRMED" {
		return nil, fmt.Errorf("cannot start appointment in status %s", existing.Status)
	}
	branchCtx := sharedCtx.SetBranchID(ctx, existing.BranchID)
	if existing.PractitionerID == nil || *existing.PractitionerID == "" {
		// Services that need no provider start unassigned; everything else
		// (including bookings without a service type) still needs a therapist.
		requiresProvider := true
		if existing.AppointmentTypeID != nil && *existing.AppointmentTypeID != "" {
			rule, err := s.GetBranchProviderRule(branchCtx, *existing.AppointmentTypeID)
			if err != nil {
				return nil, err
			}
			if rule != nil {
				requiresProvider = rule.RequiresProvider
			}
		}
		if requiresProvider {
			return nil, fmt.Errorf("assign a practitioner before starting this appointment")
		}
	} else if err := s.validatePractitionerRole(branchCtx, ptrStr(existing.AppointmentTypeID), *existing.PractitionerID); err != nil {
		// Role assignments can change after the booking was made. Revalidate at
		// start so a stale appointment cannot bypass the service's provider rule.
		return nil, err
	}
	location := s.branchLocation(ctx, existing.BranchID)
	now := time.Now().In(location)
	start := existing.StartAt.In(location)
	startToday := sameCalendarDayInLocation(existing.StartAt, now, location)
	if !startToday {
		return nil, fmt.Errorf("appointment cannot be started: scheduled for %s, not today", start.UTC().Format(time.RFC3339))
	}
	// Sessions may start up to an hour ahead of the scheduled time.
	if earliest := existing.StartAt.Add(-time.Hour); now.Before(earliest) {
		return nil, fmt.Errorf("appointment cannot be started before %s", earliest.UTC().Format(time.RFC3339))
	}
	if s.Payments != nil && existing.PriceCents > 0 && existing.PatientID != nil {
		if mode, err := s.Payments.GetBranchPaymentMode(ctx, existing.BranchID); err == nil && mode == "upfront" {
			if err := s.Payments.HoldFunds(ctx, existing.TenantID, existing.BranchID, *existing.PatientID, existing.ID, existing.PriceCents); err != nil {
				return nil, fmt.Errorf("cannot start session: %w", err)
			}
		}
	}
	existing.Status = "IN_PROGRESS"
	existing.UpdatedAt = time.Now()
	existing.UpdatedAction = "START"
	if err := s.BookingRepository.UpdateAppointment(ctx, existing); err != nil {
		return nil, err
	}
	if len(goalIDs) > 0 {
		if _, err := s.SetAppointmentGoals(ctx, id, goalIDs); err != nil {
			return nil, err
		}
	}
	s.cacheDel(ctx, cache.Key("booking", "appointment", id))
	return existing, nil
}

// appointmentBillDescription names the bill line for a completed session.
func (s *BookingService) appointmentBillDescription(ctx context.Context, a *db.BunAppointment) string {
	if a.AppointmentTypeID == nil || *a.AppointmentTypeID == "" {
		return "Session"
	}
	if t, err := s.BookingRepository.GetAppointmentTypeByID(ctx, *a.AppointmentTypeID); err == nil && t != nil && t.Name != "" {
		return "Session — " + t.Name
	}
	return "Session"
}

func (s *BookingService) CompleteAppointment(ctx context.Context, id string) (*db.BunAppointment, error) {
	existing, err := s.BookingRepository.FindAppointmentByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, nil
	}
	if existing.Status != "IN_PROGRESS" {
		return nil, fmt.Errorf("cannot complete appointment in status %s", existing.Status)
	}
	if s.Payments != nil && existing.PatientID != nil {
		// Every completed session raises a bill; unpaid bills are settled later
		// from the patient's credit wallet in the Billing tab.
		if err := s.Payments.RaiseBillForAppointment(
			ctx, existing.TenantID, existing.BranchID, *existing.PatientID, existing.ID,
			s.appointmentBillDescription(ctx, existing), existing.PriceCents,
		); err != nil {
			return nil, fmt.Errorf("cannot complete session: %w", err)
		}
		// Upfront sessions already hold the credits, so completion settles the bill.
		if existing.PriceCents > 0 {
			mode, err := s.Payments.GetBranchPaymentMode(ctx, existing.BranchID)
			if err != nil {
				return nil, err
			}
			if mode == "upfront" {
				if err := s.Payments.CaptureHold(ctx, existing.TenantID, existing.BranchID, *existing.PatientID, existing.ID, existing.PriceCents); err != nil {
					return nil, fmt.Errorf("cannot complete session: %w", err)
				}
				if err := s.Payments.MarkBillPaidByAppointment(ctx, existing.ID); err != nil {
					return nil, fmt.Errorf("cannot complete session: %w", err)
				}
			}
		}
	}
	existing.Status = "DONE"
	existing.UpdatedAt = time.Now()
	existing.UpdatedAction = "COMPLETE"
	if err := s.BookingRepository.UpdateAppointment(ctx, existing); err != nil {
		return nil, err
	}
	s.cacheDel(ctx, cache.Key("booking", "appointment", id))
	return existing, nil
}

func (s *BookingService) CancelAppointment(ctx context.Context, id string, reason string) (*db.BunAppointment, error) {
	existing, err := s.BookingRepository.FindAppointmentByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, nil
	}
	if existing.Status == "DONE" || existing.Status == "CANCELLED" {
		return nil, fmt.Errorf("cannot cancel appointment in status %s", existing.Status)
	}
	now := time.Now()
	existing.Status = "CANCELLED"
	existing.CancellationReason = reason
	existing.CancelledAt = &now
	existing.UpdatedAt = now
	existing.UpdatedAction = "CANCEL"
	if err := s.BookingRepository.UpdateAppointment(ctx, existing); err != nil {
		return nil, err
	}
	if s.Payments != nil {
		_ = s.Payments.ReleaseHold(ctx, id)
	}
	s.cacheDel(ctx, cache.Key("booking", "appointment", id))
	return existing, nil
}

func (s *BookingService) RescheduleAppointment(ctx context.Context, id string, input model.RescheduleAppointmentInput) (*db.BunAppointment, error) {
	existing, err := s.BookingRepository.FindAppointmentByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, nil
	}
	if existing.Status == "DONE" || existing.Status == "CANCELLED" {
		return nil, fmt.Errorf("cannot reschedule appointment in status %s", existing.Status)
	}
	startAt, err := parseTime(input.ScheduledStart)
	if err != nil {
		return nil, fmt.Errorf("invalid scheduled_start: %w", err)
	}
	endAt, err := parseTime(input.ScheduledEnd)
	if err != nil {
		return nil, fmt.Errorf("invalid scheduled_end: %w", err)
	}

	if err := s.validateWithinBranchHours(ctx, existing.BranchID, startAt, endAt); err != nil {
		return nil, err
	}

	practitionerForCheck := ptrStr(existing.PractitionerID)
	if input.PractitionerID != nil && *input.PractitionerID != "" {
		practitionerForCheck = *input.PractitionerID
	}
	if err := s.validateWithinPractitionerHours(ctx, existing.BranchID, practitionerForCheck, startAt, endAt); err != nil {
		return nil, err
	}
	// Explicitly choosing a new provider is subject to the service's provider
	// role restriction. An unchanged legacy assignment is left intact.
	if input.PractitionerID != nil && *input.PractitionerID != "" {
		if err := s.validatePractitionerForAppointmentType(ctx, existing.AppointmentTypeID, practitionerForCheck); err != nil {
			return nil, err
		}
	}

	roomID := existing.RoomID
	if input.RoomID != nil {
		roomID = normalizeRoomID(input.RoomID)
	}
	if err := s.validateSlotCapacity(ctx, existing.BranchID, roomID, existing.AppointmentTypeID, startAt, endAt, &existing.ID); err != nil {
		return nil, err
	}

	now := time.Now()
	oldStatus := existing.Status
	newPractitionerID := existing.PractitionerID
	if input.PractitionerID != nil && *input.PractitionerID != "" {
		newPractitionerID = input.PractitionerID
	}

	existing.Status = "RESCHEDULED"
	existing.RescheduleReason = input.Reason
	existing.RescheduledToID = nil
	existing.UpdatedAt = now
	existing.UpdatedAction = "RESCHEDULE"
	if err := s.BookingRepository.UpdateAppointment(ctx, existing); err != nil {
		return nil, err
	}

	newAppt := &db.BunAppointment{
		ID:                uuid.New().String(),
		TenantID:          existing.TenantID,
		BranchID:          existing.BranchID,
		RoomID:            roomID,
		PatientID:         existing.PatientID,
		PractitionerID:    newPractitionerID,
		AppointmentTypeID: existing.AppointmentTypeID,
		DisciplineID:      existing.DisciplineID,
		PriceCents:        existing.PriceCents,
		AppointmentSlotID: existing.AppointmentSlotID,
		StartAt:           startAt,
		EndAt:             endAt,
		Status:            oldStatus,
		Notes:             existing.Notes,
		RescheduledFromID: &existing.ID,
		CreatedAt:         now,
		UpdatedAt:         now,
		CreatedAction:     "RESCHEDULE",
		UpdatedAction:     "RESCHEDULE",
	}
	if err := s.BookingRepository.CreateAppointment(ctx, newAppt); err != nil {
		return nil, err
	}

	existing.RescheduledToID = &newAppt.ID
	if err := s.BookingRepository.UpdateAppointment(ctx, existing); err != nil {
		return nil, err
	}

	s.cacheDel(ctx, cache.Key("booking", "appointment", id))
	s.cacheDel(ctx, cache.Key("booking", "appointment", newAppt.ID))
	return newAppt, nil
}

// ScheduleException

func (s *BookingService) GetScheduleExceptionByID(ctx context.Context, id string) (*db.BunScheduleException, error) {
	ck := cache.Key("booking", "schedule_exception", id)
	var cached db.BunScheduleException
	if ok, _ := s.cacheGet(ctx, ck, &cached); ok {
		return &cached, nil
	}
	m, err := s.BookingRepository.FindScheduleExceptionByID(ctx, id)
	if err != nil || m == nil {
		return m, err
	}
	s.cacheSet(ctx, ck, m)
	return m, nil
}

func (s *BookingService) GetScheduleExceptions(ctx context.Context, branchID, practitionerID *string) ([]*db.BunScheduleException, error) {
	if branchID != nil && *branchID != "" {
		return s.BookingRepository.FindScheduleExceptionsByBranch(ctx, *branchID)
	}
	if practitionerID != nil && *practitionerID != "" {
		return s.BookingRepository.FindScheduleExceptionsByPractitioner(ctx, *practitionerID)
	}
	return s.BookingRepository.ListScheduleExceptions(ctx)
}

func (s *BookingService) CreateScheduleException(ctx context.Context, input model.ScheduleExceptionInput) (*db.BunScheduleException, error) {
	tctx := sharedCtx.FromContext(ctx)
	now := time.Now()

	excDate, err := parseTime(input.ExceptionDate)
	if err != nil {
		return nil, fmt.Errorf("invalid exception_date: %w", err)
	}
	startAt := time.Date(excDate.Year(), excDate.Month(), excDate.Day(), 0, 0, 0, 0, time.UTC)
	endAt := time.Date(excDate.Year(), excDate.Month(), excDate.Day(), 23, 59, 59, 0, time.UTC)

	m := &db.BunScheduleException{
		ID:             uuid.NewString(),
		TenantID:       tctx.TenantID,
		PractitionerID: &input.PractitionerID,
		Type:           "OVERRIDE",
		Reason:         "Schedule exception",
		StartAt:        startAt,
		EndAt:          endAt,
		Status:         "ACTIVE",
		IsActive:       true,
		CreatedAt:      now,
		UpdatedAt:      now,
		CreatedAction:  "CREATE",
		UpdatedAction:  "CREATE",
	}
	if tctx.BranchID != "" {
		branchID := tctx.BranchID
		m.ScheduleTemplateID = &branchID
	}
	if err := s.BookingRepository.CreateScheduleException(ctx, m); err != nil {
		return nil, err
	}
	s.cacheDel(ctx, cache.Key("booking", "schedule_exception", m.ID))
	return m, nil
}

func (s *BookingService) DeleteScheduleException(ctx context.Context, id string) (bool, error) {
	existing, err := s.BookingRepository.FindScheduleExceptionByID(ctx, id)
	if err != nil {
		return false, err
	}
	if existing == nil {
		return false, nil
	}
	existing.IsActive = false
	existing.Status = "CANCELLED"
	existing.UpdatedAt = time.Now()
	existing.UpdatedAction = "DELETE"
	if err := s.BookingRepository.UpdateScheduleException(ctx, existing); err != nil {
		return false, err
	}
	s.cacheDel(ctx, cache.Key("booking", "schedule_exception", id))
	return true, nil
}

// Appointment Goals

func (s *BookingService) GetAppointmentGoals(ctx context.Context, appointmentID string) ([]*db.BunAppointmentGoal, error) {
	return s.BookingRepository.FindAppointmentGoals(ctx, appointmentID)
}

func (s *BookingService) SetAppointmentGoals(ctx context.Context, appointmentID string, goalIDs []string) ([]*db.BunAppointmentGoal, error) {
	if err := s.BookingRepository.RemoveAppointmentGoals(ctx, appointmentID); err != nil {
		return nil, err
	}
	tctx := sharedCtx.FromContext(ctx)
	now := time.Now()
	list := make([]*db.BunAppointmentGoal, 0, len(goalIDs))
	for _, gid := range goalIDs {
		list = append(list, &db.BunAppointmentGoal{
			ID:            uuid.NewString(),
			TenantID:      tctx.TenantID,
			AppointmentID: appointmentID,
			GoalID:        gid,
			Progress:      0,
			Status:        "Not Started",
			IsActive:      true,
			CreatedAt:     now,
			UpdatedAt:     now,
			CreatedAction: "CREATE",
		})
	}
	if len(list) > 0 {
		if err := s.BookingRepository.CreateAppointmentGoals(ctx, list); err != nil {
			return nil, err
		}
	}
	s.cacheDel(ctx, cache.Key("booking", "appointment", appointmentID))
	return s.BookingRepository.FindAppointmentGoals(ctx, appointmentID)
}

func (s *BookingService) UpdateAppointmentGoal(ctx context.Context, id string, input model.AppointmentGoalUpdateInput) (*db.BunAppointmentGoal, error) {
	existing, err := s.BookingRepository.FindAppointmentGoalByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, nil
	}
	if input.Progress != nil {
		existing.Progress = *input.Progress
	}
	if input.Status != nil && *input.Status != "" {
		existing.Status = *input.Status
	}
	if input.Notes != nil {
		existing.Notes = *input.Notes
	}
	existing.UpdatedAt = time.Now()
	existing.UpdatedAction = "UPDATE"
	if err := s.BookingRepository.UpdateAppointmentGoal(ctx, existing); err != nil {
		return nil, err
	}
	s.cacheDel(ctx, cache.Key("booking", "appointment", existing.AppointmentID))
	return existing, nil
}

func (s *BookingService) RemoveAppointmentGoal(ctx context.Context, id string) (bool, error) {
	existing, err := s.BookingRepository.FindAppointmentGoalByID(ctx, id)
	if err != nil {
		return false, err
	}
	if existing == nil {
		return false, nil
	}
	if err := s.BookingRepository.RemoveAppointmentGoal(ctx, id); err != nil {
		return false, err
	}
	s.cacheDel(ctx, cache.Key("booking", "appointment", existing.AppointmentID))
	return true, nil
}

// SOAP Notes

func (s *BookingService) GetAppointmentSoap(ctx context.Context, appointmentID string) (*db.BunSoapNote, error) {
	return s.BookingRepository.FindSoapNoteByAppointment(ctx, appointmentID)
}

func (s *BookingService) UpsertSoapNote(ctx context.Context, appointmentID string, input model.SoapNoteInput) (*db.BunSoapNote, error) {
	existing, err := s.BookingRepository.FindSoapNoteByAppointment(ctx, appointmentID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	if existing == nil {
		tctx := sharedCtx.FromContext(ctx)
		existing = &db.BunSoapNote{
			ID:            uuid.NewString(),
			TenantID:      tctx.TenantID,
			AppointmentID: appointmentID,
			Subjective:    derefStr(input.Subjective),
			Objective:     derefStr(input.Objective),
			Assessment:    derefStr(input.Assessment),
			Plan:          derefStr(input.Plan),
			CreatedAt:     now,
			UpdatedAt:     now,
			CreatedAction: "CREATE",
		}
		if err := s.BookingRepository.CreateSoapNote(ctx, existing); err != nil {
			return nil, err
		}
	} else {
		if input.Subjective != nil {
			existing.Subjective = *input.Subjective
		}
		if input.Objective != nil {
			existing.Objective = *input.Objective
		}
		if input.Assessment != nil {
			existing.Assessment = *input.Assessment
		}
		if input.Plan != nil {
			existing.Plan = *input.Plan
		}
		existing.UpdatedAt = now
		existing.UpdatedAction = "UPDATE"
		if err := s.BookingRepository.UpdateSoapNote(ctx, existing); err != nil {
			return nil, err
		}
	}
	s.cacheDel(ctx, cache.Key("booking", "appointment", appointmentID))
	return existing, nil
}

func (s *BookingService) GetAppointmentGoalByID(ctx context.Context, id string) (*db.BunAppointmentGoal, error) {
	return s.BookingRepository.FindAppointmentGoalByID(ctx, id)
}

func (s *BookingService) GetSoapNoteByID(ctx context.Context, id string) (*db.BunSoapNote, error) {
	return s.BookingRepository.FindSoapNoteByID(ctx, id)
}

// Helpers

func parseTimeVal(s string) time.Time {
	t, err := time.Parse("15:04", s)
	if err != nil {
		t, err = time.Parse("15:04:05", s)
		if err != nil {
			return time.Time{}
		}
	}
	return time.Date(2000, 1, 1, t.Hour(), t.Minute(), t.Second(), 0, time.UTC)
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("15:04")
}

func formatDateTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}

func rruleFromDay(d int) string {
	code, ok := dayToRRULE[d]
	if !ok {
		return ""
	}
	return fmt.Sprintf("FREQ=WEEKLY;BYDAY=%s", code)
}

// daysFromRRULE expands a BYDAY list into weekday indexes (Monday = 0 …
// Sunday = 6). A single row can cover several days, e.g.
// "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR".
func daysFromRRULE(rrule string) []int {
	const marker = "BYDAY="
	idx := strings.Index(rrule, marker)
	if idx < 0 {
		return nil
	}
	var out []int
	for _, code := range strings.Split(rrule[idx+len(marker):], ",") {
		if d, ok := rruleToDay[strings.TrimSpace(code)]; ok {
			out = append(out, d)
		}
	}
	return out
}

// DaysFromRRule expands a BYDAY list into weekday indexes (Monday = 0 …
// Sunday = 6). Exported so GraphQL resolvers can expose the days a row
// covers; reading the whole rule (not a substring scan) avoids matching the
// "WE" inside "FREQ=WEEKLY".
func DaysFromRRule(rrule string) []int {
	const marker = "BYDAY="
	idx := strings.Index(rrule, marker)
	if idx < 0 {
		return nil
	}
	var out []int
	for _, code := range strings.Split(rrule[idx+len(marker):], ",") {
		if d, ok := rruleToDay[strings.TrimSpace(code)]; ok {
			out = append(out, d)
		}
	}
	return out
}

// ruleCoversDay reports whether a branch-hours row applies to a weekday.
// Matching must read the whole BYDAY list — scanning the rule for a code
// would also match "WE" inside "FREQ=WEEKLY".
func ruleCoversDay(rrule string, day int) bool {
	for _, d := range DaysFromRRule(rrule) {
		if d == day {
			return true
		}
	}
	return false
}

func parseTime(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, err
	}
	return t, nil
}

func sameCalendarDayInLocation(a, b time.Time, location *time.Location) bool {
	a = a.In(location)
	b = b.In(location)
	return a.Year() == b.Year() && a.YearDay() == b.YearDay()
}

func ptrStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func normalizeRoomID(roomID *string) *string {
	if roomID == nil {
		return nil
	}
	v := strings.TrimSpace(*roomID)
	if v == "" {
		return nil
	}
	return &v
}

func (s *BookingService) GetBranchSlotSettings(ctx context.Context, branchID string) (*db.BunBranchSlotSettings, error) {
	return s.BookingRepository.GetBranchSlotSettings(ctx, branchID)
}

func (s *BookingService) SetBranchSlotSettings(ctx context.Context, branchID, slotMode string, slotCapacity int) (*db.BunBranchSlotSettings, error) {
	slotMode = strings.TrimSpace(strings.ToLower(slotMode))
	if slotMode != "manual" && slotMode != "provider" && slotMode != "room" {
		return nil, fmt.Errorf("invalid slot mode %q", slotMode)
	}
	if slotCapacity <= 0 {
		return nil, fmt.Errorf("slot capacity must be positive")
	}
	upcoming, err := s.BookingRepository.ListUpcomingAppointmentsByBranch(ctx, branchID)
	if err != nil {
		return nil, err
	}
	if err := s.checkUpcomingOverflow(upcoming, slotMode, slotCapacity); err != nil {
		return nil, err
	}
	tctx := sharedCtx.FromContext(ctx)
	m := &db.BunBranchSlotSettings{
		BranchID:     branchID,
		TenantID:     tctx.TenantID,
		SlotMode:     slotMode,
		SlotCapacity: slotCapacity,
		CreatedAt:    time.Now(),
	}
	if err := s.BookingRepository.UpsertBranchSlotSettings(ctx, m); err != nil {
		return nil, err
	}
	return m, nil
}

func (s *BookingService) ListBranchRooms(ctx context.Context, branchID string) ([]*db.BunBranchRoom, error) {
	return s.BookingRepository.ListRoomsByBranch(ctx, branchID)
}

func (s *BookingService) GetBranchRoom(ctx context.Context, id string) (*db.BunBranchRoom, error) {
	return s.BookingRepository.GetRoomByID(ctx, id)
}

func (s *BookingService) CreateBranchRoom(ctx context.Context, branchID, name string, roomCapacity int, appointmentTypeIDs []string) (*db.BunBranchRoom, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("room name is required")
	}
	if roomCapacity <= 0 {
		return nil, fmt.Errorf("room capacity must be positive")
	}
	tctx := sharedCtx.FromContext(ctx)
	m := &db.BunBranchRoom{
		ID:           uuid.NewString(),
		TenantID:     tctx.TenantID,
		BranchID:     branchID,
		Name:         name,
		RoomCapacity: roomCapacity,
		IsActive:     true,
		CreatedAt:    time.Now(),
	}
	if err := s.BookingRepository.CreateRoom(ctx, m, appointmentTypeIDs); err != nil {
		return nil, err
	}
	return m, nil
}

func (s *BookingService) UpdateBranchRoom(ctx context.Context, id string, name *string, roomCapacity *int, appointmentTypeIDs *[]string) (*db.BunBranchRoom, error) {
	m, err := s.BookingRepository.GetRoomByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, fmt.Errorf("room not found")
	}
	if name != nil {
		v := strings.TrimSpace(*name)
		if v == "" {
			return nil, fmt.Errorf("room name is required")
		}
		m.Name = v
	}
	if roomCapacity != nil {
		if *roomCapacity <= 0 {
			return nil, fmt.Errorf("room capacity must be positive")
		}
		m.RoomCapacity = *roomCapacity
	}
	now := time.Now()
	m.UpdatedAt = &now
	var ids []string
	if appointmentTypeIDs != nil {
		ids = *appointmentTypeIDs
	} else {
		existing, err := s.BookingRepository.GetRoomAppointmentTypeIDs(ctx, id)
		if err != nil {
			return nil, err
		}
		ids = existing
	}
	if err := s.BookingRepository.UpdateRoom(ctx, m, ids); err != nil {
		return nil, err
	}
	return m, nil
}

func (s *BookingService) DeleteBranchRoom(ctx context.Context, id string) error {
	return s.BookingRepository.DeleteRoom(ctx, id)
}

func (s *BookingService) GetRoomAppointmentTypeIDs(ctx context.Context, roomID string) ([]string, error) {
	return s.BookingRepository.GetRoomAppointmentTypeIDs(ctx, roomID)
}

func (s *BookingService) validateSlotCapacity(ctx context.Context, branchID string, roomID *string, appointmentTypeID *string, startAt, endAt time.Time, excludeAppointmentID *string) error {
	settings, err := s.BookingRepository.GetBranchSlotSettings(ctx, branchID)
	if err != nil {
		return err
	}
	slotMode := "manual"
	slotCapacity := 4
	if settings != nil {
		slotMode = settings.SlotMode
		slotCapacity = settings.SlotCapacity
	}
	roomID = normalizeRoomID(roomID)
	if slotMode == "room" && roomID == nil {
		return fmt.Errorf("room is required when slot mode is room")
	}
	// A room is optional outside room mode, but when chosen it must fit the
	// service and have capacity.
	if roomID != nil {
		room, err := s.BookingRepository.GetRoomByID(ctx, *roomID)
		if err != nil {
			return err
		}
		if room == nil || !room.IsActive || room.BranchID != branchID {
			return fmt.Errorf("room not found")
		}
		if appointmentTypeID != nil && *appointmentTypeID != "" {
			allowed, err := s.BookingRepository.GetRoomAppointmentTypeIDs(ctx, *roomID)
			if err != nil {
				return err
			}
			if len(allowed) > 0 {
				ok := false
				for _, v := range allowed {
					if v == *appointmentTypeID {
						ok = true
						break
					}
				}
				if !ok {
					return fmt.Errorf("selected room does not support the chosen appointment type")
				}
			}
		}
		count, err := s.BookingRepository.CountOverlappingAppointments(ctx, branchID, roomID, startAt, endAt, excludeAppointmentID)
		if err != nil {
			return err
		}
		cap := room.RoomCapacity
		if count >= cap {
			return fmt.Errorf("selected room is fully booked for that time slot")
		}
		if slotMode == "room" {
			return nil
		}
	}
	if slotMode == "provider" {
		providers, err := s.countAvailableProvidersAtSlot(ctx, branchID, startAt, endAt)
		if err != nil {
			return err
		}
		if providers <= 0 {
			return fmt.Errorf("no providers are available for that time slot")
		}
		count, err := s.BookingRepository.CountOverlappingAppointments(ctx, branchID, nil, startAt, endAt, excludeAppointmentID)
		if err != nil {
			return err
		}
		if count >= providers {
			return fmt.Errorf("slot is fully booked for that time — all providers are busy")
		}
		return nil
	}
	// manual: the weekday's slot capacity overrides the branch default
	slotCapacity = s.dayManualCapacity(ctx, branchID, startAt, slotCapacity)
	count, err := s.BookingRepository.CountOverlappingAppointments(ctx, branchID, nil, startAt, endAt, excludeAppointmentID)
	if err != nil {
		return err
	}
	if count >= slotCapacity {
		return fmt.Errorf("slot is fully booked (capacity %d)", slotCapacity)
	}
	return nil
}

func (s *BookingService) countAvailableProvidersAtSlot(ctx context.Context, branchID string, startAt, endAt time.Time) (int, error) {
	if s.BranchTimezone == nil {
		settings, err := s.BookingRepository.GetBranchSlotSettings(ctx, branchID)
		if err != nil {
			return 0, err
		}
		_ = settings
	}
	loc := s.branchLocation(ctx, branchID)
	localStart := startAt.In(loc)
	branchHours, err := s.BookingRepository.FindBranchHoursByBranch(ctx, branchID)
	if err != nil {
		return 0, err
	}
	_ = branchHours
	_ = localStart
	// Count practitioners whose weekly or special hours cover this slot
	branches, err := s.BookingRepository.FindPractitionerBranchesByBranch(ctx, branchID)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, pb := range branches {
		if !pb.IsActive {
			continue
		}
		specials, err := s.BookingRepository.FindPractitionerSpecialHoursByBranch(ctx, branchID)
		if err != nil {
			return 0, err
		}
		_ = specials
		// Reuse the same provider-hour check used for validation
		if err := s.validateWithinPractitionerHours(ctx, branchID, pb.PractitionerID, startAt, endAt); err == nil {
			count++
		}
	}
	// Also count globally if no branch affiliations
	if count == 0 && len(branches) == 0 {
		return 1, nil
	}
	if count == 0 {
		return 0, nil
	}
	return count, nil
}

func (s *BookingService) checkUpcomingOverflow(upcoming []*db.BunAppointment, slotMode string, slotCapacity int) error {
	if len(upcoming) == 0 {
		return nil
	}
	type key struct {
		start int64
		end   int64
		room  string
	}
	counts := map[key]int{}
	for _, a := range upcoming {
		k := key{start: a.StartAt.Unix(), end: a.EndAt.Unix()}
		if slotMode == "room" && a.RoomID != nil {
			k.room = *a.RoomID
		}
		counts[k]++
	}
	for _, c := range counts {
		if slotMode == "room" {
			// For room mode we would need per-room caps; conservatively check manual cap if no room cap lookup — skip strict check here
			if c > slotCapacity {
				return fmt.Errorf("cannot update slot settings: a future time slot already has %d bookings which exceeds the new capacity", c)
			}
		} else if c > slotCapacity {
			return fmt.Errorf("cannot update slot settings: a future time slot already has %d bookings which exceeds the new capacity of %d — reschedule first", c, slotCapacity)
		}
	}
	return nil
}

func positiveIntPtr(v *int) *int {
	if v == nil || *v <= 0 {
		return nil
	}
	return v
}

// dayManualCapacity returns the slot capacity configured on the branch hours
// for the weekday of startAt (branch-local), or fallback when none is set.
func (s *BookingService) dayManualCapacity(ctx context.Context, branchID string, startAt time.Time, fallback int) int {
	hours, err := s.BookingRepository.FindBranchHoursByBranch(ctx, branchID)
	if err != nil {
		return fallback
	}
	weekday := (int(startAt.In(s.branchLocation(ctx, branchID)).Weekday()) + 6) % 7 // Monday=0
	for _, h := range hours {
		if !h.IsActive || h.SlotCapacity == nil {
			continue
		}
		for _, d := range DaysFromRRule(h.RecurrenceRule) {
			if d == weekday {
				return *h.SlotCapacity
			}
		}
	}
	return fallback
}
