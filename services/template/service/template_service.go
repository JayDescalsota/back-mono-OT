package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/clinicmanager/services/template/db"
	"github.com/clinicmanager/services/template/model"
	"github.com/clinicmanager/services/template/repository"
	sharedctx "github.com/clinicmanager/shared/context"
	"github.com/google/uuid"
)

type AuthorizeFunc func(ctx context.Context, action string) error
type MembershipFunc func(ctx context.Context) error

// ServiceScopeFunc verifies that the appointment type / discipline a template
// is attached to is an active part of the shared service catalog.
type ServiceScopeFunc func(ctx context.Context, appointmentTypeID string, disciplineID *string) error

// PatientContext is the patient information conditions can read.
type PatientContext struct {
	Sex string
	Age *int
}

// PatientContextFunc resolves the patient behind a form context. Returning
// (nil, nil) means the patient data is unavailable.
type PatientContextFunc func(ctx context.Context, contextType, contextID string) (*PatientContext, error)

type TemplateService struct {
	repo       repository.TemplateRepository
	authorize  AuthorizeFunc
	membership MembershipFunc
	// ValidateService is optional so older callers/tests keep working.
	ValidateService ServiceScopeFunc
	// PatientContext is optional; without it patient conditions never match.
	PatientContext PatientContextFunc
}

func NewTemplateService(repo repository.TemplateRepository, authorize AuthorizeFunc, membership MembershipFunc) *TemplateService {
	return &TemplateService{repo: repo, authorize: authorize, membership: membership}
}

type componentSchema struct {
	ID        string            `json:"id"`
	Key       string            `json:"key"`
	Type      string            `json:"type"`
	Label     string            `json:"label"`
	HelpText  string            `json:"helpText"`
	Width     int               `json:"width"`
	IsBoolean bool              `json:"isBoolean"`
	Required  bool              `json:"required"`
	Options   []componentOption `json:"options"`
	// DefaultValue pre-fills a new form; validated like a submitted answer.
	DefaultValue json.RawMessage `json:"defaultValue"`
	// Condition is the current shape; RequiredWhen keeps older drafts readable.
	Condition    *requiredWhen    `json:"condition"`
	RequiredWhen *requiredWhen    `json:"requiredWhen"`
	Validation   *validationRules `json:"validation"`
}

type componentOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

func (c componentSchema) dependencyCondition() *requiredWhen {
	if c.Condition != nil {
		return c.Condition
	}
	return c.RequiredWhen
}

type conditionRule struct {
	FieldID      string          `json:"fieldId"`
	Source       string          `json:"source"`
	PatientField string          `json:"patientField"`
	Operator     string          `json:"operator"`
	Value        json.RawMessage `json:"value"`
}

type requiredWhen struct {
	// FieldID and FieldIDs keep templates built before condition rules readable.
	FieldID  string          `json:"fieldId"`
	FieldIDs []string        `json:"fieldIds"`
	Rules    []conditionRule `json:"rules"`
	Operator string          `json:"operator"`
	Mode     string          `json:"mode"`
	// OnlyShowWhenSatisfied hides the item until the condition is met.
	OnlyShowWhenSatisfied bool `json:"onlyShowWhenSatisfied"`
}

func (r *requiredWhen) conditions() []conditionRule {
	if len(r.Rules) > 0 {
		rules := make([]conditionRule, 0, len(r.Rules))
		for _, rule := range r.Rules {
			if rule.Operator == "" {
				rule.Operator = "isFilled"
			}
			rules = append(rules, rule)
		}
		return rules
	}
	operator := r.Operator
	if operator == "" {
		operator = "isFilled"
	}
	ids := r.FieldIDs
	if len(ids) == 0 && r.FieldID != "" {
		ids = []string{r.FieldID}
	}
	rules := make([]conditionRule, 0, len(ids))
	for _, id := range ids {
		rules = append(rules, conditionRule{FieldID: id, Operator: operator})
	}
	return rules
}

func (r *requiredWhen) match() string {
	if r.Mode == "any" {
		return "any"
	}
	return "all"
}

// patientOnly reports whether every rule reads from the patient record.
// Those rules decide whether a question applies to the patient, so they gate
// visibility instead of making the question required.
func (r *requiredWhen) patientOnly() bool {
	rules := r.conditions()
	if len(rules) == 0 {
		return false
	}
	for _, rule := range rules {
		if rule.Source != "patient" {
			return false
		}
	}
	return true
}

func (r *requiredWhen) gatesVisibility() bool {
	return r != nil && (r.OnlyShowWhenSatisfied || r.patientOnly())
}

func (r conditionRule) stringValue() (string, bool) {
	var value string
	if len(r.Value) == 0 || json.Unmarshal(r.Value, &value) != nil {
		return "", false
	}
	return value, true
}

func (r conditionRule) stringValues() ([]string, bool) {
	if len(r.Value) == 0 {
		return nil, false
	}
	var list []string
	if json.Unmarshal(r.Value, &list) == nil {
		return list, true
	}
	var single string
	if json.Unmarshal(r.Value, &single) == nil {
		return []string{single}, true
	}
	return nil, false
}

func (r conditionRule) numberRange() (float64, float64, bool) {
	if len(r.Value) == 0 {
		return 0, 0, false
	}
	var values []float64
	if json.Unmarshal(r.Value, &values) != nil || len(values) != 2 {
		return 0, 0, false
	}
	return values[0], values[1], true
}

func (r conditionRule) numberValue() (float64, bool) {
	var value float64
	if len(r.Value) == 0 || json.Unmarshal(r.Value, &value) != nil {
		return 0, false
	}
	return value, true
}

type validationRules struct {
	MinLength *int     `json:"minLength"`
	MaxLength *int     `json:"maxLength"`
	Min       *float64 `json:"min"`
	Max       *float64 `json:"max"`
	Step      *float64 `json:"step"`
	IsDecimal bool     `json:"isDecimal"`
	Decimals  *int     `json:"decimals"`
}

type templateSchema struct {
	SchemaVersion int               `json:"schemaVersion"`
	Components    []componentSchema `json:"components"`
}

var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

var inputTypes = map[string]bool{
	"shortText": true, "longText": true, "number": true, "date": true,
	"singleChoice": true, "dropdown": true, "multipleChoice": true, "checkbox": true,
}

