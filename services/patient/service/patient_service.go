package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/clinicmanager/services/patient/db"
	"github.com/clinicmanager/services/patient/graph/model"
	"github.com/clinicmanager/services/patient/repository"
	"github.com/clinicmanager/shared/cache"
	sharedCtx "github.com/clinicmanager/shared/context"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// allowedGenders mirrors the patients.gender CHECK constraint.
var allowedGenders = map[string]bool{
	"MALE": true, "FEMALE": true, "OTHERS": true, "UNKNOWN": true,
}

var genderAliases = map[string]string{
	"M": "MALE", "F": "FEMALE", "O": "OTHERS", "OTHER": "OTHERS", "U": "UNKNOWN",
}

// normalizeGender accepts common casings ("male", "M") and returns the
// canonical uppercase value, or an error naming the allowed set.
func normalizeGender(raw string) (string, error) {
	v := strings.ToUpper(strings.TrimSpace(raw))
	if canon, ok := genderAliases[v]; ok {
		v = canon
	}
	if !allowedGenders[v] {
		return "", fmt.Errorf("gender must be one of MALE, FEMALE, OTHERS, UNKNOWN")
	}
	return v, nil
}

type PatientService struct {
	PatientRepository *repository.PatientRepository
	Cache             *redis.Client
}

func NewPatientService(patientRepository *repository.PatientRepository, cacheClient *redis.Client) *PatientService {
	return &PatientService{PatientRepository: patientRepository, Cache: cacheClient}
}

