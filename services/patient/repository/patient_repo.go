package repository

import (
	"context"
	"database/sql"
	"strings"

	"github.com/clinicmanager/services/patient/db"
	"github.com/clinicmanager/services/patient/graph/model"
	shareddb "github.com/clinicmanager/shared/db"
	bun "github.com/uptrace/bun"
)

type PatientRepository struct {
	branchdb *shareddb.ScopedDB
	tenantdb *shareddb.ScopedDB
	alldb    *shareddb.ScopedDB
}

func NewPatientRepository(dbs *shareddb.DBSet) *PatientRepository {
	return &PatientRepository{
		branchdb: dbs.BranchDB,
		tenantdb: dbs.TenantDB,
		alldb:    dbs.AllDB,
	}
}

func (r *PatientRepository) FindPatientByID(ctx context.Context, id string) (*db.BunPatients, error) {
	var patient db.BunPatients
	err := r.branchdb.NewSelect(ctx, &patient).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &patient, nil
}

func (r *PatientRepository) GetPatientsByIDs(ctx context.Context, ids []string) ([]*db.BunPatients, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var patients []*db.BunPatients
	err := r.branchdb.NewSelect(ctx, &patients).Where("id IN (?)", bun.In(ids)).Scan(ctx)
	if err != nil {
		return nil, err
	}
	return patients, nil
}

func (r *PatientRepository) FindPatientsByBranch(ctx context.Context, branchID string) ([]*db.BunPatients, error) {
	var patients []*db.BunPatients
	err := r.tenantdb.NewSelect(ctx, &patients).Where("branch_id = ?", branchID).Scan(ctx)
	if err != nil {
		return nil, err
	}
	return patients, nil
}

func (r *PatientRepository) FindGuardianByID(ctx context.Context, id string) (*db.BunGuardians, error) {
	var guardian db.BunGuardians
	err := r.branchdb.NewSelect(ctx, &guardian).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &guardian, nil
}

func (r *PatientRepository) FindGuardianPatients(ctx context.Context, guardianID string) ([]*db.BunPatients, error) {
	var patients []*db.BunPatients
	err := r.branchdb.NewSelect(ctx, &patients).
		Join("JOIN patient_guardian_links pg ON pg.patient_id = bun_patients.id").
		Where("pg.guardian_id = ?", guardianID).
		Scan(ctx)
	if err != nil {
		return nil, err
	}
	return patients, nil
}

func (r *PatientRepository) SearchPatients(ctx context.Context, queryStr string, limit int) ([]*db.BunPatients, error) {
	var patients []*db.BunPatients
	searchQuery := "%" + strings.ToLower(queryStr) + "%"
	err := r.branchdb.NewSelect(ctx, &patients).
		Where("first_name ILIKE ? OR last_name ILIKE ?", searchQuery, searchQuery).
		Limit(limit).
		Scan(ctx)
	if err != nil {
		return nil, err
	}
	return patients, nil
}

func (r *PatientRepository) CreatePatient(ctx context.Context, patient *db.BunPatients) error {
	_, err := r.branchdb.NewInsert(ctx, patient).Exec(ctx)
	return err
}

func (r *PatientRepository) UpdatePatient(ctx context.Context, patient *db.BunPatients) error {
	_, err := r.branchdb.NewUpdate(ctx, patient).Where("id = ?", patient.ID).Exec(ctx)
	return err
}

func (r *PatientRepository) CreatePatientVital(ctx context.Context, v *db.BunPatientVital) error {
	_, err := r.tenantdb.NewInsert(ctx, v).Exec(ctx)
	return err
}

func (r *PatientRepository) FindPatientVitalByID(ctx context.Context, id string) (*db.BunPatientVital, error) {
	var v db.BunPatientVital
	err := r.tenantdb.NewSelect(ctx, &v).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &v, nil
}

func (r *PatientRepository) UpdatePatientVital(ctx context.Context, v *db.BunPatientVital) error {
	_, err := r.tenantdb.NewUpdate(ctx, v).
		Set("value = ?", v.Value).
		Set("unit = ?", v.Unit).
		Set("updated_at = ?", v.UpdatedAt).
		Set("updated_by = ?", v.UpdatedBy).
		Where("id = ?", v.ID).
		Exec(ctx)
	return err
}