var templateTypes = map[string]bool{
	"assessment": true, "intake": true, "consent": true, "other": true,
}

func validateSchema(raw string) (templateSchema, error) {
	var schema templateSchema
	if len(raw) > 1<<20 {
		return schema, fmt.Errorf("template layout is too large")
	}
	if err := json.Unmarshal([]byte(raw), &schema); err != nil {
		return schema, fmt.Errorf("template layout must be valid JSON")
	}
	if schema.SchemaVersion != 1 {
		return schema, fmt.Errorf("template schema version is not supported")
	}
	if len(schema.Components) > 100 {
		return schema, fmt.Errorf("a template can contain at most 100 items")
	}

	ids := make(map[string]componentSchema, len(schema.Components))
	keys := make(map[string]bool, len(schema.Components))
	for i, component := range schema.Components {
		if strings.TrimSpace(component.ID) == "" || len(component.ID) > 100 {
			return schema, fmt.Errorf("item %d needs a valid identifier", i+1)
		}
		if ids[component.ID].ID != "" {
			return schema, fmt.Errorf("item identifiers must be unique")
		}
		ids[component.ID] = component
		if !keyPattern.MatchString(component.Key) {
			return schema, fmt.Errorf("%q needs a variable name starting with a lowercase letter and containing only letters, numbers, or underscores", component.Label)
		}
		if keys[component.Key] {
			return schema, fmt.Errorf("variable names must be unique")
		}
		keys[component.Key] = true
		if strings.TrimSpace(component.Label) == "" || len(component.Label) > 200 {
			return schema, fmt.Errorf("every item needs a title of 1 to 200 characters")
		}
		if component.Width != 4 && component.Width != 6 && component.Width != 8 && component.Width != 12 {
			return schema, fmt.Errorf("item width must be full, two thirds, half, or one third")
		}
		if component.IsBoolean && component.Type != "dropdown" && component.Type != "checkbox" {
			return schema, fmt.Errorf("%q can only be a Yes/No dropdown or checkbox", component.Label)
		}
		if component.IsBoolean && component.Type == "dropdown" {
			if len(component.Options) != 2 {
				return schema, fmt.Errorf("%q needs Yes and No answers", component.Label)
			}
			values := map[string]bool{component.Options[0].Value: true, component.Options[1].Value: true}
			if !values["yes"] || !values["no"] {
				return schema, fmt.Errorf("%q needs Yes and No answers", component.Label)
			}
		}
		if component.Type == "heading" || component.Type == "paragraph" || component.Type == "separator" || component.Type == "section" || component.Type == "sectionEnd" {
			continue
		}
		if !inputTypes[component.Type] {
			return schema, fmt.Errorf("%q has an unsupported answer type", component.Label)
		}
		if (component.Type == "singleChoice" || component.Type == "dropdown" || component.Type == "multipleChoice") && len(component.Options) == 0 {
			return schema, fmt.Errorf("%q needs at least one answer choice", component.Label)
		}
		optionValues := map[string]bool{}
		for _, option := range component.Options {
			if strings.TrimSpace(option.Label) == "" || strings.TrimSpace(option.Value) == "" || optionValues[option.Value] {
				return schema, fmt.Errorf("%q has an empty or duplicate answer choice", component.Label)
			}
			optionValues[option.Value] = true
		}
		if component.Validation != nil {
			if component.Validation.MinLength != nil && *component.Validation.MinLength < 0 {
				return schema, fmt.Errorf("%q has an invalid minimum length", component.Label)
			}
			if component.Validation.MaxLength != nil && *component.Validation.MaxLength < 1 {
				return schema, fmt.Errorf("%q has an invalid maximum length", component.Label)
			}
			if component.Validation.MinLength != nil && component.Validation.MaxLength != nil && *component.Validation.MinLength > *component.Validation.MaxLength {
				return schema, fmt.Errorf("%q has a minimum length greater than its maximum", component.Label)
			}
			if component.Validation.Min != nil && component.Validation.Max != nil && *component.Validation.Min > *component.Validation.Max {
				return schema, fmt.Errorf("%q has a minimum greater than its maximum", component.Label)
			}
			if component.Validation.Step != nil && *component.Validation.Step <= 0 {
				return schema, fmt.Errorf("%q has an invalid increment", component.Label)
			}
			if component.Validation.Decimals != nil && (*component.Validation.Decimals < 0 || *component.Validation.Decimals > 10) {
				return schema, fmt.Errorf("%q has an invalid number of decimal places", component.Label)
			}
		}
		if len(component.DefaultValue) > 0 && string(component.DefaultValue) != "null" {
			if err := validateAnswer(component, component.DefaultValue); err != nil {
				return schema, fmt.Errorf("%q has an invalid default value: %v", component.Label, err)
			}
		}
	}

	for _, component := range schema.Components {
		condition := component.dependencyCondition()
		if condition == nil {
			continue
		}
		rules := condition.conditions()
		if len(rules) == 0 {
			return schema, fmt.Errorf("%q needs at least one condition", component.Label)
		}
		if condition.Mode != "" && condition.Mode != "all" && condition.Mode != "any" {
			return schema, fmt.Errorf("%q uses an unsupported condition match", component.Label)
		}
		for _, rule := range rules {
			if rule.Source == "patient" {
				if err := validatePatientConditionRule(rule); err != nil {
					return schema, fmt.Errorf("%q %s", component.Label, err)
				}
				continue
			}
			dependency, exists := ids[rule.FieldID]
			if !exists || dependency.ID == component.ID || !inputTypes[dependency.Type] {
				return schema, fmt.Errorf("%q depends on an unavailable question", component.Label)
			}
			if err := validateConditionRule(rule, dependency); err != nil {
				return schema, fmt.Errorf("%q %s", component.Label, err)
			}
		}
	}
	return schema, nil
}

func validateTemplateType(templateType string) error {
	if !templateTypes[templateType] {
		return fmt.Errorf("choose a valid template type")
	}
	return nil
}

// validateServiceScope normalises empty IDs and, when a validator is wired,
// verifies the template's service choice against the shared catalog.
func (s *TemplateService) validateServiceScope(ctx context.Context, appointmentTypeID, disciplineID *string) (*string, *string, error) {
	appointmentTypeID = trimOptionalID(appointmentTypeID)
	disciplineID = trimOptionalID(disciplineID)
	if disciplineID != nil && appointmentTypeID == nil {
		return nil, nil, fmt.Errorf("choose a service before choosing a discipline")
	}
	if s.ValidateService != nil {
		appointmentTypeValue := ""
		if appointmentTypeID != nil {
			appointmentTypeValue = *appointmentTypeID
		}
		if err := s.ValidateService(ctx, appointmentTypeValue, disciplineID); err != nil {
			return nil, nil, err
		}
	}
	return appointmentTypeID, disciplineID, nil
}