func (s *PatientService) cacheGet(ctx context.Context, key string, dest interface{}) (bool, error) {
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

func (s *PatientService) cacheSet(ctx context.Context, key string, val interface{}) error {
	if s.Cache == nil {
		return nil
	}
	data, err := json.Marshal(val)
	if err != nil {
		return err
	}
	return s.Cache.Set(ctx, key, data, cache.DefaultTTL).Err()
}

func (s *PatientService) cacheDel(ctx context.Context, keys ...string) {
	if s.Cache == nil {
		return
	}
	s.Cache.Del(ctx, keys...)
}

func (s *PatientService) GetPatientByID(ctx context.Context, id string) (*db.BunPatients, error) {
	ck := cache.Key("patient", "patient", id)
	var cached db.BunPatients
	if ok, _ := s.cacheGet(ctx, ck, &cached); ok {
		return &cached, nil
	}
	m, err := s.PatientRepository.FindPatientByID(ctx, id)
	if err != nil || m == nil {
		return m, err
	}
	s.cacheSet(ctx, ck, m)
	return m, nil
}

func (s *PatientService) GetPatientsByIDs(ctx context.Context, ids []string) ([]*db.BunPatients, error) {
	return s.PatientRepository.GetPatientsByIDs(ctx, ids)
}

func (s *PatientService) CreatePatient(ctx context.Context, input model.PatientInput) (*db.BunPatients, error) {
	dob, err := time.Parse("2006-01-02", input.DateOfBirth)
	if err != nil {
		return nil, err
	}

	tctx := sharedCtx.FromContext(ctx)

	gender, err := normalizeGender(input.Gender)
	if err != nil {
		return nil, err
	}

	height, err := canonicalMeasurement(input.Height, "height")
	if err != nil {
		return nil, err
	}
	weight, err := canonicalMeasurement(input.Weight, "weight")
	if err != nil {
		return nil, err
	}

	patient := &db.BunPatients{
		ID:          uuid.NewString(),
		TenantID:    tctx.TenantID,
		BranchID:    tctx.BranchID,
		FirstName:   input.FirstName,
		LastName:    input.LastName,
		DateOfBirth: dob,
		Gender:      gender,
		Notes:       input.Notes,
		Height:      height,
		Weight:      weight,
		IsActive:    true,
	}

	if err := s.PatientRepository.CreatePatient(ctx, patient); err != nil {
		return nil, err
	}

	s.cacheDel(ctx, cache.Key("patient", "patient", patient.ID))
	return patient, nil
}

func (s *PatientService) UpdatePatient(ctx context.Context, id string, input model.PatientUpdateInput) (*db.BunPatients, error) {
	existing, err := s.PatientRepository.GetPatient(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, nil
	}

	if input.FirstName != nil {
		existing.FirstName = *input.FirstName
	}
	if input.LastName != nil {
		existing.LastName = *input.LastName
	}
	if input.DateOfBirth != nil {
		dob, err := time.Parse("2006-01-02", *input.DateOfBirth)
		if err != nil {
			return nil, err
		}
		existing.DateOfBirth = dob
	}
	if input.Gender != nil {
		gender, err := normalizeGender(*input.Gender)
		if err != nil {
			return nil, err
		}
		existing.Gender = gender
	}
	if input.Notes != nil {
		existing.Notes = input.Notes
	}
	if input.Height != nil {
		height, err := canonicalMeasurement(input.Height, "height")
		if err != nil {
			return nil, err
		}
		existing.Height = height
	}
	if input.Weight != nil {
		weight, err := canonicalMeasurement(input.Weight, "weight")
		if err != nil {
			return nil, err
		}
		existing.Weight = weight
	}

	if err := s.PatientRepository.UpdatePatient(ctx, existing); err != nil {
		return nil, err
	}
	// Saving height or weight here also records a vitals entry, so the history
	// and the profile never drift apart. Both sides are metric, so switching
	// the profile's display unit never adds a duplicate reading.
	if next := ptrValue(existing.Height); next != "" {
		value, unit, err := splitVitalValue(next, "height")
		if err != nil {
			return nil, err
		}
		if err := s.recordVitalIfChanged(ctx, existing, "height", value, unit); err != nil {
			return nil, err
		}
	}
	if next := ptrValue(existing.Weight); next != "" {
		value, unit, err := splitVitalValue(next, "weight")
		if err != nil {
			return nil, err
		}
		if err := s.recordVitalIfChanged(ctx, existing, "weight", value, unit); err != nil {
			return nil, err
		}
	}

	s.cacheDel(ctx, cache.Key("patient", "patient", id))
	return existing, nil
}

func (s *PatientService) GetPatientAddress(ctx context.Context, patientID string) (*db.BunPatientAddress, error) {
	return s.PatientRepository.FindPatientAddress(ctx, patientID)
}

func (s *PatientService) CreatePatientAddress(ctx context.Context, patientID string, input model.PatientAddressInput) (*db.BunPatientAddress, error) {
	address := &db.BunPatientAddress{
		ID:        uuid.NewString(),
		PatientID: patientID,
		Address:   input.Address,
		Baranggay: valueOrDefault(input.Baranggay, ""),
		City:      input.City,
		State:     input.State,
		ZipCode:   input.ZipCode,
		Country:   valueOrDefault(input.Country, "Philippines"),
	}
	if err := s.PatientRepository.CreatePatientAddress(ctx, address); err != nil {
		return nil, err
	}
	s.cacheDel(ctx, cache.Key("patient", "patient", patientID))
	return address, nil
}

func (s *PatientService) UpdatePatientAddress(ctx context.Context, id string, input model.PatientAddressInput) (*db.BunPatientAddress, error) {
	address, err := s.PatientRepository.FindPatientAddressByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if address == nil {
		return nil, nil
	}
	address.Address = input.Address
	address.Baranggay = valueOrDefault(input.Baranggay, "")
	address.City = input.City
	address.State = input.State
	address.ZipCode = input.ZipCode
	address.Country = valueOrDefault(input.Country, "Philippines")
	if err := s.PatientRepository.UpdatePatientAddress(ctx, address); err != nil {
		return nil, err
	}
	s.cacheDel(ctx, cache.Key("patient", "patient", address.PatientID))
	return address, nil
}

func valueOrDefault(value *string, fallback string) string {
	if value == nil {
		return fallback
	}
	return *value
}

func (s *PatientService) DeletePatient(ctx context.Context, id string) (*db.BunPatients, error) {
	return s.InactivatePatient(ctx, id)
}

func (s *PatientService) InactivatePatient(ctx context.Context, id string) (*db.BunPatients, error) {
	patient, err := s.PatientRepository.GetPatient(ctx, id)
	if err != nil {
		return nil, err
	}
	if patient == nil {
		return nil, nil
	}

	patient.IsActive = false
	if err := s.PatientRepository.UpdatePatient(ctx, patient); err != nil {
		return nil, err
	}

	s.cacheDel(ctx, cache.Key("patient", "patient", id))
	return patient, nil
}

func (s *PatientService) ReactivatePatient(ctx context.Context, id string) (*db.BunPatients, error) {
	patient, err := s.PatientRepository.GetPatient(ctx, id)
	if err != nil {
		return nil, err
	}
	if patient == nil {
		return nil, nil
	}

	patient.IsActive = true
	if err := s.PatientRepository.UpdatePatient(ctx, patient); err != nil {
		return nil, err
	}

	s.cacheDel(ctx, cache.Key("patient", "patient", id))
	return patient, nil
}

func (s *PatientService) ListPatients(ctx context.Context, filter *model.PatientsFilter) ([]*db.BunPatients, error) {
	return s.PatientRepository.ListPatients(ctx, filter)
}

func (s *PatientService) CountPatients(ctx context.Context) (total int, active int, err error) {
	return s.PatientRepository.CountPatients(ctx)
}

func (s *PatientService) SearchPatientsForMessaging(ctx context.Context, query string, limit int) ([]*db.BunPatients, error) {
	return s.PatientRepository.SearchPatientsForMessaging(ctx, query, limit)
}

func (s *PatientService) GetPatientTags(ctx context.Context, patientID string) ([]*db.BunPatientTags, error) {
	return s.PatientRepository.GetPatientTags(ctx, patientID)
}

func (s *PatientService) GetPatientGuardians(ctx context.Context, patientID string) ([]*db.BunGuardians, error) {
	return s.PatientRepository.GetPatientGuardians(ctx, patientID)
}

func (s *PatientService) GetGuardianPatients(ctx context.Context, guardianID string) ([]*db.BunPatients, error) {
	return s.PatientRepository.FindGuardianPatients(ctx, guardianID)
}

func (s *PatientService) CreateGuardian(ctx context.Context, input model.GuardianInput) (*db.BunGuardians, error) {
	phone := ""
	if input.Phone != nil {
		phone = *input.Phone
	}
	guardian := &db.BunGuardians{
		ID:        uuid.NewString(),
		FirstName: input.FirstName,
		LastName:  input.LastName,
		Gender:    input.Gender,
		Email:     input.Email,
		Phone:     phone,
		Notes:     input.Notes,
		IsActive:  true,
	}

	if err := s.PatientRepository.CreateGuardian(ctx, guardian); err != nil {
		return nil, err
	}

	s.cacheDel(ctx, cache.Key("patient", "guardian", guardian.ID))
	return guardian, nil
}

func (s *PatientService) UpdateGuardian(ctx context.Context, id string, input model.GuardianUpdateInput) (*db.BunGuardians, error) {
	existing, err := s.PatientRepository.FindGuardianByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, nil
	}

	if input.FirstName != nil {
		existing.FirstName = *input.FirstName
	}
	if input.LastName != nil {
		existing.LastName = *input.LastName
	}
	if input.Gender != nil {
		existing.Gender = *input.Gender
	}
	if input.Email != nil {
		existing.Email = input.Email
	}
	if input.Phone != nil {
		existing.Phone = *input.Phone
	}
	if input.Notes != nil {
		existing.Notes = input.Notes
	}
	if input.IsActive != nil {
		existing.IsActive = *input.IsActive
	}
	if input.AddressID != nil {
		existing.AddressID = input.AddressID
	}

	if err := s.PatientRepository.UpdateGuardian(ctx, existing); err != nil {
		return nil, err
	}

	s.cacheDel(ctx, cache.Key("patient", "guardian", id))
	return existing, nil
}

