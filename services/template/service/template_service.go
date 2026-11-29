package service

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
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

type TemplateService struct {
	repo       repository.TemplateRepository
	authorize  AuthorizeFunc
	membership MembershipFunc
}

func NewTemplateService(repo repository.TemplateRepository, authorize AuthorizeFunc, membership MembershipFunc) *TemplateService {
	return &TemplateService{repo: repo, authorize: authorize, membership: membership}
}

type componentSchema struct {
	ID           string            `json:"id"`
	Key          string            `json:"key"`
	Type         string            `json:"type"`
	Label        string            `json:"label"`
	HelpText     string            `json:"helpText"`
	Width        int               `json:"width"`
	Required     bool              `json:"required"`
	Options      []componentOption `json:"options"`
	RequiredWhen *requiredWhen     `json:"requiredWhen"`
	Validation   *validationRules  `json:"validation"`
}

type componentOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

type requiredWhen struct {
	FieldID  string `json:"fieldId"`
	Operator string `json:"operator"`
}

type validationRules struct {
	MinLength *int `json:"minLength"`
	MaxLength *int `json:"maxLength"`
}

type templateSchema struct {
	SchemaVersion int               `json:"schemaVersion"`
	Components    []componentSchema `json:"components"`
}

var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

var inputTypes = map[string]bool{
	"shortText": true, "longText": true, "number": true, "date": true,
	"singleChoice": true, "dropdown": true, "multipleChoice": true,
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
		if component.Width != 6 && component.Width != 12 {
			return schema, fmt.Errorf("item width must be full or half")
		}
		if component.Type == "heading" || component.Type == "paragraph" {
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
		}
	}

	for _, component := range schema.Components {
		if component.RequiredWhen == nil {
			continue
		}
		dependency, exists := ids[component.RequiredWhen.FieldID]
		if !exists || dependency.ID == component.ID || !inputTypes[dependency.Type] {
			return schema, fmt.Errorf("%q depends on an unavailable question", component.Label)
		}
		if component.RequiredWhen.Operator != "isFilled" {
			return schema, fmt.Errorf("%q uses an unsupported condition", component.Label)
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

func (s *TemplateService) Create(ctx context.Context, title, templateType, rawSchema string) (*model.FormTemplate, error) {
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
	if _, err := validateSchema(rawSchema); err != nil {
		return nil, err
	}
	userID, tenantID, branchID, _ := s.scope(ctx)
	actorID := &userID
	template := &db.BunFormTemplate{
		ID:           uuid.NewString(),
		TenantID:     tenantID,
		BranchID:     branchID,
		Title:        title,
		TemplateType: templateType,
		Status:       "draft",
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
		CreatedBy:    actorID,
		UpdatedBy:    actorID,
	}
	if err := s.repo.Create(ctx, template, rawSchema); err != nil {
		return nil, err
	}
	version, err := s.repo.CurrentVersion(ctx, template, false)
	return toModel(template, version), err
}

func (s *TemplateService) Save(ctx context.Context, id, title, templateType, rawSchema string) (*model.FormTemplate, error) {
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

func (s *TemplateService) Submit(ctx context.Context, templateID, rawValues string, contextType, contextID *string) (*model.FormSubmission, error) {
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
	values, err := validateValues(rawValues, templateID, s, ctx)
	if err != nil {
		return nil, err
	}
	userID, tenantID, branchID, _ := s.scope(ctx)
	versionID := values.TemplateVersionID
	submission := &db.BunFormSubmission{
		ID:                uuid.NewString(),
		TenantID:          tenantID,
		BranchID:          branchID,
		TemplateID:        templateID,
		TemplateVersionID: versionID,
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

type validatedValues struct {
	TemplateVersionID string
}

func validateValues(rawValues, templateID string, service *TemplateService, ctx context.Context) (*validatedValues, error) {
	if len(rawValues) > 1<<20 {
		return nil, fmt.Errorf("answers are too large")
	}
	var values map[string]json.RawMessage
	if err := json.Unmarshal([]byte(rawValues), &values); err != nil || values == nil {
		return nil, fmt.Errorf("answers must be a JSON object")
	}
	_, tenantID, branchID, _ := service.scope(ctx)
	template, err := service.repo.Find(ctx, tenantID, branchID, templateID)
	if err != nil || template == nil {
		if err == nil {
			err = fmt.Errorf("template not found")
		}
		return nil, err
	}
	version, err := service.repo.CurrentVersion(ctx, template, true)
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

	for _, component := range schema.Components {
		if !inputTypes[component.Type] {
			continue
		}
		raw, provided := values[component.Key]
		required := component.Required
		if component.RequiredWhen != nil {
			dependency := byID[component.RequiredWhen.FieldID]
			dependentRaw := values[dependency.Key]
			required = required || isAnswered(dependentRaw)
		}
		if !provided || !isAnswered(raw) {
			if required {
				return nil, fmt.Errorf("%q is required", component.Label)
			}
			continue
		}
		if err := validateAnswer(component, raw); err != nil {
			return nil, err
		}
	}
	return &validatedValues{TemplateVersionID: version.ID}, nil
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
	}
	return nil
}

func toModel(template *db.BunFormTemplate, version *db.BunFormTemplateVersion) *model.FormTemplate {
	result := &model.FormTemplate{
		ID:        template.ID,
		BranchID:  template.BranchID,
		Title:     template.Title,
		Type:      template.TemplateType,
		Status:    template.Status,
		UpdatedAt: template.UpdatedAt.Format(time.RFC3339),
	}
	if template.DraftVersionID != nil {
		result.Status = "draft"
	}
	if version != nil {
		result.Schema = string(version.SchemaJSON)
		result.Version = version.Version
	}
	return result
}