func trimOptionalID(id *string) *string {
	if id == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*id)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func (s *TemplateService) scope(ctx context.Context) (string, string, string, error) {
	scope := sharedctx.FromContext(ctx)
	if scope.UserID == "" {
		return "", "", "", fmt.Errorf("unauthorized")
	}
	if scope.TenantID == "" || scope.BranchID == "" {
		return "", "", "", fmt.Errorf("select a branch before managing templates")
	}
	return scope.UserID, scope.TenantID, scope.BranchID, nil
}

func (s *TemplateService) authorizeAdmin(ctx context.Context, action string) error {
	if _, _, _, err := s.scope(ctx); err != nil {
		return err
	}
	if s.authorize == nil {
		return fmt.Errorf("template permissions are unavailable")
	}
	return s.authorize(ctx, action)
}

func (s *TemplateService) authorizeMember(ctx context.Context) error {
	if _, _, _, err := s.scope(ctx); err != nil {
		return err
	}
	if s.membership == nil {
		return fmt.Errorf("branch membership verification is unavailable")
	}
	return s.membership(ctx)
}

func (s *TemplateService) List(ctx context.Context) ([]*model.FormTemplate, error) {
	if err := s.authorizeAdmin(ctx, "read"); err != nil {
		return nil, err
	}
	_, tenantID, branchID, _ := s.scope(ctx)
	templates, err := s.repo.List(ctx, tenantID, branchID)
	if err != nil {
		return nil, err
	}
	result := make([]*model.FormTemplate, 0, len(templates))
	for _, template := range templates {
		version, err := s.repo.CurrentVersion(ctx, template, false)
		if err != nil {
			return nil, err
		}
		result = append(result, toModel(template, version))
	}
	return result, nil
}

// ListPublished returns the published templates any branch member can use,
// e.g. the assessment form rendered for an appointment.
func (s *TemplateService) ListPublished(ctx context.Context) ([]*model.FormTemplate, error) {
	if err := s.authorizeMember(ctx); err != nil {
		return nil, err
	}
	_, tenantID, branchID, _ := s.scope(ctx)
	templates, err := s.repo.List(ctx, tenantID, branchID)
	if err != nil {
		return nil, err
	}
	result := make([]*model.FormTemplate, 0, len(templates))
	for _, template := range templates {
		version, err := s.repo.CurrentVersion(ctx, template, true)
		if err != nil {
			return nil, err
		}
		if version == nil || version.Status != "published" {
			continue
		}
		published := toModel(template, version)
		published.Status = "published"
		result = append(result, published)
	}
	return result, nil
}

func (s *TemplateService) Get(ctx context.Context, id string, publishedOnly bool) (*model.FormTemplate, error) {
	if publishedOnly {
		if err := s.authorizeMember(ctx); err != nil {
			return nil, err
		}
	} else if err := s.authorizeAdmin(ctx, "read"); err != nil {
		return nil, err
	}
	_, tenantID, branchID, _ := s.scope(ctx)
	template, err := s.repo.Find(ctx, tenantID, branchID, id)
	if err != nil || template == nil {
		return nil, err
	}
	version, err := s.repo.CurrentVersion(ctx, template, publishedOnly)
	if err != nil {
		return nil, err
	}
	if publishedOnly && (version == nil || version.Status != "published") {
		return nil, nil
	}
	return toModel(template, version), nil
}

func (s *TemplateService) Create(ctx context.Context, title, templateType string, appointmentTypeID, disciplineID *string, rawSchema string) (*model.FormTemplate, error) {
	if err := s.authorizeAdmin(ctx, "write"); err != nil {
		return nil, err
	}
	title = strings.TrimSpace(title)
	if title == "" || len(title) > 120 {
		return nil, fmt.Errorf("template name must be between 1 and 120 characters")
	}
	if err := validateTemplateType(templateType); err != nil {
		return nil, err
	}
	appointmentTypeID, disciplineID, err := s.validateServiceScope(ctx, appointmentTypeID, disciplineID)
	if err != nil {
		return nil, err
	}
	if _, err := validateSchema(rawSchema); err != nil {
		return nil, err
	}
	userID, tenantID, branchID, _ := s.scope(ctx)
	actorID := &userID
	template := &db.BunFormTemplate{
		ID:                uuid.NewString(),
		TenantID:          tenantID,
		BranchID:          branchID,
		Title:             title,
		TemplateType:      templateType,
		AppointmentTypeID: appointmentTypeID,
		DisciplineID:      disciplineID,
		Status:            "draft",
		CreatedAt:         time.Now(),
		UpdatedAt:         time.Now(),
		CreatedBy:         actorID,
		UpdatedBy:         actorID,
	}
	if err := s.repo.Create(ctx, template, rawSchema); err != nil {
		return nil, err
	}
	version, err := s.repo.CurrentVersion(ctx, template, false)
	return toModel(template, version), err
}

func (s *TemplateService) Save(ctx context.Context, id, title, templateType string, appointmentTypeID, disciplineID *string, rawSchema string) (*model.FormTemplate, error) {
	if err := s.authorizeAdmin(ctx, "write"); err != nil {
		return nil, err
	}
	title = strings.TrimSpace(title)
	if title == "" || len(title) > 120 {
		return nil, fmt.Errorf("template name must be between 1 and 120 characters")
	}
	if err := validateTemplateType(templateType); err != nil {
		return nil, err
	}
	appointmentTypeID, disciplineID, err := s.validateServiceScope(ctx, appointmentTypeID, disciplineID)
	if err != nil {
		return nil, err
	}
	if _, err := validateSchema(rawSchema); err != nil {
		return nil, err
	}
	userID, tenantID, branchID, _ := s.scope(ctx)
	template, err := s.repo.Find(ctx, tenantID, branchID, id)
	if err != nil || template == nil {
		if err == nil {
			err = fmt.Errorf("template not found")
		}
		return nil, err
	}
	template.Title = title
	template.TemplateType = templateType
	template.AppointmentTypeID = appointmentTypeID
	template.DisciplineID = disciplineID
	if err := s.repo.SaveDraft(ctx, tenantID, branchID, template, rawSchema, &userID); err != nil {
		return nil, err
	}
	template, err = s.repo.Find(ctx, tenantID, branchID, id)
	if err != nil || template == nil {
		return nil, err
	}
	version, err := s.repo.CurrentVersion(ctx, template, false)
	return toModel(template, version), err
}