func (s *PatientService) DeleteGuardian(ctx context.Context, id string) (*db.BunGuardians, error) {
	guardian, err := s.PatientRepository.FindGuardianByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if guardian == nil {
		return nil, nil
	}

	guardian.IsActive = false
	if err := s.PatientRepository.UpdateGuardian(ctx, guardian); err != nil {
		return nil, err
	}

	s.cacheDel(ctx, cache.Key("patient", "guardian", id))
	return guardian, nil
}

func (s *PatientService) AddPatientGuardian(ctx context.Context, patientID, guardianID, relationship string) (*model.PatientGuardianRelationship, error) {
	pg := &db.BunPatientGuardians{
		PatientID:    patientID,
		GuardianID:   guardianID,
		Relationship: relationship,
		IsActive:     true,
	}

	if err := s.PatientRepository.AddPatientGuardian(ctx, pg); err != nil {
		return nil, err
	}

	s.cacheDel(ctx,
		cache.Key("patient", "guardian", guardianID),
		cache.Key("patient", "patient", patientID),
	)
	return &model.PatientGuardianRelationship{
		PatientID:    patientID,
		GuardianID:   guardianID,
		Relationship: relationship,
	}, nil
}

func (s *PatientService) UpdatePatientGuardian(ctx context.Context, patientID, guardianID, relationship string) (*model.PatientGuardianRelationship, error) {
	if err := s.PatientRepository.UpdatePatientGuardian(ctx, patientID, guardianID, relationship); err != nil {
		return nil, err
	}

	return &model.PatientGuardianRelationship{
		PatientID:    patientID,
		GuardianID:   guardianID,
		Relationship: relationship,
	}, nil
}