func (r *PatientRepository) LatestPatientVital(ctx context.Context, patientID, vitalType string) (*db.BunPatientVital, error) {
	var v db.BunPatientVital
	err := r.tenantdb.NewSelect(ctx, &v).
		Where("patient_id = ? AND type = ?", patientID, vitalType).
		Order("recorded_at DESC").
		Limit(1).
		Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &v, nil
}

func (r *PatientRepository) ListPatientVitals(ctx context.Context, patientID string, limit int) ([]*db.BunPatientVital, error) {
	var out []*db.BunPatientVital
	q := r.tenantdb.NewSelect(ctx, &out).
		Where("patient_id = ?", patientID).
		Order("recorded_at DESC")
	if limit > 0 {
		q = q.Limit(limit)
	}
	if err := q.Scan(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *PatientRepository) FindPatientAddress(ctx context.Context, patientID string) (*db.BunPatientAddress, error) {
	var address db.BunPatientAddress
	err := r.branchdb.NewSelect(ctx, &address).Where("patient_id = ?", patientID).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &address, nil
}

func (r *PatientRepository) FindPatientAddressByID(ctx context.Context, id string) (*db.BunPatientAddress, error) {
	var address db.BunPatientAddress
	err := r.branchdb.NewSelect(ctx, &address).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &address, nil
}

func (r *PatientRepository) CreatePatientAddress(ctx context.Context, address *db.BunPatientAddress) error {
	_, err := r.branchdb.NewInsert(ctx, address).Exec(ctx)
	return err
}

func (r *PatientRepository) UpdatePatientAddress(ctx context.Context, address *db.BunPatientAddress) error {
	_, err := r.branchdb.NewUpdate(ctx, address).Where("id = ?", address.ID).Exec(ctx)
	return err
}

func (r *PatientRepository) DeletePatient(ctx context.Context, id string) error {
	var patient db.BunPatients
	_, err := r.branchdb.NewDelete(ctx, &patient).Where("id = ?", id).Exec(ctx)
	return err
}

func (r *PatientRepository) ListPatients(ctx context.Context, filter *model.PatientsFilter) ([]*db.BunPatients, error) {
	var patients []*db.BunPatients
	query := r.branchdb.NewSelect(ctx, &patients)

	limit := 10
	offset := 0

	if filter != nil {
		for _, f := range filter.Filter {
			if f != nil && f.Search != nil && *f.Search != "" {
				searchQuery := "%" + *f.Search + "%"
				query = query.Where("first_name ILIKE ? OR last_name ILIKE ?", searchQuery, searchQuery)
			}
		}

		for _, p := range filter.Pagination {
			if p != nil {
				if p.Limit != nil && *p.Limit > 0 {
					limit = *p.Limit
				}
				if p.Offset != nil && *p.Offset >= 0 {
					offset = *p.Offset
				}
			}
		}
	}

	if err := query.Limit(limit).Offset(offset).Scan(ctx); err != nil {
		return nil, err
	}
	return patients, nil
}

// CountPatients returns the branch's patient totals for dashboard KPIs. The
// scoped DB adds tenant and branch filters, so no explicit WHERE is needed.
func (r *PatientRepository) CountPatients(ctx context.Context) (total int, active int, err error) {
	total, err = r.branchdb.NewSelect(ctx, (*db.BunPatients)(nil)).Count(ctx)
	if err != nil {
		return 0, 0, err
	}
	active, err = r.branchdb.NewSelect(ctx, (*db.BunPatients)(nil)).Where("is_active = true").Count(ctx)
	if err != nil {
		return 0, 0, err
	}
	return total, active, nil
}

func (r *PatientRepository) SearchPatientsForMessaging(ctx context.Context, queryStr string, limit int) ([]*db.BunPatients, error) {
	var patients []*db.BunPatients
	searchQuery := "%" + strings.ToLower(queryStr) + "%"
	err := r.tenantdb.NewSelect(ctx, &patients).
		Where("first_name ILIKE ? OR last_name ILIKE ?", searchQuery, searchQuery).
		Limit(limit).
		Scan(ctx)
	if err != nil {
		return nil, err
	}
	return patients, nil
}

func (r *PatientRepository) GetPatient(ctx context.Context, id string) (*db.BunPatients, error) {
	return r.FindPatientByID(ctx, id)
}

func (r *PatientRepository) GetPatientTags(ctx context.Context, patientID string) ([]*db.BunPatientTags, error) {
	var tags []*db.BunPatientTags
	err := r.branchdb.NewSelect(ctx, &tags).Where("patient_id = ?", patientID).Scan(ctx)
	if err != nil {
		return nil, err
	}
	return tags, nil
}

func (r *PatientRepository) GetPatientGuardians(ctx context.Context, patientID string) ([]*db.BunGuardians, error) {
	var guardians []*db.BunGuardians
	err := r.branchdb.NewSelect(ctx, &guardians).
		Join("JOIN patient_guardian_links pg ON pg.guardian_id = bun_guardians.id").
		Where("pg.patient_id = ? AND pg.is_active = true", patientID).
		Scan(ctx)
	if err != nil {
		return nil, err
	}
	return guardians, nil
}

func (r *PatientRepository) CreateGuardian(ctx context.Context, guardian *db.BunGuardians) error {
	_, err := r.branchdb.NewInsert(ctx, guardian).Exec(ctx)
	return err
}

func (r *PatientRepository) UpdateGuardian(ctx context.Context, guardian *db.BunGuardians) error {
	_, err := r.branchdb.NewUpdate(ctx, guardian).Where("id = ?", guardian.ID).Exec(ctx)
	return err
}

func (r *PatientRepository) AddPatientGuardian(ctx context.Context, pg *db.BunPatientGuardians) error {
	_, err := r.branchdb.NewInsert(ctx, pg).Exec(ctx)
	return err
}

func (r *PatientRepository) UpdatePatientGuardian(ctx context.Context, patientID, guardianID, relationship string) error {
	_, err := r.branchdb.NewUpdate(ctx, (*db.BunPatientGuardians)(nil)).
		Where("patient_id = ?", patientID).
		Where("guardian_id = ?", guardianID).
		Set("relationship = ?", relationship).
		Exec(ctx)
	return err
}

func (r *PatientRepository) RemovePatientGuardian(ctx context.Context, patientID, guardianID string) error {
	_, err := r.branchdb.NewUpdate(ctx, (*db.BunPatientGuardians)(nil)).
		Where("patient_id = ?", patientID).
		Where("guardian_id = ?", guardianID).
		Set("is_active = ?", false).
		Exec(ctx)
	return err
}

func (r *PatientRepository) ReactivatePatientGuardian(ctx context.Context, patientID, guardianID string) error {
	_, err := r.branchdb.NewUpdate(ctx, (*db.BunPatientGuardians)(nil)).
		Where("patient_id = ?", patientID).
		Where("guardian_id = ?", guardianID).
		Set("is_active = ?", true).
		Exec(ctx)
	return err
}

func (r *PatientRepository) FindGoalByID(ctx context.Context, id string) (*db.BunGoal, error) {
	var goal db.BunGoal
	err := r.branchdb.NewSelect(ctx, &goal).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &goal, nil
}

func (r *PatientRepository) GetPatientGoals(ctx context.Context, patientID string) ([]*db.BunGoal, error) {
	var goals []*db.BunGoal
	err := r.branchdb.NewSelect(ctx, &goals).
		Where("patient_id = ? AND is_active = true", patientID).
		Order("created_at ASC").
		Scan(ctx)
	if err != nil {
		return nil, err
	}
	return goals, nil
}

func (r *PatientRepository) CreateGoal(ctx context.Context, goal *db.BunGoal) error {
	_, err := r.branchdb.NewInsert(ctx, goal).Exec(ctx)
	return err
}

func (r *PatientRepository) UpdateGoal(ctx context.Context, goal *db.BunGoal) error {
	_, err := r.branchdb.NewUpdate(ctx, goal).Where("id = ?", goal.ID).Exec(ctx)
	return err
}

func (r *PatientRepository) DeleteGoal(ctx context.Context, id string) error {
	_, err := r.branchdb.NewUpdate(ctx, (*db.BunGoal)(nil)).
		Where("id = ?", id).
		Set("is_active = ?", false).
		Exec(ctx)
	return err
}