func (s *TemplateService) Publish(ctx context.Context, id string) (*model.FormTemplate, error) {
	if err := s.authorizeAdmin(ctx, "write"); err != nil {
		return nil, err
	}
	_, tenantID, branchID, _ := s.scope(ctx)
	template, err := s.repo.Find(ctx, tenantID, branchID, id)
	if err != nil || template == nil {
		if err == nil {
			err = fmt.Errorf("template not found")
		}
		return nil, err
	}
	version, err := s.repo.CurrentVersion(ctx, template, false)
	if err != nil {
		return nil, err
	}
	if version == nil {
		return nil, fmt.Errorf("template has no draft to publish")
	}
	schema, err := validateSchema(string(version.SchemaJSON))
	if err != nil {
		return nil, err
	}
	if len(schema.Components) == 0 {
		return nil, fmt.Errorf("add at least one item before publishing")
	}
	if err := s.repo.Publish(ctx, tenantID, branchID, id, version.ID, string(version.SchemaJSON)); err != nil {
		return nil, err
	}
	template, err = s.repo.Find(ctx, tenantID, branchID, id)
	if err != nil || template == nil {
		return nil, err
	}
	version, err = s.repo.CurrentVersion(ctx, template, true)
	return toModel(template, version), err
}

func (s *TemplateService) Archive(ctx context.Context, id string) (bool, error) {
	if err := s.authorizeAdmin(ctx, "delete"); err != nil {
		return false, err
	}
	_, tenantID, branchID, _ := s.scope(ctx)
	if err := s.repo.Archive(ctx, tenantID, branchID, id); err != nil {
		return false, err
	}
	return true, nil
}

// ListSubmissionsByAppointment returns the saved forms for one appointment,
// newest first, with the template layout so a read-only view can be rendered.
func (s *TemplateService) ListSubmissionsByAppointment(ctx context.Context, appointmentID string) ([]*model.FormSubmissionView, error) {
	if err := s.authorizeMember(ctx); err != nil {
		return nil, err
	}
	if _, err := uuid.Parse(appointmentID); err != nil {
		return nil, fmt.Errorf("appointment ID must be valid")
	}
	_, tenantID, branchID, _ := s.scope(ctx)
	rows, err := s.repo.ListSubmissionsByContext(ctx, tenantID, branchID, "appointment", appointmentID)
	if err != nil {
		return nil, err
	}
	result := make([]*model.FormSubmissionView, 0, len(rows))
	for _, row := range rows {
		result = append(result, &model.FormSubmissionView{
			ID:                row.ID,
			TemplateID:        row.TemplateID,
			TemplateTitle:     row.TemplateTitle,
			TemplateVersion:   row.TemplateVersion,
			TemplateVersionID: row.TemplateVersionID,
			Schema:            string(row.SchemaJSON),
			Values:            string(row.ValuesJSON),
			CreatedAt:         row.CreatedAt.Format(time.RFC3339),
		})
	}
	return result, nil
}

// SubmissionUpgradeStatus values returned by UpgradeSubmission.
const (
	UpgradeUpdated     = "UPDATED"
	UpgradeNeedsValues = "NEEDS_VALUES"
)

func (s *TemplateService) Submit(ctx context.Context, templateID, rawValues string, contextType, contextID, versionID *string) (*model.FormSubmission, error) {
	if err := s.authorizeMember(ctx); err != nil {
		return nil, err
	}
	if (contextType == nil) != (contextID == nil) {
		return nil, fmt.Errorf("form context type and ID must be provided together")
	}
	if contextType != nil {
		switch *contextType {
		case "patient", "appointment", "session":
		default:
			return nil, fmt.Errorf("unsupported form context")
		}
		if _, err := uuid.Parse(*contextID); err != nil {
			return nil, fmt.Errorf("form context ID must be valid")
		}
	}
	prepared, err := s.prepareAnswers(ctx, templateID, rawValues, versionID)
	if err != nil {
		return nil, err
	}
	patient, err := s.patientForSchema(ctx, prepared.Schema, contextType, contextID)
	if err != nil {
		return nil, err
	}
	missing, err := validateAnswers(prepared.Schema, prepared.Values, patient)
	if err != nil {
		return nil, err
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("%q is required", missing[0].Label)
	}

	userID, tenantID, branchID, _ := s.scope(ctx)
	submission := &db.BunFormSubmission{
		ID:                uuid.NewString(),
		TenantID:          tenantID,
		BranchID:          branchID,
		TemplateID:        templateID,
		TemplateVersionID: prepared.Version.ID,
		TemplateTitle:     prepared.Template.Title,
		SchemaJSON:        prepared.Version.SchemaJSON,
		ValuesJSON:        json.RawMessage(rawValues),
		ContextType:       contextType,
		ContextID:         contextID,
		CreatedAt:         time.Now(),
		CreatedBy:         &userID,
	}
	if err := s.repo.CreateSubmission(ctx, submission); err != nil {
		return nil, err
	}
	return &model.FormSubmission{
		ID:                submission.ID,
		TemplateID:        submission.TemplateID,
		TemplateVersionID: submission.TemplateVersionID,
		Values:            string(submission.ValuesJSON),
		ContextType:       submission.ContextType,
		ContextID:         submission.ContextID,
		CreatedAt:         submission.CreatedAt.Format(time.RFC3339),
	}, nil
}