func (s *PatientService) RemovePatientGuardian(ctx context.Context, patientID, guardianID string) (bool, error) {
	if err := s.PatientRepository.RemovePatientGuardian(ctx, patientID, guardianID); err != nil {
		return false, err
	}
	return true, nil
}

func (s *PatientService) ReactivatePatientGuardian(ctx context.Context, patientID, guardianID string) (bool, error) {
	if err := s.PatientRepository.ReactivatePatientGuardian(ctx, patientID, guardianID); err != nil {
		return false, err
	}
	return true, nil
}

func (s *PatientService) GetGuardianByID(ctx context.Context, id string) (*db.BunGuardians, error) {
	ck := cache.Key("patient", "guardian", id)
	var cached db.BunGuardians
	if ok, _ := s.cacheGet(ctx, ck, &cached); ok {
		return &cached, nil
	}
	m, err := s.PatientRepository.FindGuardianByID(ctx, id)
	if err != nil || m == nil {
		return m, err
	}
	s.cacheSet(ctx, ck, m)
	return m, nil
}

func (s *PatientService) GetPatientGoals(ctx context.Context, patientID string) ([]*db.BunGoal, error) {
	return s.PatientRepository.GetPatientGoals(ctx, patientID)
}

func (s *PatientService) GetGoalByID(ctx context.Context, id string) (*db.BunGoal, error) {
	ck := cache.Key("patient", "goal", id)
	var cached db.BunGoal
	if ok, _ := s.cacheGet(ctx, ck, &cached); ok {
		return &cached, nil
	}
	m, err := s.PatientRepository.FindGoalByID(ctx, id)
	if err != nil || m == nil {
		return m, err
	}
	s.cacheSet(ctx, ck, m)
	return m, nil
}

func (s *PatientService) CreateGoal(ctx context.Context, input model.GoalInput) (*db.BunGoal, error) {
	progress := 0
	if input.Progress != nil {
		progress = *input.Progress
	}
	status := "Not Started"
	if input.Status != nil && *input.Status != "" {
		status = *input.Status
	}
	goal := &db.BunGoal{
		ID:        uuid.NewString(),
		PatientID: input.PatientID,
		Goal:      input.Goal,
		Target:    input.Target,
		Progress:  progress,
		Status:    status,
		IsActive:  true,
	}

	if err := s.PatientRepository.CreateGoal(ctx, goal); err != nil {
		return nil, err
	}

	s.cacheDel(ctx, cache.Key("patient", "patient", input.PatientID))
	return goal, nil
}

