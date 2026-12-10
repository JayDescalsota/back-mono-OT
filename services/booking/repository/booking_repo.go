package repository

import (
	"context"
	"database/sql"
	"time"

	"github.com/clinicmanager/services/booking/db"
	sharedctx "github.com/clinicmanager/shared/context"
	shareddb "github.com/clinicmanager/shared/db"
	"github.com/uptrace/bun"
)

type BookingRepository struct {
	branchdb *shareddb.ScopedDB
	tenantdb *shareddb.ScopedDB
	alldb    *shareddb.ScopedDB
}

func NewBookingRepository(dbs *shareddb.DBSet) *BookingRepository {
	return &BookingRepository{
		branchdb: dbs.BranchDB,
		tenantdb: dbs.TenantDB,
		alldb:    dbs.AllDB,
	}
}

// BranchHours

func (r *BookingRepository) FindBranchHoursByID(ctx context.Context, id string) (*db.BunBranchHours, error) {
	var m db.BunBranchHours
	err := r.tenantdb.NewSelect(ctx, &m).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *BookingRepository) FindBranchHoursByBranch(ctx context.Context, branchID string) ([]*db.BunBranchHours, error) {
	var list []*db.BunBranchHours
	err := r.tenantdb.NewSelect(ctx, &list).Where("branch_id = ?", branchID).Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

// BranchSpecialHours

func (r *BookingRepository) FindSpecialHoursByID(ctx context.Context, id string) (*db.BunBranchSpecialHours, error) {
	var m db.BunBranchSpecialHours
	err := r.tenantdb.NewSelect(ctx, &m).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *BookingRepository) FindSpecialHoursByBranch(ctx context.Context, branchID string) ([]*db.BunBranchSpecialHours, error) {
	var list []*db.BunBranchSpecialHours
	err := r.tenantdb.NewSelect(ctx, &list).
		Where("branch_id = ?", branchID).
		Where("is_active = true").
		Order("special_date ASC").
		Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (r *BookingRepository) CreateSpecialHours(ctx context.Context, m *db.BunBranchSpecialHours) error {
	_, err := r.tenantdb.NewInsert(ctx, m).Exec(ctx)
	return err
}

func (r *BookingRepository) UpdateSpecialHours(ctx context.Context, m *db.BunBranchSpecialHours) error {
	_, err := r.tenantdb.NewUpdate(ctx, m).Where("id = ?", m.ID).Exec(ctx)
	return err
}

// PractitionerSpecialHours

func (r *BookingRepository) FindPractitionerSpecialHoursByID(ctx context.Context, id string) (*db.BunPractitionerSpecialHours, error) {
	var m db.BunPractitionerSpecialHours
	err := r.tenantdb.NewSelect(ctx, &m).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *BookingRepository) FindPractitionerSpecialHoursByPractitioner(ctx context.Context, practitionerID string) ([]*db.BunPractitionerSpecialHours, error) {
	var list []*db.BunPractitionerSpecialHours
	err := r.tenantdb.NewSelect(ctx, &list).
		Where("practitioner_id = ?", practitionerID).
		Where("is_active = true").
		Order("special_date ASC").
		Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (r *BookingRepository) CreatePractitionerSpecialHours(ctx context.Context, m *db.BunPractitionerSpecialHours) error {
	_, err := r.tenantdb.NewInsert(ctx, m).Exec(ctx)
	return err
}

func (r *BookingRepository) UpdatePractitionerSpecialHours(ctx context.Context, m *db.BunPractitionerSpecialHours) error {
	_, err := r.tenantdb.NewUpdate(ctx, m).Where("id = ?", m.ID).Exec(ctx)
	return err
}

func (r *BookingRepository) ListBranchHours(ctx context.Context) ([]*db.BunBranchHours, error) {
	var list []*db.BunBranchHours
	err := r.branchdb.NewSelect(ctx, &list).Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

// Appointment types are a global lookup shared by all branches, plus the
// services the caller's own clinic created (tenantID may be empty to list
// globals only).
func (r *BookingRepository) ListAppointmentTypes(ctx context.Context, tenantID string) ([]*db.BunAppointmentType, error) {
	var list []*db.BunAppointmentType
	q := r.alldb.NewSelect(ctx, &list).Where("is_active = true")
	if tenantID == "" {
		q = q.Where("owner_tenant_id IS NULL")
	} else {
		q = q.Where("(owner_tenant_id IS NULL OR owner_tenant_id = ?)", tenantID)
	}
	err := q.Order("sort_order ASC").Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (r *BookingRepository) ListClinicServiceCatalog(ctx context.Context, tenantID string) ([]*db.BunAppointmentType, error) {
	var list []*db.BunAppointmentType
	err := r.alldb.NewSelect(ctx, &list).
		Where("owner_tenant_id = ?", tenantID).
		Order("sort_order ASC").
		Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (r *BookingRepository) ListDisciplinesByType(ctx context.Context, appointmentTypeID string) ([]*db.BunTherapyDiscipline, error) {
	var list []*db.BunTherapyDiscipline
	err := r.alldb.NewSelect(ctx, &list).
		Where("is_active = true").
		Where("id IN (SELECT discipline_id FROM booking_appointment_type_disciplines WHERE appointment_type_id = ?)", appointmentTypeID).
		Order("sort_order ASC").
		Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (r *BookingRepository) ListTherapyDisciplines(ctx context.Context) ([]*db.BunTherapyDiscipline, error) {
	var list []*db.BunTherapyDiscipline
	err := r.alldb.NewSelect(ctx, &list).Where("is_active = true").Order("sort_order ASC").Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (r *BookingRepository) GetTherapyDisciplineByID(ctx context.Context, id string) (*db.BunTherapyDiscipline, error) {
	var m db.BunTherapyDiscipline
	err := r.alldb.NewSelect(ctx, &m).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *BookingRepository) GetAppointmentTypeByID(ctx context.Context, id string) (*db.BunAppointmentType, error) {
	var m db.BunAppointmentType
	tenantID := sharedctx.FromContext(ctx).TenantID
	query := r.alldb.NewSelect(ctx, &m).Where("id = ?", id)
	if tenantID == "" {
		query = query.Where("owner_tenant_id IS NULL")
	} else {
		query = query.Where("(owner_tenant_id IS NULL OR owner_tenant_id = ?)", tenantID)
	}
	err := query.Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *BookingRepository) AppointmentTypeCodeExists(ctx context.Context, code, tenantID string) (bool, error) {
	var m db.BunAppointmentType
	query := r.alldb.NewSelect(ctx, &m).Where("code = ?", code)
	if tenantID == "" {
		query = query.Where("owner_tenant_id IS NULL")
	} else {
		query = query.Where("(owner_tenant_id IS NULL OR owner_tenant_id = ?)", tenantID)
	}
	err := query.Limit(1).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (r *BookingRepository) NextAppointmentTypeSortOrder(ctx context.Context) (int, error) {
	var maxSortOrder int
	err := r.alldb.Raw().NewSelect().
		TableExpr("booking_appointment_types").
		ColumnExpr("COALESCE(MAX(sort_order), 0)").
		Scan(ctx, &maxSortOrder)
	if err != nil {
		return 0, err
	}
	return maxSortOrder + 10, nil
}

func (r *BookingRepository) CreateAppointmentType(ctx context.Context, appointmentType *db.BunAppointmentType, disciplineIDs []string) error {
	tx, err := r.alldb.Raw().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.NewInsert().Model(appointmentType).Exec(ctx); err != nil {
		return err
	}
	if len(disciplineIDs) > 0 {
		links := make([]appointmentTypeDisciplineLink, len(disciplineIDs))
		for i, disciplineID := range disciplineIDs {
			links[i] = appointmentTypeDisciplineLink{
				AppointmentTypeID: appointmentType.ID,
				DisciplineID:      disciplineID,
			}
		}
		if _, err := tx.NewInsert().Model(&links).Exec(ctx); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// UpdateAppointmentType writes the type row and, when disciplineIDs is not
// nil, replaces its discipline links in the same transaction.
func (r *BookingRepository) UpdateAppointmentType(
	ctx context.Context,
	appointmentType *db.BunAppointmentType,
	disciplineIDs []string,
	replaceDisciplines bool,
) error {
	tx, err := r.alldb.Raw().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.NewUpdate().Model(appointmentType).WherePK().Exec(ctx); err != nil {
		return err
	}
	if replaceDisciplines {
		if _, err := tx.NewDelete().
			TableExpr("booking_appointment_type_disciplines").
			Where("appointment_type_id = ?", appointmentType.ID).
			Exec(ctx); err != nil {
			return err
		}
		if len(disciplineIDs) > 0 {
			links := make([]appointmentTypeDisciplineLink, len(disciplineIDs))
			for i, disciplineID := range disciplineIDs {
				links[i] = appointmentTypeDisciplineLink{
					AppointmentTypeID: appointmentType.ID,
					DisciplineID:      disciplineID,
				}
			}
			if _, err := tx.NewInsert().Model(&links).Exec(ctx); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// BranchProviderRule is one branch's own answer to "who may provide this
// service": the same catalog entry can need different roles at each branch.
type BranchProviderRule struct {
	RequiresProvider bool
	RoleNames        []string
}

// GetBranchProviderRule returns the branch's own provider rule, or nil when
// none is stored. Callers treat a missing rule as fail-closed: a provider is
// required and no role qualifies.
func (r *BookingRepository) GetBranchProviderRule(ctx context.Context, branchID, appointmentTypeID string) (*BranchProviderRule, error) {
	var requires bool
	err := r.alldb.Raw().NewSelect().
		TableExpr("booking_branch_service_providers").
		ColumnExpr("requires_provider").
		Where("branch_id = ? AND appointment_type_id = ?", branchID, appointmentTypeID).
		Scan(ctx, &requires)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	var names []string
	err = r.alldb.Raw().NewSelect().
		TableExpr("booking_branch_service_provider_roles").
		ColumnExpr("role_name").
		Where("branch_id = ? AND appointment_type_id = ?", branchID, appointmentTypeID).
		Order("role_name ASC").
		Scan(ctx, &names)
	if err != nil {
		return nil, err
	}
	return &BranchProviderRule{RequiresProvider: requires, RoleNames: names}, nil
}

// SetBranchProviderRule replaces the branch override in one transaction.
func (r *BookingRepository) SetBranchProviderRule(ctx context.Context, branchID, appointmentTypeID string, requires bool, roleNames []string) error {
	tx, err := r.alldb.Raw().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.NewRaw(
		`INSERT INTO booking_branch_service_providers (branch_id, appointment_type_id, requires_provider)
		 VALUES (?, ?, ?)
		 ON CONFLICT (branch_id, appointment_type_id) DO UPDATE SET requires_provider = EXCLUDED.requires_provider`,
		branchID, appointmentTypeID, requires,
	).Exec(ctx); err != nil {
		return err
	}
	if _, err := tx.NewDelete().
		TableExpr("booking_branch_service_provider_roles").
		Where("branch_id = ? AND appointment_type_id = ?", branchID, appointmentTypeID).
		Exec(ctx); err != nil {
		return err
	}
	if len(roleNames) > 0 {
		links := make([]branchProviderRoleLink, len(roleNames))
		for i, name := range roleNames {
			links[i] = branchProviderRoleLink{BranchID: branchID, AppointmentTypeID: appointmentTypeID, RoleName: name}
		}
		if _, err := tx.NewInsert().Model(&links).Exec(ctx); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type branchProviderRoleLink struct {
	bun.BaseModel     `bun:"table:booking_branch_service_provider_roles"`
	BranchID          string `bun:"branch_id"`
	AppointmentTypeID string `bun:"appointment_type_id"`
	RoleName          string `bun:"role_name"`
}

type appointmentTypeDisciplineLink struct {
	bun.BaseModel     `bun:"table:booking_appointment_type_disciplines"`
	AppointmentTypeID string `bun:"appointment_type_id"`
	DisciplineID      string `bun:"discipline_id"`
}

func (r *BookingRepository) TherapyDisciplineCodeExists(ctx context.Context, code string) (bool, error) {
	var m db.BunTherapyDiscipline
	err := r.alldb.NewSelect(ctx, &m).Where("code = ?", code).Limit(1).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (r *BookingRepository) NextTherapyDisciplineSortOrder(ctx context.Context) (int, error) {
	var maxSortOrder int
	err := r.alldb.Raw().NewSelect().
		TableExpr("booking_disciplines").
		ColumnExpr("COALESCE(MAX(sort_order), 0)").
		Scan(ctx, &maxSortOrder)
	if err != nil {
		return 0, err
	}
	return maxSortOrder + 10, nil
}

func (r *BookingRepository) CreateTherapyDiscipline(ctx context.Context, discipline *db.BunTherapyDiscipline) error {
	_, err := r.alldb.NewInsert(ctx, discipline).Exec(ctx)
	return err
}

func (r *BookingRepository) CreateBranchHours(ctx context.Context, m *db.BunBranchHours) error {
	_, err := r.tenantdb.NewInsert(ctx, m).Exec(ctx)
	return err
}

func (r *BookingRepository) UpdateBranchHours(ctx context.Context, m *db.BunBranchHours) error {
	_, err := r.tenantdb.NewUpdate(ctx, m).Where("id = ?", m.ID).Exec(ctx)
	return err
}

// PractitionerBranch

func (r *BookingRepository) FindPractitionerBranchByID(ctx context.Context, id string) (*db.BunPractitionerBranch, error) {
	var m db.BunPractitionerBranch
	err := r.tenantdb.NewSelect(ctx, &m).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *BookingRepository) FindPractitionerBranchesByBranchAndRole(ctx context.Context, branchID, role string) ([]*db.BunPractitionerBranch, error) {
	var list []*db.BunPractitionerBranch
	query := r.tenantdb.NewSelect(ctx, &list).Where("branch_id = ?", branchID)
	if role != "" {
		query = query.Where("role = ?", role)
	}
	err := query.Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (r *BookingRepository) ListPractitionerBranches(ctx context.Context) ([]*db.BunPractitionerBranch, error) {
	var list []*db.BunPractitionerBranch
	err := r.branchdb.NewSelect(ctx, &list).Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (r *BookingRepository) CreatePractitionerBranch(ctx context.Context, m *db.BunPractitionerBranch) error {
	_, err := r.branchdb.NewInsert(ctx, m).Exec(ctx)
	return err
}

func (r *BookingRepository) DeletePractitionerBranch(ctx context.Context, id string) error {
	_, err := r.branchdb.NewDelete(ctx, (*db.BunPractitionerBranch)(nil)).Where("id = ?", id).Exec(ctx)
	return err
}

// PractitionerAvailability

func (r *BookingRepository) FindPractitionerAvailabilityByID(ctx context.Context, id string) (*db.BunPractitionerAvailability, error) {
	var m db.BunPractitionerAvailability
	err := r.tenantdb.NewSelect(ctx, &m).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *BookingRepository) FindPractitionerAvailabilities(ctx context.Context, branchID, practitionerID string) ([]*db.BunPractitionerAvailability, error) {
	var list []*db.BunPractitionerAvailability
	query := r.tenantdb.NewSelect(ctx, &list)
	if branchID != "" {
		// This requires a join with booking_practitioner_branches to filter by branch
		query = query.Where("practitioner_id IN (SELECT practitioner_id FROM booking_practitioner_branches WHERE branch_id = ?)", branchID)
	}
	if practitionerID != "" {
		query = query.Where("practitioner_id = ?", practitionerID)
	}
	err := query.Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (r *BookingRepository) CreatePractitionerAvailability(ctx context.Context, m *db.BunPractitionerAvailability) error {
	_, err := r.branchdb.NewInsert(ctx, m).Exec(ctx)
	return err
}

func (r *BookingRepository) DeletePractitionerAvailability(ctx context.Context, id string) error {
	_, err := r.branchdb.NewDelete(ctx, (*db.BunPractitionerAvailability)(nil)).Where("id = ?", id).Exec(ctx)
	return err
}

// Schedule Template

func (r *BookingRepository) FindScheduleTemplateByID(ctx context.Context, id string) (*db.BunScheduleTemplate, error) {
	var m db.BunScheduleTemplate
	err := r.tenantdb.NewSelect(ctx, &m).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *BookingRepository) FindScheduleTemplatesByBranch(ctx context.Context, branchID string) ([]*db.BunScheduleTemplate, error) {
	var list []*db.BunScheduleTemplate
	err := r.tenantdb.NewSelect(ctx, &list).Where("branch_id = ?", branchID).Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (r *BookingRepository) FindScheduleTemplatesByPractitioner(ctx context.Context, practitionerID string) ([]*db.BunScheduleTemplate, error) {
	var list []*db.BunScheduleTemplate
	err := r.tenantdb.NewSelect(ctx, &list).Where("practitioner_id = ?", practitionerID).Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (r *BookingRepository) CreateScheduleTemplate(ctx context.Context, m *db.BunScheduleTemplate) error {
	_, err := r.branchdb.NewInsert(ctx, m).Exec(ctx)
	return err
}

func (r *BookingRepository) UpdateScheduleTemplate(ctx context.Context, m *db.BunScheduleTemplate) error {
	_, err := r.branchdb.NewUpdate(ctx, m).Where("id = ?", m.ID).Exec(ctx)
	return err
}

func (r *BookingRepository) DeleteScheduleTemplate(ctx context.Context, id string) error {
	_, err := r.branchdb.NewDelete(ctx, (*db.BunScheduleTemplate)(nil)).Where("id = ?", id).Exec(ctx)
	return err
}

// Appointment Slots

func (r *BookingRepository) FindAppointmentSlotByID(ctx context.Context, id string) (*db.BunAppointmentSlot, error) {
	var m db.BunAppointmentSlot
	err := r.tenantdb.NewSelect(ctx, &m).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *BookingRepository) FindAppointmentSlots(ctx context.Context, branchID, practitionerID, date string, status string) ([]*db.BunAppointmentSlot, error) {
	var list []*db.BunAppointmentSlot
	query := r.tenantdb.NewSelect(ctx, &list)
	if branchID != "" {
		query = query.Where("branch_id = ?", branchID)
	}
	if practitionerID != "" {
		query = query.Where("practitioner_id = ?", practitionerID)
	}
	if date != "" {
		query = query.Where("DATE(slot_date) = ?", date)
	}
	if status != "" {
		query = query.Where("status = ?", status)
	}
	err := query.Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (r *BookingRepository) CreateAppointmentSlots(ctx context.Context, slots []*db.BunAppointmentSlot) error {
	_, err := r.branchdb.NewInsert(ctx, slots).Exec(ctx)
	return err
}

func (r *BookingRepository) UpdateSlotStatus(ctx context.Context, id string, status string) error {
	now := time.Now().UTC()
	_, err := r.branchdb.NewUpdate(ctx, (*db.BunAppointmentSlot)(nil)).
		Set("status = ?", status).
		Set("updated_at = ?", now).
		Where("id = ?", id).
		Exec(ctx)
	return err
}

// Appointments

func (r *BookingRepository) FindAppointmentByID(ctx context.Context, id string) (*db.BunAppointment, error) {
	var m db.BunAppointment
	err := r.tenantdb.NewSelect(ctx, &m).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *BookingRepository) FindAppointments(ctx context.Context, branchID, patientID, practitionerID, status, scheduledStart, scheduledEnd string) ([]*db.BunAppointment, error) {
	var list []*db.BunAppointment
	query := r.tenantdb.NewSelect(ctx, &list)
	if branchID != "" {
		query = query.Where("branch_id = ?", branchID)
	}
	if patientID != "" {
		query = query.Where("patient_id = ?", patientID)
	}
	if practitionerID != "" {
		query = query.Where("practitioner_id = ?", practitionerID)
	}
	if status != "" {
		query = query.Where("status = ?", status)
	}
	if scheduledStart != "" {
		query = query.Where("start_at >= ?", scheduledStart)
	}
	if scheduledEnd != "" {
		query = query.Where("end_at <= ?", scheduledEnd)
	}
	err := query.Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (r *BookingRepository) CreateAppointment(ctx context.Context, m *db.BunAppointment) error {
	_, err := r.branchdb.NewInsert(ctx, m).Exec(ctx)
	return err
}

func (r *BookingRepository) UpdateAppointment(ctx context.Context, m *db.BunAppointment) error {
	_, err := r.branchdb.NewUpdate(ctx, m).Where("id = ?", m.ID).Exec(ctx)
	return err
}

func (r *BookingRepository) CancelAppointment(ctx context.Context, id string) error {
	now := time.Now().UTC()
	_, err := r.branchdb.NewUpdate(ctx, (*db.BunAppointment)(nil)).
		Set("status = ?", "CANCELLED").
		Set("updated_at = ?", now).
		Where("id = ?", id).
		Exec(ctx)
	return err
}

// Schedule Exceptions

func (r *BookingRepository) FindScheduleExceptionByID(ctx context.Context, id string) (*db.BunScheduleException, error) {
	var m db.BunScheduleException
	err := r.tenantdb.NewSelect(ctx, &m).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *BookingRepository) FindScheduleExceptions(ctx context.Context, branchID string) ([]*db.BunScheduleException, error) {
	var list []*db.BunScheduleException
	err := r.tenantdb.NewSelect(ctx, &list).Where("branch_id = ?", branchID).Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (r *BookingRepository) CreateScheduleException(ctx context.Context, m *db.BunScheduleException) error {
	_, err := r.branchdb.NewInsert(ctx, m).Exec(ctx)
	return err
}

func (r *BookingRepository) DeleteScheduleException(ctx context.Context, id string) error {
	_, err := r.branchdb.NewDelete(ctx, (*db.BunScheduleException)(nil)).Where("id = ?", id).Exec(ctx)
	return err
}

// PractitionerBranch missing methods

func (r *BookingRepository) FindPractitionerBranchesByBranch(ctx context.Context, branchID string) ([]*db.BunPractitionerBranch, error) {
	var list []*db.BunPractitionerBranch
	err := r.tenantdb.NewSelect(ctx, &list).Where("branch_id = ?", branchID).Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (r *BookingRepository) UpdatePractitionerBranch(ctx context.Context, m *db.BunPractitionerBranch) error {
	_, err := r.tenantdb.NewUpdate(ctx, m).Where("id = ?", m.ID).Exec(ctx)
	return err
}

// PractitionerAvailability missing methods

func (r *BookingRepository) FindPractitionerAvailabilitiesByBranch(ctx context.Context, branchID string) ([]*db.BunPractitionerAvailability, error) {
	var list []*db.BunPractitionerAvailability
	err := r.tenantdb.NewSelect(ctx, &list).
		Where("practitioner_id IN (SELECT practitioner_id FROM booking_practitioner_branches WHERE branch_id = ?)", branchID).
		Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (r *BookingRepository) FindPractitionerAvailabilitiesByPractitioner(ctx context.Context, practitionerID string) ([]*db.BunPractitionerAvailability, error) {
	var list []*db.BunPractitionerAvailability
	err := r.tenantdb.NewSelect(ctx, &list).Where("practitioner_id = ?", practitionerID).Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (r *BookingRepository) ListPractitionerAvailabilities(ctx context.Context) ([]*db.BunPractitionerAvailability, error) {
	var list []*db.BunPractitionerAvailability
	err := r.branchdb.NewSelect(ctx, &list).Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (r *BookingRepository) FindPractitionerSpecialHoursByBranch(ctx context.Context, branchID string) ([]*db.BunPractitionerSpecialHours, error) {
	var list []*db.BunPractitionerSpecialHours
	err := r.tenantdb.NewSelect(ctx, &list).
		Where("practitioner_id IN (SELECT practitioner_id FROM booking_practitioner_branches WHERE branch_id = ?)", branchID).
		Where("is_active = true").
		Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (r *BookingRepository) UpdatePractitionerAvailability(ctx context.Context, m *db.BunPractitionerAvailability) error {
	_, err := r.tenantdb.NewUpdate(ctx, m).Where("id = ?", m.ID).Exec(ctx)
	return err
}

// Schedule Template missing methods

func (r *BookingRepository) ListScheduleTemplates(ctx context.Context) ([]*db.BunScheduleTemplate, error) {
	var list []*db.BunScheduleTemplate
	err := r.branchdb.NewSelect(ctx, &list).Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

// Appointment Slots missing methods

func (r *BookingRepository) FindAppointmentSlotsByFilter(ctx context.Context, branchID, practitionerID, slotDate, status *string) ([]*db.BunAppointmentSlot, error) {
	var list []*db.BunAppointmentSlot
	query := r.tenantdb.NewSelect(ctx, &list)
	if branchID != nil && *branchID != "" {
		query = query.Where("branch_id = ?", *branchID)
	}
	if practitionerID != nil && *practitionerID != "" {
		query = query.Where("practitioner_id = ?", *practitionerID)
	}
	if slotDate != nil && *slotDate != "" {
		query = query.Where("DATE(slot_date) = ?", *slotDate)
	}
	if status != nil && *status != "" {
		query = query.Where("status = ?", *status)
	}
	err := query.Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (r *BookingRepository) CreateAppointmentSlot(ctx context.Context, m *db.BunAppointmentSlot) error {
	_, err := r.branchdb.NewInsert(ctx, m).Exec(ctx)
	return err
}

func (r *BookingRepository) UpdateAppointmentSlot(ctx context.Context, m *db.BunAppointmentSlot) error {
	_, err := r.tenantdb.NewUpdate(ctx, m).Where("id = ?", m.ID).Exec(ctx)
	return err
}

// Appointments missing methods

func (r *BookingRepository) FindAppointmentsByFilter(ctx context.Context, branchID, patientID, practitionerID, status, scheduledStart, scheduledEnd *string) ([]*db.BunAppointment, error) {
	var list []*db.BunAppointment
	query := r.branchdb.NewSelect(ctx, &list)
	if patientID != nil && *patientID != "" {
		query = query.Where("patient_id = ?", *patientID)
	}
	if practitionerID != nil && *practitionerID != "" {
		query = query.Where("practitioner_id = ?", *practitionerID)
	}
	if status != nil && *status != "" {
		query = query.Where("status = ?", *status)
	}
	if scheduledStart != nil && *scheduledStart != "" {
		query = query.Where("start_at >= ?", *scheduledStart)
	}
	if scheduledEnd != nil && *scheduledEnd != "" {
		query = query.Where("end_at <= ?", *scheduledEnd)
	}
	err := query.Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

// Branch slot settings + rooms

func (r *BookingRepository) GetBranchSlotSettings(ctx context.Context, branchID string) (*db.BunBranchSlotSettings, error) {
	var m db.BunBranchSlotSettings
	err := r.tenantdb.NewSelect(ctx, &m).Where("branch_id = ?", branchID).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *BookingRepository) UpsertBranchSlotSettings(ctx context.Context, m *db.BunBranchSlotSettings) error {
	_, err := r.tenantdb.NewInsert(ctx, m).
		On("CONFLICT (branch_id) DO UPDATE").
		Set("slot_mode = EXCLUDED.slot_mode").
		Set("slot_capacity = EXCLUDED.slot_capacity").
		Set("updated_at = NOW()").
		Exec(ctx)
	return err
}

func (r *BookingRepository) ListRoomsByBranch(ctx context.Context, branchID string) ([]*db.BunBranchRoom, error) {
	var list []*db.BunBranchRoom
	err := r.tenantdb.NewSelect(ctx, &list).Where("branch_id = ? AND is_active = true", branchID).Order("name ASC").Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (r *BookingRepository) GetRoomByID(ctx context.Context, id string) (*db.BunBranchRoom, error) {
	var m db.BunBranchRoom
	err := r.tenantdb.NewSelect(ctx, &m).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *BookingRepository) CreateRoom(ctx context.Context, m *db.BunBranchRoom, appointmentTypeIDs []string) error {
	if _, err := r.tenantdb.NewInsert(ctx, m).Exec(ctx); err != nil {
		return err
	}
	for _, atID := range appointmentTypeIDs {
		if _, err := r.tenantdb.Raw().NewRaw("INSERT INTO booking_room_appointment_types (room_id, appointment_type_id) VALUES (?, ?) ON CONFLICT DO NOTHING", m.ID, atID).Exec(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (r *BookingRepository) UpdateRoom(ctx context.Context, m *db.BunBranchRoom, appointmentTypeIDs []string) error {
	if _, err := r.tenantdb.NewUpdate(ctx, m).Where("id = ?", m.ID).Exec(ctx); err != nil {
		return err
	}
	if _, err := r.tenantdb.Raw().NewRaw("DELETE FROM booking_room_appointment_types WHERE room_id = ?", m.ID).Exec(ctx); err != nil {
		return err
	}
	for _, atID := range appointmentTypeIDs {
		if _, err := r.tenantdb.Raw().NewRaw("INSERT INTO booking_room_appointment_types (room_id, appointment_type_id) VALUES (?, ?) ON CONFLICT DO NOTHING", m.ID, atID).Exec(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (r *BookingRepository) DeleteRoom(ctx context.Context, id string) error {
	_, err := r.tenantdb.NewDelete(ctx, (*db.BunBranchRoom)(nil)).Where("id = ?", id).Exec(ctx)
	return err
}

func (r *BookingRepository) GetRoomAppointmentTypeIDs(ctx context.Context, roomID string) ([]string, error) {
	var rows []struct {
		AppointmentTypeID string `bun:"appointment_type_id"`
	}
	err := r.tenantdb.Raw().NewRaw("SELECT appointment_type_id FROM booking_room_appointment_types WHERE room_id = ?", roomID).Scan(ctx, &rows)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.AppointmentTypeID)
	}
	return ids, nil
}

func (r *BookingRepository) ListUpcomingAppointmentsByBranch(ctx context.Context, branchID string) ([]*db.BunAppointment, error) {
	var list []*db.BunAppointment
	err := r.tenantdb.NewSelect(ctx, &list).Where("branch_id = ? AND start_at > NOW() AND status NOT IN ('CANCELLED','RESCHEDULED')", branchID).Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (r *BookingRepository) CountOverlappingAppointments(ctx context.Context, branchID string, roomID *string, startAt, endAt time.Time, excludeID *string) (int, error) {
	q := r.tenantdb.NewSelect(ctx, (*db.BunAppointment)(nil)).
		Where("branch_id = ? AND status NOT IN ('CANCELLED','RESCHEDULED') AND NOT (end_at <= ? OR start_at >= ?)", branchID, startAt, endAt)
	if roomID != nil && *roomID != "" {
		q = q.Where("room_id = ?", *roomID)
	}
	if excludeID != nil && *excludeID != "" {
		q = q.Where("id <> ?", *excludeID)
	}
	return q.Count(ctx)
}

// Schedule Exceptions missing methods

func (r *BookingRepository) FindScheduleExceptionsByBranch(ctx context.Context, branchID string) ([]*db.BunScheduleException, error) {
	var list []*db.BunScheduleException
	err := r.tenantdb.NewSelect(ctx, &list).Where("branch_id = ?", branchID).Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (r *BookingRepository) FindScheduleExceptionsByPractitioner(ctx context.Context, practitionerID string) ([]*db.BunScheduleException, error) {
	var list []*db.BunScheduleException
	err := r.tenantdb.NewSelect(ctx, &list).Where("practitioner_id = ?", practitionerID).Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (r *BookingRepository) ListScheduleExceptions(ctx context.Context) ([]*db.BunScheduleException, error) {
	var list []*db.BunScheduleException
	err := r.branchdb.NewSelect(ctx, &list).Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (r *BookingRepository) UpdateScheduleException(ctx context.Context, m *db.BunScheduleException) error {
	_, err := r.tenantdb.NewUpdate(ctx, m).Where("id = ?", m.ID).Exec(ctx)
	return err
}

// Appointment Goals

func (r *BookingRepository) FindAppointmentGoalByID(ctx context.Context, id string) (*db.BunAppointmentGoal, error) {
	var m db.BunAppointmentGoal
	err := r.branchdb.NewSelect(ctx, &m).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *BookingRepository) FindAppointmentGoals(ctx context.Context, appointmentID string) ([]*db.BunAppointmentGoal, error) {
	var list []*db.BunAppointmentGoal
	err := r.branchdb.NewSelect(ctx, &list).
		Where("appointment_id = ? AND is_active = true", appointmentID).
		Order("created_at ASC").
		Scan(ctx)
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (r *BookingRepository) CreateAppointmentGoal(ctx context.Context, m *db.BunAppointmentGoal) error {
	_, err := r.branchdb.NewInsert(ctx, m).Exec(ctx)
	return err
}

func (r *BookingRepository) CreateAppointmentGoals(ctx context.Context, list []*db.BunAppointmentGoal) error {
	_, err := r.branchdb.NewInsert(ctx, &list).Exec(ctx)
	return err
}

func (r *BookingRepository) UpdateAppointmentGoal(ctx context.Context, m *db.BunAppointmentGoal) error {
	_, err := r.branchdb.NewUpdate(ctx, m).Where("id = ?", m.ID).Exec(ctx)
	return err
}

func (r *BookingRepository) RemoveAppointmentGoals(ctx context.Context, appointmentID string) error {
	_, err := r.branchdb.NewUpdate(ctx, (*db.BunAppointmentGoal)(nil)).
		Where("appointment_id = ?", appointmentID).
		Set("is_active = ?", false).
		Set("updated_at = ?", time.Now().UTC()).
		Exec(ctx)
	return err
}

func (r *BookingRepository) RemoveAppointmentGoal(ctx context.Context, id string) error {
	_, err := r.branchdb.NewUpdate(ctx, (*db.BunAppointmentGoal)(nil)).
		Where("id = ?", id).
		Set("is_active = ?", false).
		Set("updated_at = ?", time.Now().UTC()).
		Exec(ctx)
	return err
}

// SOAP Notes

func (r *BookingRepository) FindSoapNoteByAppointment(ctx context.Context, appointmentID string) (*db.BunSoapNote, error) {
	var m db.BunSoapNote
	err := r.branchdb.NewSelect(ctx, &m).Where("appointment_id = ?", appointmentID).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *BookingRepository) CreateSoapNote(ctx context.Context, m *db.BunSoapNote) error {
	_, err := r.branchdb.NewInsert(ctx, m).Exec(ctx)
	return err
}

func (r *BookingRepository) FindSoapNoteByID(ctx context.Context, id string) (*db.BunSoapNote, error) {
	var m db.BunSoapNote
	err := r.branchdb.NewSelect(ctx, &m).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *BookingRepository) UpdateSoapNote(ctx context.Context, m *db.BunSoapNote) error {
	_, err := r.branchdb.NewUpdate(ctx, m).Where("id = ?", m.ID).Exec(ctx)
	return err
}