// UpgradeSubmission carries an old submission's answers onto the newest
// published template version. Answers whose questions were removed or whose
// answer type changed are dropped, and any newly required question is reported
// back so the caller can collect it before the submission is re-saved.
func (s *TemplateService) UpgradeSubmission(ctx context.Context, submissionID string, rawValues *string) (*model.FormSubmissionUpgrade, error) {
	if err := s.authorizeMember(ctx); err != nil {
		return nil, err
	}
	if _, err := uuid.Parse(submissionID); err != nil {
		return nil, fmt.Errorf("submission ID must be valid")
	}
	userID, tenantID, branchID, _ := s.scope(ctx)

	submission, err := s.repo.FindSubmission(ctx, tenantID, branchID, submissionID)
	if err != nil {
		return nil, err
	}
	if submission == nil {
		return nil, fmt.Errorf("form submission not found")
	}

	template, err := s.repo.Find(ctx, tenantID, branchID, submission.TemplateID)
	if err != nil {
		return nil, err
	}
	if template == nil {
		return nil, fmt.Errorf("template not found")
	}

	latest, err := s.repo.CurrentVersion(ctx, template, true)
	if err != nil {
		return nil, err
	}
	if latest == nil || latest.Status != "published" {
		return nil, fmt.Errorf("template is not published")
	}
	latestSchema, err := validateSchema(string(latest.SchemaJSON))
	if err != nil {
		return nil, fmt.Errorf("published template is invalid: %w", err)
	}

	if submission.TemplateVersionID == latest.ID && rawValues == nil {
		return &model.FormSubmissionUpgrade{
			Status:      UpgradeUpdated,
			Submission:  submissionView(submission),
			Version:     latest.Version,
			Schema:      string(latest.SchemaJSON),
			Values:      string(submission.ValuesJSON),
			MissingKeys: []string{},
			RemovedKeys: []string{},
		}, nil
	}

	oldSchema, err := validateSchema(string(submission.SchemaJSON))
	if err != nil {
		return nil, fmt.Errorf("saved form snapshot is invalid: %w", err)
	}

	var baseValues map[string]json.RawMessage
	if rawValues != nil {
		baseValues, err = parseAnswerValues(*rawValues)
		if err != nil {
			return nil, err
		}
	} else if err := json.Unmarshal(submission.ValuesJSON, &baseValues); err != nil || baseValues == nil {
		return nil, fmt.Errorf("saved answers could not be read")
	}

	patient, err := s.patientForSchema(ctx, latestSchema, submission.ContextType, submission.ContextID)
	if err != nil {
		return nil, err
	}
	values, removed := reconcileAnswers(oldSchema, latestSchema, baseValues)
	missing, err := validateAnswers(latestSchema, values, patient)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(values)
	if err != nil {
		return nil, fmt.Errorf("answers could not be prepared")
	}

	if len(missing) > 0 {
		missingKeys := make([]string, 0, len(missing))
		for _, item := range missing {
			missingKeys = append(missingKeys, item.Key)
		}
		message := fmt.Sprintf(
			"Version %d needs answers for %d required %s before the form can be updated.",
			latest.Version, len(missing), pluralize(len(missing), "question", "questions"),
		)
		return &model.FormSubmissionUpgrade{
			Status:      UpgradeNeedsValues,
			Message:     &message,
			Version:     latest.Version,
			Schema:      string(latest.SchemaJSON),
			Values:      string(encoded),
			MissingKeys: missingKeys,
			RemovedKeys: removed,
		}, nil
	}

	upgraded := &db.BunFormSubmission{
		ID:                uuid.NewString(),
		TenantID:          tenantID,
		BranchID:          branchID,
		TemplateID:        submission.TemplateID,
		TemplateVersionID: latest.ID,
		TemplateTitle:     template.Title,
		SchemaJSON:        latest.SchemaJSON,
		ValuesJSON:        encoded,
		ContextType:       submission.ContextType,
		ContextID:         submission.ContextID,
		CreatedAt:         time.Now(),
		CreatedBy:         &userID,
	}
	if err := s.repo.CreateSubmission(ctx, upgraded); err != nil {
		return nil, err
	}
	message := fmt.Sprintf("Updated to version %d.", latest.Version)
	return &model.FormSubmissionUpgrade{
		Status:      UpgradeUpdated,
		Message:     &message,
		Submission:  submissionView(upgraded),
		Version:     latest.Version,
		Schema:      string(latest.SchemaJSON),
		Values:      string(encoded),
		MissingKeys: []string{},
		RemovedKeys: removed,
	}, nil
}

// patientForSchema only resolves patient data when a layout actually reads it.
func (s *TemplateService) patientForSchema(ctx context.Context, schema templateSchema, contextType, contextID *string) (*PatientContext, error) {
	if s.PatientContext == nil || contextType == nil || contextID == nil || !schemaUsesPatientConditions(schema) {
		return nil, nil
	}
	return s.PatientContext(ctx, *contextType, *contextID)
}

func schemaUsesPatientConditions(schema templateSchema) bool {
	for _, component := range schema.Components {
		condition := component.dependencyCondition()
		if condition == nil {
			continue
		}
		for _, rule := range condition.conditions() {
			if rule.Source == "patient" {
				return true
			}
		}
	}
	return false
}

type preparedAnswers struct {
	Template *db.BunFormTemplate
	Version  *db.BunFormTemplateVersion
	Schema   templateSchema
	Values   map[string]json.RawMessage
}

type missingAnswer struct {
	Key   string
	Label string
}

func parseAnswerValues(raw string) (map[string]json.RawMessage, error) {
	if len(raw) > 1<<20 {
		return nil, fmt.Errorf("answers are too large")
	}
	var values map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &values); err != nil || values == nil {
		return nil, fmt.Errorf("answers must be a JSON object")
	}
	return values, nil
}

func (s *TemplateService) prepareAnswers(ctx context.Context, templateID, rawValues string, versionID *string) (*preparedAnswers, error) {
	values, err := parseAnswerValues(rawValues)
	if err != nil {
		return nil, err
	}
	_, tenantID, branchID, _ := s.scope(ctx)
	template, err := s.repo.Find(ctx, tenantID, branchID, templateID)
	if err != nil {
		return nil, err
	}
	if template == nil {
		return nil, fmt.Errorf("template not found")
	}

	var version *db.BunFormTemplateVersion
	if versionID != nil && strings.TrimSpace(*versionID) != "" {
		version, err = s.repo.FindVersion(ctx, template.ID, *versionID)
	} else {
		version, err = s.repo.CurrentVersion(ctx, template, true)
	}
	if err != nil {
		return nil, err
	}
	if version == nil || version.Status != "published" {
		return nil, fmt.Errorf("template is not published")
	}
	schema, err := validateSchema(string(version.SchemaJSON))
	if err != nil {
		return nil, fmt.Errorf("published template is invalid: %w", err)
	}
	return &preparedAnswers{Template: template, Version: version, Schema: schema, Values: values}, nil
}