func (s *PatientService) UpdateGoal(ctx context.Context, id string, input model.GoalUpdateInput) (*db.BunGoal, error) {
	existing, err := s.PatientRepository.FindGoalByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, nil
	}

	if input.Goal != nil {
		existing.Goal = *input.Goal
	}
	if input.Target != nil {
		existing.Target = input.Target
	}
	if input.Progress != nil {
		existing.Progress = *input.Progress
	}
	if input.Status != nil && *input.Status != "" {
		existing.Status = *input.Status
	}

	if err := s.PatientRepository.UpdateGoal(ctx, existing); err != nil {
		return nil, err
	}

	s.cacheDel(ctx, cache.Key("patient", "patient", existing.PatientID))
	return existing, nil
}

func (s *PatientService) DeleteGoal(ctx context.Context, id string) (*db.BunGoal, error) {
	existing, err := s.PatientRepository.FindGoalByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, nil
	}

	if err := s.PatientRepository.DeleteGoal(ctx, id); err != nil {
		return nil, err
	}

	s.cacheDel(ctx, cache.Key("patient", "patient", existing.PatientID))
	return existing, nil
}

// allowedVitalTypes are the vitals the API accepts. New types can be added
// here without a schema change, since the type is stored as data.
var allowedVitalTypes = map[string]bool{
	"height": true, "weight": true, "temperature": true,
	"blood_pressure": true, "pulse": true, "oxygen_saturation": true,
}

// AddPatientVital records one clinical reading and, for height and weight,
// refreshes the patient's latest values so every existing screen agrees.
func (s *PatientService) AddPatientVital(ctx context.Context, patientID, vitalType, value, unit string, recordedAt time.Time) (*db.BunPatientVital, error) {
	vitalType = strings.ToLower(strings.TrimSpace(vitalType))
	if !allowedVitalTypes[vitalType] {
		return nil, fmt.Errorf("unsupported vital type %q", vitalType)
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, fmt.Errorf("value is required")
	}
	patient, err := s.GetPatientByID(ctx, patientID)
	if err != nil {
		return nil, err
	}
	if patient == nil {
		return nil, fmt.Errorf("patient not found")
	}
	if recordedAt.IsZero() {
		recordedAt = time.Now()
	}
	// The API accepts any supported unit; the row itself is always metric.
	value, unit, err = canonicalVital(value, unit)
	if err != nil {
		return nil, err
	}
	vital := &db.BunPatientVital{
		ID:         uuid.NewString(),
		TenantID:   patient.TenantID,
		BranchID:   patient.BranchID,
		PatientID:  patientID,
		Type:       vitalType,
		Value:      value,
		Unit:       unit,
		RecordedAt: recordedAt,
		CreatedAt:  time.Now(),
	}
	if err := s.PatientRepository.CreatePatientVital(ctx, vital); err != nil {
		return nil, err
	}
	latest := strings.TrimSpace(value + " " + unit)
	switch vitalType {
	case "height":
		patient.Height = &latest
	case "weight":
		patient.Weight = &latest
	default:
		return vital, nil
	}
	if err := s.PatientRepository.UpdatePatient(ctx, patient); err != nil {
		return nil, err
	}
	s.cacheDel(ctx, cache.Key("patient", "patient", patientID))
	return vital, nil
}

// ListPatientVitals returns the vital history, newest first.
func (s *PatientService) ListPatientVitals(ctx context.Context, patientID string, limit int) ([]*db.BunPatientVital, error) {
	return s.PatientRepository.ListPatientVitals(ctx, patientID, limit)
}

func ptrValue(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}

var (
	feetInchesPattern = regexp.MustCompile(`^(\d+)\s*'\s*(\d{1,2})\s*"?$`)
	cmPattern         = regexp.MustCompile(`^(\d+(?:\.\d+)?)\s*cm$`)
	weightPattern     = regexp.MustCompile(`^(\d+(?:\.\d+)?)\s*(kg|lb|lbs)$`)
)

const (
	centimetersPerInch = 2.54
	poundsPerKilogram  = 0.45359237
)