// validateAnswers checks answers against a schema and reports every required
// question that still needs an answer, so upgrades can ask for all of them.
func validateAnswers(schema templateSchema, values map[string]json.RawMessage, patient *PatientContext) ([]missingAnswer, error) {
	knownKeys := map[string]bool{}
	byID := map[string]componentSchema{}
	for _, component := range schema.Components {
		knownKeys[component.Key] = true
		byID[component.ID] = component
	}
	for key := range values {
		if !knownKeys[key] {
			return nil, fmt.Errorf("answer contains an unknown question")
		}
	}

	missing := make([]missingAnswer, 0)
	for _, component := range schema.Components {
		if !inputTypes[component.Type] {
			continue
		}
		condition := component.dependencyCondition()
		if condition.gatesVisibility() && !conditionSatisfied(condition, values, byID, patient) {
			continue
		}
		raw, provided := values[component.Key]
		required := component.Required
		if condition != nil && !condition.gatesVisibility() {
			required = required || conditionSatisfied(condition, values, byID, patient)
		}
		if !provided || !isAnswered(raw) {
			if required {
				missing = append(missing, missingAnswer{Key: component.Key, Label: component.Label})
			}
			continue
		}
		if component.Type == "checkbox" && required {
			var value string
			if json.Unmarshal(raw, &value) != nil || value != "Yes" {
				return nil, fmt.Errorf("%q must be ticked", component.Label)
			}
		}
		if err := validateAnswer(component, raw); err != nil {
			return nil, err
		}
	}
	return missing, nil
}

func componentsByKey(schema templateSchema) map[string]componentSchema {
	byKey := make(map[string]componentSchema, len(schema.Components))
	for _, component := range schema.Components {
		byKey[component.Key] = component
	}
	return byKey
}

func isTextLike(componentType string) bool {
	return componentType == "shortText" || componentType == "longText"
}

// compatibleComponent reports whether an answer can carry over unchanged.
func compatibleComponent(previous, next componentSchema) bool {
	if previous.IsBoolean != next.IsBoolean {
		return false
	}
	if previous.Type == next.Type {
		return true
	}
	return isTextLike(previous.Type) && isTextLike(next.Type)
}

func answerAllowedForComponent(component componentSchema, raw json.RawMessage) bool {
	switch component.Type {
	case "singleChoice", "dropdown", "checkbox":
		var value string
		if json.Unmarshal(raw, &value) != nil {
			return false
		}
		return choiceValues(component)[value]
	case "multipleChoice":
		var selected []string
		if json.Unmarshal(raw, &selected) != nil {
			return false
		}
		allowed := choiceValues(component)
		for _, value := range selected {
			if !allowed[value] {
				return false
			}
		}
		return true
	default:
		return true
	}
}

// reconcileAnswers keeps answers whose question still exists and still accepts
// the same kind of answer, reporting everything that had to be dropped.
func reconcileAnswers(previous, next templateSchema, values map[string]json.RawMessage) (map[string]json.RawMessage, []string) {
	nextByKey := componentsByKey(next)
	previousByKey := componentsByKey(previous)
	kept := make(map[string]json.RawMessage, len(values))
	removed := make([]string, 0)
	for key, raw := range values {
		target, exists := nextByKey[key]
		if !exists {
			removed = append(removed, key)
			continue
		}
		if source, hadSource := previousByKey[key]; hadSource && !compatibleComponent(source, target) {
			removed = append(removed, key)
			continue
		}
		if !answerAllowedForComponent(target, raw) {
			removed = append(removed, key)
			continue
		}
		kept[key] = raw
	}
	sort.Strings(removed)
	return kept, removed
}

func submissionView(submission *db.BunFormSubmission) *model.FormSubmissionView {
	return &model.FormSubmissionView{
		ID:                submission.ID,
		TemplateID:        submission.TemplateID,
		TemplateTitle:     submission.TemplateTitle,
		TemplateVersionID: submission.TemplateVersionID,
		Schema:            string(submission.SchemaJSON),
		Values:            string(submission.ValuesJSON),
		CreatedAt:         submission.CreatedAt.Format(time.RFC3339),
	}
}

func pluralize(count int, singular, plural string) string {
	if count == 1 {
		return singular
	}
	return plural
}

var conditionOperators = map[string]bool{
	"isFilled": true, "is": true, "isNot": true, "contains": true,
	"equals": true, "notEquals": true, "greaterThan": true,
	"greaterThanOrEqual": true, "lessThan": true, "lessThanOrEqual": true, "between": true,
	"daysAgoOver": true, "daysAgoUnder": true,
}

var numberConditionOperators = map[string]bool{
	"equals": true, "notEquals": true, "greaterThan": true,
	"greaterThanOrEqual": true, "lessThan": true, "lessThanOrEqual": true,
	"between": true,
}

var choiceConditionOperators = map[string]bool{"is": true, "isNot": true}

var textConditionOperators = map[string]bool{"is": true, "isNot": true, "contains": true}

func choiceValues(component componentSchema) map[string]bool {
	values := make(map[string]bool, len(component.Options)+2)
	for _, option := range component.Options {
		values[option.Value] = true
	}
	if component.Type == "checkbox" {
		values["Yes"] = true
		values["No"] = true
	}
	if component.Type == "dropdown" && component.IsBoolean && len(values) == 0 {
		values["yes"] = true
		values["no"] = true
	}
	return values
}

func validatePatientConditionRule(rule conditionRule) error {
	operator := rule.Operator
	if operator == "" {
		operator = "isFilled"
	}
	switch rule.PatientField {
	case "sex":
		if operator != "is" && operator != "isNot" && operator != "equals" && operator != "notEquals" {
			return fmt.Errorf("uses an unsupported comparison for the patient sex")
		}
		value, ok := rule.stringValue()
		if !ok || strings.TrimSpace(value) == "" {
			return fmt.Errorf("needs a patient sex to compare with")
		}
	case "age":
		if !numberConditionOperators[operator] {
			return fmt.Errorf("uses an unsupported comparison for the patient age")
		}
		if operator == "between" {
			if _, _, ok := rule.numberRange(); !ok {
				return fmt.Errorf("needs a from and to age to compare with")
			}
			return nil
		}
		if _, ok := rule.numberValue(); !ok {
			return fmt.Errorf("needs an age to compare with")
		}
	default:
		return fmt.Errorf("uses an unknown patient field")
	}
	return nil
}