// canonicalVital converts a reading into the metric units stored in the
// database. Keeping every row metric means switching the display unit never
// rewrites or duplicates history.
func canonicalVital(value, unit string) (string, string, error) {
	value = strings.TrimSpace(value)
	unit = strings.TrimSpace(unit)
	switch strings.ToLower(unit) {
	case "lb", "lbs":
		n, err := parseMeasurement(value, "weight")
		if err != nil {
			return "", "", err
		}
		return formatMeasurement(n * poundsPerKilogram), "kg", nil
	case "kg":
		return normalizeMeasurement(value, "weight"), "kg", nil
	case "ft'in", "in":
		centimeters, err := heightInCentimeters(value, unit)
		if err != nil {
			return "", "", err
		}
		return formatMeasurement(centimeters), "cm", nil
	case "cm":
		return normalizeMeasurement(value, "height"), "cm", nil
	case "°f", "f", "fahrenheit":
		n, err := parseMeasurement(value, "temperature")
		if err != nil {
			return "", "", err
		}
		return formatMeasurement((n - 32) * 5 / 9), "°C", nil
	case "°c", "c", "celsius":
		return normalizeMeasurement(value, "temperature"), "°C", nil
	}
	return value, unit, nil
}

// splitVitalValue turns a profile measurement ("165 cm", 5'11", "62 lb") into
// the canonical metric value/unit pair stored on a vital row.
func splitVitalValue(raw, kind string) (string, string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", "", nil
	}
	unit := "kg"
	if kind == "height" {
		unit = "cm"
		if m := feetInchesPattern.FindStringSubmatch(trimmed); m != nil {
			trimmed = m[1] + "'" + m[2]
			unit = "ft'in"
		} else if m := cmPattern.FindStringSubmatch(trimmed); m != nil {
			trimmed = m[1]
		}
	} else if m := weightPattern.FindStringSubmatch(trimmed); m != nil {
		trimmed = m[1]
		unit = strings.ToLower(m[2])
	}
	return canonicalVital(trimmed, unit)
}

// canonicalMeasurement normalizes a profile measurement into the metric form
// stored on the patient row ("167.6 lb" becomes "76 kg").
func canonicalMeasurement(raw *string, kind string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	value, unit, err := splitVitalValue(*raw, kind)
	if err != nil {
		return nil, err
	}
	if value == "" {
		empty := ""
		return &empty, nil
	}
	display := vitalDisplay(value, unit)
	return &display, nil
}

// vitalDisplay renders a vital back into the flat form stored on the patient.
func vitalDisplay(value, unit string) string {
	unit = strings.TrimSpace(unit)
	switch {
	case unit == "":
		return value
	case unit == "ft'in":
		return value + "\""
	default:
		return value + " " + unit
	}
}

// parseMeasurement reads a numeric reading, naming the measurement on error.
func parseMeasurement(raw, kind string) (float64, error) {
	n, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil {
		return 0, fmt.Errorf("%s must be a number", kind)
	}
	return n, nil
}

// normalizeMeasurement trims a metric reading into its canonical string form,
// leaving values it cannot parse untouched.
func normalizeMeasurement(raw, kind string) string {
	n, err := parseMeasurement(raw, kind)
	if err != nil {
		return strings.TrimSpace(raw)
	}
	return formatMeasurement(n)
}

// formatMeasurement keeps at most two decimals and drops trailing zeros.
func formatMeasurement(n float64) string {
	return strconv.FormatFloat(math.Round(n*100)/100, 'f', -1, 64)
}

// heightInCentimeters accepts 5'11, or a bare number when the unit is inches.
func heightInCentimeters(raw, unit string) (float64, error) {
	trimmed := strings.TrimSpace(raw)
	if m := feetInchesPattern.FindStringSubmatch(trimmed); m != nil {
		feet, err := parseMeasurement(m[1], "height")
		if err != nil {
			return 0, err
		}
		inches, err := parseMeasurement(m[2], "height")
		if err != nil {
			return 0, err
		}
		if inches >= 12 {
			return 0, fmt.Errorf("height inches must be between 0 and 11")
		}
		return (feet*12 + inches) * centimetersPerInch, nil
	}
	n, err := parseMeasurement(trimmed, "height")
	if err != nil {
		return 0, err
	}
	if unit == "in" {
		return n * centimetersPerInch, nil
	}
	return n, nil
}