func validateConditionRule(rule conditionRule, dependency componentSchema) error {
	operator := rule.Operator
	if operator == "" {
		operator = "isFilled"
	}
	if !conditionOperators[operator] {
		return fmt.Errorf("uses an unsupported condition")
	}
	if operator == "isFilled" {
		return nil
	}
	switch dependency.Type {
	case "number":
		if !numberConditionOperators[operator] {
			return fmt.Errorf("uses an unsupported comparison for %q", dependency.Label)
		}
		if operator == "between" {
			if _, _, ok := rule.numberRange(); !ok {
				return fmt.Errorf("needs a from and to number for %q", dependency.Label)
			}
			break
		}
		if _, ok := rule.numberValue(); !ok {
			return fmt.Errorf("needs a number to compare with %q", dependency.Label)
		}
	case "singleChoice", "dropdown", "multipleChoice", "checkbox":
		if !choiceConditionOperators[operator] {
			return fmt.Errorf("uses an unsupported comparison for %q", dependency.Label)
		}
		values, ok := rule.stringValues()
		if !ok || len(values) == 0 {
			return fmt.Errorf("needs an answer choice from %q", dependency.Label)
		}
		if dependency.Type != "multipleChoice" && len(values) > 1 {
			return fmt.Errorf("can only compare one answer from %q", dependency.Label)
		}
		allowed := choiceValues(dependency)
		for _, value := range values {
			if !allowed[value] {
				return fmt.Errorf("needs an answer choice from %q", dependency.Label)
			}
		}
	case "date":
		switch operator {
		case "is", "isNot":
			value, ok := rule.stringValue()
			if !ok {
				return fmt.Errorf("needs a date to compare with %q", dependency.Label)
			}
			if _, err := time.Parse("2006-01-02", value); err != nil {
				return fmt.Errorf("needs a valid date to compare with %q", dependency.Label)
			}
		case "between":
			values, ok := rule.stringValues()
			if !ok || len(values) != 2 {
				return fmt.Errorf("needs a from and to date for %q", dependency.Label)
			}
			for _, value := range values {
				if _, err := time.Parse("2006-01-02", value); err != nil {
					return fmt.Errorf("needs a valid date to compare with %q", dependency.Label)
				}
			}
		case "daysAgoOver", "daysAgoUnder":
			if _, ok := rule.numberValue(); !ok {
				return fmt.Errorf("needs a number of days to compare with %q", dependency.Label)
			}
		default:
			return fmt.Errorf("uses an unsupported comparison for %q", dependency.Label)
		}
	default:
		if !textConditionOperators[operator] {
			return fmt.Errorf("uses an unsupported comparison for %q", dependency.Label)
		}
		value, ok := rule.stringValue()
		if !ok || strings.TrimSpace(value) == "" {
			return fmt.Errorf("needs text to compare with %q", dependency.Label)
		}
	}
	return nil
}

func daysAgo(value string) (int, bool) {
	day, err := time.Parse("2006-01-02", value)
	if err != nil {
		return 0, false
	}
	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	return int(today.Sub(day).Hours() / 24), true
}

func ruleSatisfied(rule conditionRule, dependency componentSchema, raw json.RawMessage) bool {
	operator := rule.Operator
	if operator == "" {
		operator = "isFilled"
	}
	if operator == "isFilled" {
		return isAnswered(raw)
	}
	if !isAnswered(raw) {
		return false
	}
	switch dependency.Type {
	case "number":
		var actual float64
		if json.Unmarshal(raw, &actual) != nil {
			return false
		}
		if operator == "between" {
			from, to, ok := rule.numberRange()
			if !ok {
				return false
			}
			return actual >= math.Min(from, to) && actual <= math.Max(from, to)
		}
		expected, ok := rule.numberValue()
		if !ok {
			return false
		}
		switch operator {
		case "equals":
			return actual == expected
		case "notEquals":
			return actual != expected
		case "greaterThan":
			return actual > expected
		case "greaterThanOrEqual":
			return actual >= expected
		case "lessThan":
			return actual < expected
		case "lessThanOrEqual":
			return actual <= expected
		}
	case "date":
		var actual string
		if json.Unmarshal(raw, &actual) != nil {
			return false
		}
		switch operator {
		case "is":
			expected, ok := rule.stringValue()
			return ok && strings.TrimSpace(actual) == strings.TrimSpace(expected)
		case "isNot":
			expected, ok := rule.stringValue()
			return ok && strings.TrimSpace(actual) != strings.TrimSpace(expected)
		case "between":
			values, ok := rule.stringValues()
			if !ok || len(values) != 2 {
				return false
			}
			start, end := values[0], values[1]
			if start > end {
				start, end = end, start
			}
			return actual >= start && actual <= end
		case "daysAgoOver", "daysAgoUnder":
			expected, ok := rule.numberValue()
			if !ok {
				return false
			}
			days, ok := daysAgo(actual)
			if !ok {
				return false
			}
			if operator == "daysAgoOver" {
				return float64(days) > expected
			}
			return float64(days) < expected
		}
		return false
	case "multipleChoice":
		var selected []string
		if json.Unmarshal(raw, &selected) != nil {
			return false
		}
		expected, ok := rule.stringValues()
		if !ok || len(expected) == 0 {
			return false
		}
		includes := false
		for _, value := range selected {
			for _, wanted := range expected {
				if value == wanted {
					includes = true
					break
				}
			}
			if includes {
				break
			}
		}
		if operator == "is" {
			return includes
		}
		return !includes
	default:
		var actual string
		if json.Unmarshal(raw, &actual) != nil {
			return false
		}
		expected, ok := rule.stringValue()
		if !ok {
			return false
		}
		switch operator {
		case "is":
			return strings.EqualFold(strings.TrimSpace(actual), strings.TrimSpace(expected))
		case "isNot":
			return !strings.EqualFold(strings.TrimSpace(actual), strings.TrimSpace(expected))
		case "contains":
			return strings.Contains(strings.ToLower(actual), strings.ToLower(expected))
		}
	}
	return false
}