// sameMeasurement reports whether two canonical readings agree. Legacies in
// another unit are compared as text, which simply means they differ.
func sameMeasurement(valueA, unitA, valueB, unitB string) bool {
	if !strings.EqualFold(strings.TrimSpace(unitA), strings.TrimSpace(unitB)) {
		return false
	}
	a, aErr := strconv.ParseFloat(strings.TrimSpace(valueA), 64)
	b, bErr := strconv.ParseFloat(strings.TrimSpace(valueB), 64)
	if aErr == nil && bErr == nil {
		return math.Abs(a-b) <= measurementTolerance(unitA)
	}
	return strings.TrimSpace(valueA) == strings.TrimSpace(valueB)
}

// measurementTolerance is how far apart two readings can be and still count as
// the same one. It covers the rounding a client adds when it converts a stored
// metric value into pounds or feet and inches and back.
func measurementTolerance(unit string) float64 {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "cm":
		return 0.6
	case "kg":
		return 0.06
	case "°c":
		return 0.2
	default:
		return 0.005
	}
}

// recordVitalIfChanged writes a reading unless the newest one of that type
// already carries the same value. Values are metric, so re-saving the same
// measurement in another unit adds nothing.
func (s *PatientService) recordVitalIfChanged(ctx context.Context, patient *db.BunPatients, vitalType, value, unit string) error {
	value, unit, err := canonicalVital(value, unit)
	if err != nil {
		return err
	}
	latest, err := s.PatientRepository.LatestPatientVital(ctx, patient.ID, vitalType)
	if err != nil {
		return err
	}
	if latest != nil && sameMeasurement(latest.Value, latest.Unit, value, unit) {
		return nil
	}
	_, err = s.recordVital(ctx, patient, vitalType, value, unit)
	return err
}

func (s *PatientService) recordVital(ctx context.Context, patient *db.BunPatients, vitalType, value, unit string) (*db.BunPatientVital, error) {
	now := time.Now()
	vital := &db.BunPatientVital{
		ID:         uuid.NewString(),
		TenantID:   patient.TenantID,
		BranchID:   patient.BranchID,
		PatientID:  patient.ID,
		Type:       vitalType,
		Value:      value,
		Unit:       unit,
		RecordedAt: now,
		CreatedAt:  now,
	}
	if userID := sharedCtx.UserIDFromCtx(ctx); userID != "" {
		vital.CreatedBy = &userID
	}
	if err := s.PatientRepository.CreatePatientVital(ctx, vital); err != nil {
		return nil, err
	}
	return vital, nil
}

// UpdatePatientVital corrects a reading's value. The type stays fixed; when the
// edited reading is the newest of its type, the patient's current height or
// weight follows it.
func (s *PatientService) UpdatePatientVital(ctx context.Context, id, value string) (*db.BunPatientVital, error) {
	existing, err := s.PatientRepository.FindPatientVitalByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, fmt.Errorf("vital not found")
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, fmt.Errorf("value is required")
	}
	// Edits arrive in the row's own unit; converting here keeps rows recorded
	// before metric normalisation in line with the rest.
	value, unit, err := canonicalVital(value, existing.Unit)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	existing.Value = value
	existing.Unit = unit
	existing.UpdatedAt = &now
	if userID := sharedCtx.UserIDFromCtx(ctx); userID != "" {
		existing.UpdatedBy = &userID
	}
	if err := s.PatientRepository.UpdatePatientVital(ctx, existing); err != nil {
		return nil, err
	}
	if existing.Type == "height" || existing.Type == "weight" {
		latest, latestErr := s.PatientRepository.LatestPatientVital(ctx, existing.PatientID, existing.Type)
		if latestErr == nil && latest != nil && latest.ID == existing.ID {
			if patient, getErr := s.PatientRepository.GetPatient(ctx, existing.PatientID); getErr == nil && patient != nil {
				display := vitalDisplay(latest.Value, latest.Unit)
				if existing.Type == "height" {
					patient.Height = &display
				} else {
					patient.Weight = &display
				}
				if updateErr := s.PatientRepository.UpdatePatient(ctx, patient); updateErr == nil {
					s.cacheDel(ctx, cache.Key("patient", "patient", existing.PatientID))
				}
			}
		}
	}
	return existing, nil
}