func patientRuleSatisfied(rule conditionRule, patient *PatientContext) bool {
	if patient == nil {
		return false
	}
	operator := rule.Operator
	if operator == "" {
		operator = "isFilled"
	}
	switch rule.PatientField {
	case "sex":
		actual := strings.ToLower(strings.TrimSpace(patient.Sex))
		expected, ok := rule.stringValue()
		expected = strings.ToLower(strings.TrimSpace(expected))
		if !ok || actual == "" || expected == "" {
			return false
		}
		if operator == "isNot" || operator == "notEquals" {
			return actual != expected
		}
		return actual == expected
	case "age":
		if patient.Age == nil {
			return false
		}
		actual := float64(*patient.Age)
		if operator == "between" {
			from, to, ok := rule.numberRange()
			if !ok {
				return false
			}
			return actual >= math.Min(from, to) && actual <= math.Max(from, to)
		}
		expected, ok := rule.numberValue()
		if !ok {
			return false
		}
		switch operator {
		case "is", "equals":
			return actual == expected
		case "isNot", "notEquals":
			return actual != expected
		case "greaterThan":
			return actual > expected
		case "greaterThanOrEqual":
			return actual >= expected
		case "lessThan":
			return actual < expected
		case "lessThanOrEqual":
			return actual <= expected
		}
	}
	return false
}

func conditionSatisfied(condition *requiredWhen, values map[string]json.RawMessage, byID map[string]componentSchema, patient *PatientContext) bool {
	rules := condition.conditions()
	if len(rules) == 0 {
		return false
	}
	results := make([]bool, 0, len(rules))
	for _, rule := range rules {
		if rule.Source == "patient" {
			results = append(results, patientRuleSatisfied(rule, patient))
			continue
		}
		dependency, exists := byID[rule.FieldID]
		results = append(results, exists && ruleSatisfied(rule, dependency, values[dependency.Key]))
	}
	if condition.match() == "any" {
		for _, value := range results {
			if value {
				return true
			}
		}
		return false
	}
	for _, value := range results {
		if !value {
			return false
		}
	}
	return true
}

func isAnswered(raw json.RawMessage) bool {
	if len(raw) == 0 || string(raw) == "null" {
		return false
	}
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return false
	}
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v) != ""
	case []any:
		return len(v) > 0
	case nil:
		return false
	default:
		return true
	}
}

func decimalPlaces(value float64) int {
	fraction := strings.Split(strconv.FormatFloat(value, 'f', -1, 64), ".")
	if len(fraction) < 2 {
		return 0
	}
	return len(fraction[1])
}

func validateAnswer(component componentSchema, raw json.RawMessage) error {
	var options map[string]bool
	if component.Type == "singleChoice" || component.Type == "dropdown" || component.Type == "multipleChoice" {
		options = make(map[string]bool, len(component.Options))
		for _, option := range component.Options {
			options[option.Value] = true
		}
	}
	switch component.Type {
	case "shortText", "longText", "date":
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return fmt.Errorf("%q must be text", component.Label)
		}
		if component.Type == "date" {
			if _, err := time.Parse("2006-01-02", value); err != nil {
				return fmt.Errorf("%q must be a valid date", component.Label)
			}
		}
		if component.Validation != nil {
			if component.Validation.MinLength != nil && len([]rune(value)) < *component.Validation.MinLength {
				return fmt.Errorf("%q is too short", component.Label)
			}
			if component.Validation.MaxLength != nil && len([]rune(value)) > *component.Validation.MaxLength {
				return fmt.Errorf("%q is too long", component.Label)
			}
		}
	case "number":
		var value float64
		if err := json.Unmarshal(raw, &value); err != nil {
			return fmt.Errorf("%q must be a number", component.Label)
		}
		if component.Validation != nil {
			rules := component.Validation
			if !rules.IsDecimal && value != math.Trunc(value) {
				return fmt.Errorf("%q must be a whole number", component.Label)
			}
			if rules.Decimals != nil && decimalPlaces(value) > *rules.Decimals {
				return fmt.Errorf("%q must have at most %d decimal places", component.Label, *rules.Decimals)
			}
			if rules.Min != nil && value < *rules.Min {
				return fmt.Errorf("%q must be at least %v", component.Label, *rules.Min)
			}
			if rules.Max != nil && value > *rules.Max {
				return fmt.Errorf("%q must be at most %v", component.Label, *rules.Max)
			}
			if rules.Step != nil && *rules.Step > 0 {
				base := 0.0
				if rules.Min != nil {
					base = *rules.Min
				}
				steps := (value - base) / *rules.Step
				if math.Abs(steps-math.Round(steps)) > 1e-9 {
					return fmt.Errorf("%q must increase in steps of %v", component.Label, *rules.Step)
				}
			}
		}
	case "singleChoice":
		var value string
		if err := json.Unmarshal(raw, &value); err != nil || !options[value] {
			return fmt.Errorf("choose a valid option for %q", component.Label)
		}
	case "dropdown":
		var value string
		if err := json.Unmarshal(raw, &value); err != nil || !options[value] {
			return fmt.Errorf("choose a valid option for %q", component.Label)
		}
	case "multipleChoice":
		var selected []string
		if err := json.Unmarshal(raw, &selected); err != nil {
			return fmt.Errorf("choose valid options for %q", component.Label)
		}
		seen := make(map[string]bool, len(selected))
		for _, value := range selected {
			if !options[value] || seen[value] {
				return fmt.Errorf("choose valid options for %q", component.Label)
			}
			seen[value] = true
		}
	case "checkbox":
		var value string
		if err := json.Unmarshal(raw, &value); err != nil || (value != "Yes" && value != "No") {
			return fmt.Errorf("%q must be Yes or No", component.Label)
		}
	}
	return nil
}

func toModel(template *db.BunFormTemplate, version *db.BunFormTemplateVersion) *model.FormTemplate {
	result := &model.FormTemplate{
		ID:                template.ID,
		BranchID:          template.BranchID,
		Title:             template.Title,
		Type:              template.TemplateType,
		AppointmentTypeID: template.AppointmentTypeID,
		DisciplineID:      template.DisciplineID,
		Status:            template.Status,
		UpdatedAt:         template.UpdatedAt.Format(time.RFC3339),
	}
	if template.DraftVersionID != nil {
		result.Status = "draft"
	}
	if version != nil {
		result.Schema = string(version.SchemaJSON)
		result.Version = version.Version
		result.VersionID = version.ID
	}
	return result
}
