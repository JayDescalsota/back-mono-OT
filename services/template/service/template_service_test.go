package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/clinicmanager/services/template/db"
	"github.com/clinicmanager/services/template/repository"
	sharedctx "github.com/clinicmanager/shared/context"
)

type fakeTemplateRepo struct {
	templates   map[string]*db.BunFormTemplate
	versions    map[string]*db.BunFormTemplateVersion
	submissions []*db.BunFormSubmission
}

func newFakeTemplateRepo() *fakeTemplateRepo {
	return &fakeTemplateRepo{
		templates: make(map[string]*db.BunFormTemplate),
		versions:  make(map[string]*db.BunFormTemplateVersion),
	}
}

func (r *fakeTemplateRepo) List(_ context.Context, tenantID, branchID string) ([]*db.BunFormTemplate, error) {
	result := []*db.BunFormTemplate{}
	for _, template := range r.templates {
		if template.TenantID == tenantID && template.BranchID == branchID && template.Status != "archived" {
			result = append(result, template)
		}
	}
	return result, nil
}

func (r *fakeTemplateRepo) Find(_ context.Context, tenantID, branchID, id string) (*db.BunFormTemplate, error) {
	template := r.templates[id]
	if template == nil || template.TenantID != tenantID || template.BranchID != branchID || template.Status == "archived" {
		return nil, nil
	}
	return template, nil
}

func (r *fakeTemplateRepo) CurrentVersion(_ context.Context, template *db.BunFormTemplate, publishedOnly bool) (*db.BunFormTemplateVersion, error) {
	id := template.DraftVersionID
	if publishedOnly || id == nil {
		id = template.PublishedVersionID
	}
	if id == nil {
		return nil, nil
	}
	return r.versions[*id], nil
}

func (r *fakeTemplateRepo) FindVersion(_ context.Context, templateID, versionID string) (*db.BunFormTemplateVersion, error) {
	version := r.versions[versionID]
	if version == nil || version.TemplateID != templateID {
		return nil, nil
	}
	return version, nil
}

func (r *fakeTemplateRepo) Create(_ context.Context, template *db.BunFormTemplate, schema string) error {
	version := &db.BunFormTemplateVersion{
		ID: "version-1", TemplateID: template.ID, Version: 1, SchemaJSON: json.RawMessage(schema), Status: "draft",
	}
	template.DraftVersionID = &version.ID
	r.templates[template.ID] = template
	r.versions[version.ID] = version
	return nil
}

func (r *fakeTemplateRepo) SaveDraft(_ context.Context, tenantID, branchID string, template *db.BunFormTemplate, schema string, actorID *string) error {
	current := r.templates[template.ID]
	if current == nil || current.TenantID != tenantID || current.BranchID != branchID {
		return fmt.Errorf("template not found")
	}
	if current.DraftVersionID == nil {
		latest := 0
		for _, version := range r.versions {
			if version.TemplateID == current.ID && version.Version > latest {
				latest = version.Version
			}
		}
		version := &db.BunFormTemplateVersion{
			ID: "version-new", TemplateID: current.ID, Version: latest + 1, Status: "draft", CreatedBy: actorID,
		}
		current.DraftVersionID = &version.ID
		r.versions[version.ID] = version
	}
	draft := r.versions[*current.DraftVersionID]
	draft.SchemaJSON = json.RawMessage(schema)
	current.Title = template.Title
	current.TemplateType = template.TemplateType
	current.AppointmentTypeID = template.AppointmentTypeID
	current.DisciplineID = template.DisciplineID
	current.Status = "draft"
	return nil
}

func (r *fakeTemplateRepo) Publish(_ context.Context, tenantID, branchID, id, expectedVersionID, expectedSchema string) error {
	template := r.templates[id]
	if template == nil || template.TenantID != tenantID || template.BranchID != branchID {
		return fmt.Errorf("template not found")
	}
	if template.DraftVersionID == nil || *template.DraftVersionID != expectedVersionID {
		return fmt.Errorf("there is no draft to publish")
	}
	version := r.versions[*template.DraftVersionID]
	if string(version.SchemaJSON) != expectedSchema {
		return fmt.Errorf("draft changed while publishing")
	}
	version.Status = "published"
	now := time.Now()
	version.PublishedAt = &now
	template.PublishedVersionID = template.DraftVersionID
	template.DraftVersionID = nil
	template.Status = "published"
	return nil
}

func (r *fakeTemplateRepo) Archive(_ context.Context, tenantID, branchID, id string) error {
	template := r.templates[id]
	if template == nil || template.TenantID != tenantID || template.BranchID != branchID {
		return fmt.Errorf("template not found")
	}
	template.Status = "archived"
	return nil
}

func (r *fakeTemplateRepo) CreateSubmission(_ context.Context, submission *db.BunFormSubmission) error {
	r.submissions = append(r.submissions, submission)
	return nil
}

func (r *fakeTemplateRepo) FindSubmission(_ context.Context, tenantID, branchID, id string) (*db.BunFormSubmission, error) {
	for _, submission := range r.submissions {
		if submission.ID == id && submission.TenantID == tenantID && submission.BranchID == branchID {
			return submission, nil
		}
	}
	return nil, nil
}

func (r *fakeTemplateRepo) ListSubmissionsByContext(_ context.Context, tenantID, branchID, contextType, contextID string) ([]*repository.SubmissionRow, error) {
	rows := []*repository.SubmissionRow{}
	for _, submission := range r.submissions {
		if submission.TenantID != tenantID || submission.BranchID != branchID {
			continue
		}
		if submission.ContextType == nil || *submission.ContextType != contextType {
			continue
		}
		if submission.ContextID == nil || *submission.ContextID != contextID {
			continue
		}
		template := r.templates[submission.TemplateID]
		version := r.versions[submission.TemplateVersionID]
		if template == nil || version == nil {
			continue
		}
		title := submission.TemplateTitle
		if title == "" {
			title = template.Title
		}
		schema := submission.SchemaJSON
		if len(schema) == 0 {
			schema = version.SchemaJSON
		}
		rows = append(rows, &repository.SubmissionRow{
			ID:                submission.ID,
			TemplateID:        submission.TemplateID,
			TemplateTitle:     title,
			TemplateVersion:   version.Version,
			TemplateVersionID: submission.TemplateVersionID,
			SchemaJSON:        schema,
			ValuesJSON:        submission.ValuesJSON,
			CreatedAt:         submission.CreatedAt,
		})
	}
	return rows, nil
}

func newTestService(repo *fakeTemplateRepo) *TemplateService {
	return NewTemplateService(repo, func(context.Context, string) error { return nil }, func(context.Context) error { return nil })
}

func testContext() context.Context {
	ctx := sharedctx.SetUserID(context.Background(), "user-1")
	ctx = sharedctx.SetTenantID(ctx, "tenant-1")
	return sharedctx.SetBranchID(ctx, "branch-1")
}

const conditionalSchema = `{
  "schemaVersion": 1,
  "components": [
    {"id":"reason","key":"reason","type":"shortText","label":"Reason","helpText":"","width":12,"required":true,"options":[]},
    {"id":"details","key":"details","type":"singleChoice","label":"Details","helpText":"","width":12,"required":false,"options":[{"label":"Yes","value":"yes"},{"label":"No","value":"no"}],"requiredWhen":{"fieldId":"reason","operator":"isFilled"}}
  ]
}`

const minimalSchema = `{
  "schemaVersion": 1,
  "components": [
    {"id":"name","key":"name","type":"shortText","label":"Name","width":12,"required":false,"options":[]}
  ]
}`

func TestTemplateLifecycleKeepsPublishedVersionWhileSavingDraft(t *testing.T) {
	repo := newFakeTemplateRepo()
	svc := newTestService(repo)
	ctx := testContext()

	created, err := svc.Create(ctx, "  Intake  ", "intake", nil, nil, minimalSchema)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.Title != "Intake" || created.Status != "draft" || created.Version != 1 {
		t.Fatalf("unexpected created template: %+v", created)
	}

	published, err := svc.Publish(ctx, created.ID)
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if published.Status != "published" || published.Version != 1 {
		t.Fatalf("unexpected published template: %+v", published)
	}
	firstPublishedID := repo.templates[created.ID].PublishedVersionID

	draft, err := svc.Save(ctx, created.ID, "Intake update", "intake", nil, nil, minimalSchema)
	if err != nil {
		t.Fatalf("Save draft: %v", err)
	}
	if draft.Status != "draft" || draft.Version != 2 {
		t.Fatalf("unexpected saved draft: %+v", draft)
	}
	current := repo.templates[created.ID]
	if current.PublishedVersionID == nil || *current.PublishedVersionID != *firstPublishedID {
		t.Fatal("saving draft replaced the currently published version")
	}
	if repo.versions[*firstPublishedID].Status != "published" {
		t.Fatal("previous published version was modified")
	}
}

func TestCreateRejectsDisciplineWithoutService(t *testing.T) {
	repo := newFakeTemplateRepo()
	svc := newTestService(repo)
	ctx := testContext()
	disciplineID := "discipline-1"

	_, err := svc.Create(ctx, "Assessment", "assessment", nil, &disciplineID, minimalSchema)
	if err == nil || !strings.Contains(err.Error(), "choose a service") {
		t.Fatalf("Create() error = %v, want service-required error", err)
	}
}

func TestCreatePassesServiceScopeToValidator(t *testing.T) {
	repo := newFakeTemplateRepo()
	svc := newTestService(repo)
	ctx := testContext()
	appointmentTypeID := "type-1"
	disciplineID := "discipline-1"
	called := false
	svc.ValidateService = func(_ context.Context, gotType string, gotDiscipline *string) error {
		called = true
		if gotType != appointmentTypeID || gotDiscipline == nil || *gotDiscipline != disciplineID {
			t.Fatalf("validator got type %q discipline %v", gotType, gotDiscipline)
		}
		return nil
	}

	created, err := svc.Create(ctx, "Assessment", "assessment", &appointmentTypeID, &disciplineID, minimalSchema)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if !called {
		t.Fatal("service scope validator was not called")
	}
	if created.AppointmentTypeID == nil || *created.AppointmentTypeID != appointmentTypeID {
		t.Fatalf("appointment type not stored: %+v", created)
	}
	if created.DisciplineID == nil || *created.DisciplineID != disciplineID {
		t.Fatalf("discipline not stored: %+v", created)
	}
}

func TestListSubmissionsByAppointmentReturnsLatestFormAndValues(t *testing.T) {
	repo := newFakeTemplateRepo()
	svc := newTestService(repo)
	ctx := testContext()
	template, err := svc.Create(ctx, "Occupational Therapy", "assessment", nil, nil, minimalSchema)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := svc.Publish(ctx, template.ID); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	appointmentID := "b0000000-0006-4000-8000-000000000001"
	contextType := "appointment"
	if _, err := svc.Submit(ctx, template.ID, `{"name":"Gait steady"}`, &contextType, &appointmentID, nil); err != nil {
		t.Fatalf("Submit: %v", err)
	}

	submissions, err := svc.ListSubmissionsByAppointment(ctx, appointmentID)
	if err != nil {
		t.Fatalf("ListSubmissionsByAppointment: %v", err)
	}
	if len(submissions) != 1 {
		t.Fatalf("got %d submissions, want 1", len(submissions))
	}
	got := submissions[0]
	if got.TemplateTitle != "Occupational Therapy" || got.TemplateVersion != 1 {
		t.Fatalf("unexpected template metadata: %+v", got)
	}
	if got.Values != `{"name":"Gait steady"}` || got.Schema == "" {
		t.Fatalf("unexpected form payload: %+v", got)
	}

	if _, err := svc.ListSubmissionsByAppointment(ctx, "not-a-uuid"); err == nil {
		t.Fatal("expected invalid appointment IDs to be rejected")
	}
}

func TestSubmitValidatesConditionalRequiredAndChoiceAnswers(t *testing.T) {
	repo := newFakeTemplateRepo()
	svc := newTestService(repo)
	ctx := testContext()
	template, err := svc.Create(ctx, "Assessment", "assessment", nil, nil, conditionalSchema)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := svc.Publish(ctx, template.ID); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	if _, err := svc.Submit(ctx, template.ID, `{"reason":"review"}`, nil, nil, nil); err == nil {
		t.Fatal("expected conditional required field to be enforced")
	}
	if _, err := svc.Submit(ctx, template.ID, `{"reason":"review","details":"other"}`, nil, nil, nil); err == nil {
		t.Fatal("expected unknown choice to be rejected")
	}
	submission, err := svc.Submit(ctx, template.ID, `{"reason":"review","details":"yes"}`, nil, nil, nil)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if len(repo.submissions) != 1 || submission.TemplateVersionID != *repo.templates[template.ID].PublishedVersionID {
		t.Fatalf("submission did not reference its published version: %+v", submission)
	}
	if repo.submissions[0].BranchID != "branch-1" || repo.submissions[0].TenantID != "tenant-1" {
		t.Fatal("submission did not use active tenant and branch scope")
	}
}

func TestCreateRejectsDuplicateKeysAndInvalidConditions(t *testing.T) {
	tests := []struct {
		name   string
		schema string
	}{
		{
			name: "duplicate keys",
			schema: `{"schemaVersion":1,"components":[
				{"id":"one","key":"answer","type":"shortText","label":"One","width":12},
				{"id":"two","key":"answer","type":"shortText","label":"Two","width":12}
			]}`,
		},
		{
			name: "missing condition target",
			schema: `{"schemaVersion":1,"components":[
				{"id":"one","key":"answer","type":"shortText","label":"One","width":12,"requiredWhen":{"fieldId":"missing","operator":"isFilled"}}
			]}`,
		},
		{
			name: "unsupported width",
			schema: `{"schemaVersion":1,"components":[
				{"id":"one","key":"answer","type":"shortText","label":"One","width":5}
			]}`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			svc := newTestService(newFakeTemplateRepo())
			if _, err := svc.Create(testContext(), "Form", "other", nil, nil, test.schema); err == nil {
				t.Fatal("expected invalid schema to be rejected")
			}
		})
	}
}

func TestSchemaAcceptsThirdWidthsAndMultiColumnChoices(t *testing.T) {
	svc := newTestService(newFakeTemplateRepo())
	schema := `{"schemaVersion":1,"components":[
		{"id":"one","key":"one","type":"shortText","label":"One","width":4},
		{"id":"two","key":"two","type":"shortText","label":"Two","width":8},
		{"id":"three","key":"three","type":"multipleChoice","label":"Three","width":12,"options":[{"label":"A","value":"a"}]}
	]}`
	if _, err := svc.Create(testContext(), "Form", "other", nil, nil, schema); err != nil {
		t.Fatalf("Create: %v", err)
	}
}

func TestSchemaAcceptsSeparatorAndNumberRules(t *testing.T) {
	svc := newTestService(newFakeTemplateRepo())
	schema := `{"schemaVersion":1,"components":[
		{"id":"one","key":"one","type":"separator","label":"Separator","width":12},
		{"id":"two","key":"count","type":"number","label":"Count","width":6,"validation":{"min":0,"max":10,"step":2,"isDecimal":false}},
		{"id":"three","key":"score","type":"number","label":"Score","width":6,"validation":{"min":-5.5,"max":5.5,"isDecimal":true,"decimals":2}}
	]}`
	if _, err := svc.Create(testContext(), "Form", "other", nil, nil, schema); err != nil {
		t.Fatalf("Create: %v", err)
	}
}

func TestCreateRejectsInvalidNumberRules(t *testing.T) {
	tests := []struct {
		name   string
		schema string
	}{
		{
			name: "minimum above maximum",
			schema: `{"schemaVersion":1,"components":[
				{"id":"one","key":"count","type":"number","label":"Count","width":12,"validation":{"min":10,"max":1}}
			]}`,
		},
		{
			name: "non positive increment",
			schema: `{"schemaVersion":1,"components":[
				{"id":"one","key":"count","type":"number","label":"Count","width":12,"validation":{"step":0}}
			]}`,
		},
		{
			name: "too many decimal places",
			schema: `{"schemaVersion":1,"components":[
				{"id":"one","key":"count","type":"number","label":"Count","width":12,"validation":{"isDecimal":true,"decimals":12}}
			]}`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			svc := newTestService(newFakeTemplateRepo())
			if _, err := svc.Create(testContext(), "Form", "other", nil, nil, test.schema); err == nil {
				t.Fatal("expected invalid number rules to be rejected")
			}
		})
	}
}

func TestSubmitValidatesNumberRules(t *testing.T) {
	repo := newFakeTemplateRepo()
	svc := newTestService(repo)
	ctx := testContext()
	schema := `{"schemaVersion":1,"components":[
		{"id":"one","key":"count","type":"number","label":"Count","width":6,"validation":{"min":0,"max":10,"step":2}},
		{"id":"two","key":"score","type":"number","label":"Score","width":6,"validation":{"isDecimal":true,"decimals":1}}
	]}`
	template, err := svc.Create(ctx, "Form", "other", nil, nil, schema)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := svc.Publish(ctx, template.ID); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	invalid := []string{
		`{"count":3}`,
		`{"count":2.5}`,
		`{"count":12}`,
		`{"count":-2}`,
		`{"count":4,"score":3.14}`,
	}
	for _, values := range invalid {
		if _, err := svc.Submit(ctx, template.ID, values, nil, nil, nil); err == nil {
			t.Fatalf("expected %s to be rejected", values)
		}
	}
	if _, err := svc.Submit(ctx, template.ID, `{"count":4,"score":3.5}`, nil, nil, nil); err != nil {
		t.Fatalf("Submit: %v", err)
	}
}

func TestConditionsSupportSeveralAnswersAndHiddenItems(t *testing.T) {
	repo := newFakeTemplateRepo()
	svc := newTestService(repo)
	ctx := testContext()
	schema := `{"schemaVersion":1,"components":[
		{"id":"one","key":"one","type":"shortText","label":"One","width":12},
		{"id":"two","key":"two","type":"shortText","label":"Two","width":12},
		{"id":"required","key":"required","type":"shortText","label":"Required","width":12,
			"requiredWhen":{"fieldIds":["one","two"],"operator":"isFilled","mode":"all"}},
		{"id":"anyRequired","key":"any_required","type":"shortText","label":"Any required","width":12,
			"requiredWhen":{"fieldIds":["one","two"],"operator":"isFilled","mode":"any"}},
		{"id":"hidden","key":"hidden","type":"shortText","label":"Hidden","width":12,"required":true,
			"requiredWhen":{"fieldIds":["one"],"operator":"isFilled","onlyShowWhenSatisfied":true}}
	]}`
	template, err := svc.Create(ctx, "Form", "other", nil, nil, schema)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := svc.Publish(ctx, template.ID); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	if _, err := svc.Submit(ctx, template.ID, `{"one":"a"}`, nil, nil, nil); err == nil {
		t.Fatal("expected every-answer conditions to make the item required")
	}
	if _, err := svc.Submit(ctx, template.ID, `{"one":"a","two":"b"}`, nil, nil, nil); err == nil {
		t.Fatal("expected the required item to still be enforced")
	}
	if _, err := svc.Submit(ctx, template.ID, `{"one":"a","two":"b","required":"x","any_required":"z"}`, nil, nil, nil); err == nil {
		t.Fatal("expected the hidden required item to be enforced once it is shown")
	}
	if _, err := svc.Submit(ctx, template.ID, `{"one":"a","two":"b","required":"x","any_required":"z","hidden":"y"}`, nil, nil, nil); err != nil {
		t.Fatalf("Submit: %v", err)
	}
}

func TestConditionsSupportComparisons(t *testing.T) {
	repo := newFakeTemplateRepo()
	svc := newTestService(repo)
	ctx := testContext()
	schema := `{"schemaVersion":1,"components":[
		{"id":"age","key":"age","type":"number","label":"Age","width":12},
		{"id":"mood","key":"mood","type":"dropdown","label":"Mood","width":12,"options":[{"label":"Low","value":"low"},{"label":"High","value":"high"}]},
		{"id":"notes","key":"notes","type":"shortText","label":"Notes","width":12},
		{"id":"followUp","key":"follow_up","type":"shortText","label":"Follow up","width":12,
			"condition":{"rules":[
				{"fieldId":"age","operator":"greaterThanOrEqual","value":18},
				{"fieldId":"mood","operator":"is","value":"high"}
			],"mode":"all"}},
		{"id":"range","key":"range_text","type":"shortText","label":"Range","width":12,
			"condition":{"rules":[
				{"fieldId":"age","operator":"greaterThanOrEqual","value":10},
				{"fieldId":"age","operator":"lessThan","value":20}
			],"mode":"all"}},
		{"id":"risk","key":"risk","type":"shortText","label":"Risk","width":12,
			"condition":{"rules":[
				{"fieldId":"notes","operator":"contains","value":"risk"}
			],"mode":"any","onlyShowWhenSatisfied":true},"required":true}
	]}`
	template, err := svc.Create(ctx, "Form", "other", nil, nil, schema)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := svc.Publish(ctx, template.ID); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	for _, values := range []string{
		`{"age":5,"mood":"high"}`,
		`{"age":17,"mood":"high","range_text":"x"}`,
		`{"age":25,"mood":"low"}`,
	} {
		if _, err := svc.Submit(ctx, template.ID, values, nil, nil, nil); err != nil {
			t.Fatalf("%s should not require follow up: %v", values, err)
		}
	}
	if _, err := svc.Submit(ctx, template.ID, `{"age":25,"mood":"high"}`, nil, nil, nil); err == nil {
		t.Fatal("expected comparisons to make the item required")
	}
	if _, err := svc.Submit(ctx, template.ID, `{"age":12,"mood":"high","follow_up":"x"}`, nil, nil, nil); err == nil {
		t.Fatal("expected the range comparison to require its item")
	}
	if _, err := svc.Submit(ctx, template.ID, `{"age":12,"mood":"high","range_text":"x"}`, nil, nil, nil); err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if _, err := svc.Submit(ctx, template.ID, `{"notes":"high risk"}`, nil, nil, nil); err == nil {
		t.Fatal("expected contains to show the required item")
	}
	if _, err := svc.Submit(ctx, template.ID, `{"notes":"high risk","risk":"x"}`, nil, nil, nil); err != nil {
		t.Fatalf("Submit: %v", err)
	}
}

func TestConditionsMatchSeveralChoices(t *testing.T) {
	repo := newFakeTemplateRepo()
	svc := newTestService(repo)
	ctx := testContext()
	schema := `{"schemaVersion":1,"components":[
		{"id":"choices","key":"choices","type":"multipleChoice","label":"Choices","width":12,
			"options":[{"label":"A","value":"a"},{"label":"B","value":"b"},{"label":"C","value":"c"}]},
		{"id":"either","key":"either","type":"shortText","label":"Either","width":12,
			"condition":{"rules":[{"fieldId":"choices","operator":"is","value":["a","b"]}]}},
		{"id":"neither","key":"neither","type":"shortText","label":"Neither","width":12,
			"condition":{"rules":[{"fieldId":"choices","operator":"isNot","value":["a","b"]}]}}
	]}`
	template, err := svc.Create(ctx, "Form", "other", nil, nil, schema)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := svc.Publish(ctx, template.ID); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	if _, err := svc.Submit(ctx, template.ID, `{"choices":["b"]}`, nil, nil, nil); err == nil {
		t.Fatal("expected a listed answer to require its item")
	}
	if _, err := svc.Submit(ctx, template.ID, `{"choices":["c"]}`, nil, nil, nil); err == nil {
		t.Fatal("expected a missing answer to require the not-included item")
	}
	if _, err := svc.Submit(ctx, template.ID, `{"choices":["a","c"],"either":"x"}`, nil, nil, nil); err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if _, err := svc.Submit(ctx, template.ID, `{"choices":["c"],"neither":"x"}`, nil, nil, nil); err != nil {
		t.Fatalf("Submit: %v", err)
	}
}

func TestConditionsSupportBetween(t *testing.T) {
	repo := newFakeTemplateRepo()
	svc := newTestService(repo)
	ctx := testContext()
	schema := `{"schemaVersion":1,"components":[
		{"id":"age","key":"age","type":"number","label":"Age","width":12},
		{"id":"range","key":"range_text","type":"shortText","label":"Range","width":12,
			"condition":{"rules":[{"fieldId":"age","operator":"between","value":[10,20]}]}},
		{"id":"wide","key":"wide","type":"shortText","label":"Wide","width":12,
			"condition":{"rules":[{"fieldId":"age","operator":"between","value":[20,10]}]}}
	]}`
	template, err := svc.Create(ctx, "Form", "other", nil, nil, schema)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := svc.Publish(ctx, template.ID); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	for _, values := range []string{`{"age":9}`, `{"age":21}`} {
		if _, err := svc.Submit(ctx, template.ID, values, nil, nil, nil); err != nil {
			t.Fatalf("%s should not be between: %v", values, err)
		}
	}
	for _, values := range []string{`{"age":10}`, `{"age":15}`, `{"age":20}`} {
		if _, err := svc.Submit(ctx, template.ID, values, nil, nil, nil); err == nil {
			t.Fatalf("%s should be between both ranges", values)
		}
	}
	if _, err := svc.Submit(ctx, template.ID, `{"age":15,"range_text":"x","wide":"y"}`, nil, nil, nil); err != nil {
		t.Fatalf("Submit: %v", err)
	}
}

func TestConditionsSupportDateRangesAndDaysAgo(t *testing.T) {
	repo := newFakeTemplateRepo()
	svc := newTestService(repo)
	ctx := testContext()
	isoDaysAgo := func(days int) string {
		return time.Now().UTC().AddDate(0, 0, -days).Format("2006-01-02")
	}
	schema := fmt.Sprintf(`{"schemaVersion":1,"components":[
		{"id":"visit","key":"visit","type":"date","label":"Visit","width":12},
		{"id":"range","key":"range_text","type":"shortText","label":"Range","width":12,
			"condition":{"rules":[{"fieldId":"visit","operator":"between","value":["%s","%s"]}]}},
		{"id":"old","key":"old_text","type":"shortText","label":"Old","width":12,
			"condition":{"rules":[{"fieldId":"visit","operator":"daysAgoOver","value":7}]}},
		{"id":"recent","key":"recent_text","type":"shortText","label":"Recent","width":12,
			"condition":{"rules":[{"fieldId":"visit","operator":"daysAgoUnder","value":7}]}}
	]}`, isoDaysAgo(20), isoDaysAgo(5))
	template, err := svc.Create(ctx, "Form", "other", nil, nil, schema)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := svc.Publish(ctx, template.ID); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	cases := []struct {
		days  int
		error bool
	}{
		{10, true},
		{2, true},
		{30, true},
	}
	for _, test := range cases {
		values := fmt.Sprintf(`{"visit":%q}`, isoDaysAgo(test.days))
		if _, err := svc.Submit(ctx, template.ID, values, nil, nil, nil); (err != nil) != test.error {
			t.Fatalf("%d days ago: expected error=%v, got %v", test.days, test.error, err)
		}
	}
	if _, err := svc.Submit(ctx, template.ID, fmt.Sprintf(`{"visit":%q,"range_text":"x","old_text":"y"}`, isoDaysAgo(10)), nil, nil, nil); err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if _, err := svc.Submit(ctx, template.ID, fmt.Sprintf(`{"visit":%q,"recent_text":"z"}`, isoDaysAgo(2)), nil, nil, nil); err != nil {
		t.Fatalf("Submit: %v", err)
	}
}

func TestCreateValidatesDefaultValues(t *testing.T) {
	valid := `{"schemaVersion":1,"components":[
		{"id":"text","key":"text","type":"shortText","label":"Text","width":12,"defaultValue":"hello"},
		{"id":"age","key":"age","type":"number","label":"Age","width":12,"validation":{"min":0,"max":10},"defaultValue":5},
		{"id":"choice","key":"choice","type":"dropdown","label":"Choice","width":12,
			"options":[{"label":"A","value":"a"},{"label":"B","value":"b"}],"defaultValue":"a"},
		{"id":"many","key":"many","type":"multipleChoice","label":"Many","width":12,
			"options":[{"label":"A","value":"a"},{"label":"B","value":"b"}],"defaultValue":["a","b"]},
		{"id":"agree","key":"agree","type":"checkbox","label":"Agree","width":12,"defaultValue":"Yes"}
	]}`
	if _, err := newTestService(newFakeTemplateRepo()).Create(testContext(), "Form", "other", nil, nil, valid); err != nil {
		t.Fatalf("Create: %v", err)
	}
	invalid := map[string]string{
		"unknown choice": `{"schemaVersion":1,"components":[
			{"id":"choice","key":"choice","type":"dropdown","label":"Choice","width":12,
				"options":[{"label":"A","value":"a"}],"defaultValue":"missing"}
		]}`,
		"number above maximum": `{"schemaVersion":1,"components":[
			{"id":"age","key":"age","type":"number","label":"Age","width":12,"validation":{"min":0,"max":10},"defaultValue":99}
		]}`,
		"wrong type": `{"schemaVersion":1,"components":[
			{"id":"text","key":"text","type":"shortText","label":"Text","width":12,"defaultValue":5}
		]}`,
	}
	for name, schema := range invalid {
		t.Run(name, func(t *testing.T) {
			if _, err := newTestService(newFakeTemplateRepo()).Create(testContext(), "Form", "other", nil, nil, schema); err == nil {
				t.Fatal("expected invalid default value to be rejected")
			}
		})
	}
}

func TestCreateRejectsInvalidConditions(t *testing.T) {
	tests := []struct {
		name   string
		schema string
	}{
		{
			name: "missing condition target",
			schema: `{"schemaVersion":1,"components":[
				{"id":"one","key":"one","type":"shortText","label":"One","width":12,"requiredWhen":{"fieldIds":["missing"],"operator":"isFilled"}}
			]}`,
		},
		{
			name: "number comparison without a value",
			schema: `{"schemaVersion":1,"components":[
				{"id":"one","key":"one","type":"number","label":"One","width":12},
				{"id":"two","key":"two","type":"shortText","label":"Two","width":12,"requiredWhen":{"rules":[{"fieldId":"one","operator":"greaterThan"}]}}
			]}`,
		},
		{
			name: "unsupported comparison",
			schema: `{"schemaVersion":1,"components":[
				{"id":"one","key":"one","type":"number","label":"One","width":12},
				{"id":"two","key":"two","type":"shortText","label":"Two","width":12,"requiredWhen":{"rules":[{"fieldId":"one","operator":"between","value":2}]}}
			]}`,
		},
		{
			name: "unknown choice value",
			schema: `{"schemaVersion":1,"components":[
				{"id":"one","key":"one","type":"dropdown","label":"One","width":12,"options":[{"label":"A","value":"a"}]},
				{"id":"two","key":"two","type":"shortText","label":"Two","width":12,"requiredWhen":{"rules":[{"fieldId":"one","operator":"is","value":"missing"}]}}
			]}`,
		},
		{
			name: "several values on a single choice",
			schema: `{"schemaVersion":1,"components":[
				{"id":"one","key":"one","type":"dropdown","label":"One","width":12,"options":[{"label":"A","value":"a"},{"label":"B","value":"b"}]},
				{"id":"two","key":"two","type":"shortText","label":"Two","width":12,"condition":{"rules":[{"fieldId":"one","operator":"is","value":["a","b"]}]}}
			]}`,
		},
		{
			name: "date range with one date",
			schema: `{"schemaVersion":1,"components":[
				{"id":"one","key":"one","type":"date","label":"One","width":12},
				{"id":"two","key":"two","type":"shortText","label":"Two","width":12,"condition":{"rules":[{"fieldId":"one","operator":"between","value":["2026-01-01"]}]}}
			]}`,
		},
		{
			name: "days ago without a number",
			schema: `{"schemaVersion":1,"components":[
				{"id":"one","key":"one","type":"date","label":"One","width":12},
				{"id":"two","key":"two","type":"shortText","label":"Two","width":12,"condition":{"rules":[{"fieldId":"one","operator":"daysAgoOver"}]}}
			]}`,
		},
		{
			name: "empty choose-many values",
			schema: `{"schemaVersion":1,"components":[
				{"id":"one","key":"one","type":"multipleChoice","label":"One","width":12,"options":[{"label":"A","value":"a"}]},
				{"id":"two","key":"two","type":"shortText","label":"Two","width":12,"condition":{"rules":[{"fieldId":"one","operator":"is","value":[]}]}}
			]}`,
		},
		{
			name: "unknown choose-many value",
			schema: `{"schemaVersion":1,"components":[
				{"id":"one","key":"one","type":"multipleChoice","label":"One","width":12,"options":[{"label":"A","value":"a"}]},
				{"id":"two","key":"two","type":"shortText","label":"Two","width":12,"condition":{"rules":[{"fieldId":"one","operator":"is","value":["a","missing"]}]}}
			]}`,
		},
		{
			name: "unsupported match",
			schema: `{"schemaVersion":1,"components":[
				{"id":"one","key":"one","type":"shortText","label":"One","width":12},
				{"id":"two","key":"two","type":"shortText","label":"Two","width":12,"requiredWhen":{"fieldIds":["one"],"operator":"isFilled","mode":"some"}}
			]}`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			svc := newTestService(newFakeTemplateRepo())
			if _, err := svc.Create(testContext(), "Form", "other", nil, nil, test.schema); err == nil {
				t.Fatal("expected invalid condition to be rejected")
			}
		})
	}
}

func TestAdminActionsRequireAuthorization(t *testing.T) {
	svc := NewTemplateService(newFakeTemplateRepo(), func(context.Context, string) error {
		return fmt.Errorf("forbidden")
	}, func(context.Context) error { return nil })
	if _, err := svc.Create(testContext(), "Form", "other", nil, nil, `{"schemaVersion":1,"components":[]}`); err == nil {
		t.Fatal("expected create to require template write permission")
	}
}

func TestSubmitRequiresActiveBranchMembershipAndConsistentContext(t *testing.T) {
	repo := newFakeTemplateRepo()
	allowedAdmin := func(context.Context, string) error { return nil }
	svc := NewTemplateService(repo, allowedAdmin, func(context.Context) error {
		return fmt.Errorf("branch membership required")
	})
	template, err := svc.Create(testContext(), "Form", "other", nil, nil, minimalSchema)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := svc.Publish(testContext(), template.ID); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if _, err := svc.Submit(testContext(), template.ID, `{}`, nil, nil, nil); err == nil {
		t.Fatal("expected submission to require active branch membership")
	}

	svc = newTestService(repo)
	if _, err := svc.Submit(testContext(), template.ID, `{}`, strPtr("patient"), nil, nil); err == nil {
		t.Fatal("expected context type and ID to be provided together")
	}
	if _, err := svc.Submit(testContext(), template.ID, `{}`, strPtr("patient"), strPtr("not-a-uuid"), nil); err == nil {
		t.Fatal("expected context ID to be validated")
	}
}

const upgradeSchemaV1 = `{
  "schemaVersion": 1,
  "components": [
    {"id":"name","key":"name","type":"shortText","label":"Name","width":12,"required":true,"options":[]},
    {"id":"mood","key":"mood","type":"singleChoice","label":"Mood","width":12,"required":false,"options":[{"label":"Low","value":"low"},{"label":"High","value":"high"}]}
  ]
}`

const upgradeSchemaV2 = `{
  "schemaVersion": 1,
  "components": [
    {"id":"name","key":"name","type":"shortText","label":"Name","width":12,"required":true,"options":[]},
    {"id":"mood","key":"mood","type":"dropdown","label":"Mood","width":12,"required":false,"options":[{"label":"Low","value":"low"},{"label":"High","value":"high"},{"label":"Ok","value":"ok"}]},
    {"id":"risk","key":"risk","type":"shortText","label":"Risk","width":12,"required":true,"options":[]}
  ]
}`

func publishVersionTwo(t *testing.T, svc *TemplateService, ctx context.Context, templateID, schema string) {
	t.Helper()
	if _, err := svc.Save(ctx, templateID, "Follow-up form", "other", nil, nil, schema); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, err := svc.Publish(ctx, templateID); err != nil {
		t.Fatalf("Publish v2: %v", err)
	}
}

func TestSubmissionSnapshotSurvivesTemplateEdits(t *testing.T) {
	repo := newFakeTemplateRepo()
	svc := newTestService(repo)
	ctx := testContext()
	appointmentID := "11111111-1111-4111-8111-111111111111"

	created, err := svc.Create(ctx, "Intake", "other", nil, nil, minimalSchema)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := svc.Publish(ctx, created.ID); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	submission, err := svc.Submit(ctx, created.ID, `{"name":"Ana"}`, strPtr("appointment"), &appointmentID, nil)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}

	// Rename and change the layout, then publish version 2.
	publishVersionTwo(t, svc, ctx, created.ID, upgradeSchemaV2)

	views, err := svc.ListSubmissionsByAppointment(ctx, appointmentID)
	if err != nil {
		t.Fatalf("ListSubmissionsByAppointment: %v", err)
	}
	if len(views) != 1 {
		t.Fatalf("expected 1 submission, got %d", len(views))
	}
	view := views[0]
	if view.TemplateTitle != "Intake" {
		t.Fatalf("expected the saved title snapshot, got %q", view.TemplateTitle)
	}
	if view.TemplateVersion != 1 {
		t.Fatalf("expected version 1, got %d", view.TemplateVersion)
	}
	if view.TemplateVersionID != submission.TemplateVersionID {
		t.Fatalf("expected pinned version %q, got %q", submission.TemplateVersionID, view.TemplateVersionID)
	}
	if view.Schema != minimalSchema {
		t.Fatalf("expected the saved layout snapshot, got %s", view.Schema)
	}
	if view.Values != `{"name":"Ana"}` {
		t.Fatalf("expected saved answers, got %s", view.Values)
	}
}

func TestSubmitCanKeepAnsweringAnOlderPublishedVersion(t *testing.T) {
	repo := newFakeTemplateRepo()
	svc := newTestService(repo)
	ctx := testContext()

	created, err := svc.Create(ctx, "Intake", "other", nil, nil, upgradeSchemaV1)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := svc.Publish(ctx, created.ID); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	oldVersionID := "version-1"
	publishVersionTwo(t, svc, ctx, created.ID, upgradeSchemaV2)

	// The old layout has no required "risk" question, so a pinned save works.
	submission, err := svc.Submit(ctx, created.ID, `{"name":"Ana"}`, nil, nil, &oldVersionID)
	if err != nil {
		t.Fatalf("pinned Submit: %v", err)
	}
	if submission.TemplateVersionID != oldVersionID {
		t.Fatalf("expected the pinned version, got %q", submission.TemplateVersionID)
	}
	if _, err := svc.Submit(ctx, created.ID, `{"name":"Ana"}`, nil, nil, nil); err == nil {
		t.Fatal("expected the latest version to require the new question")
	}
}

func TestUpgradeSubmissionAsksForNewRequiredAnswers(t *testing.T) {
	repo := newFakeTemplateRepo()
	svc := newTestService(repo)
	ctx := testContext()

	created, err := svc.Create(ctx, "Intake", "other", nil, nil, upgradeSchemaV1)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := svc.Publish(ctx, created.ID); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	submission, err := svc.Submit(ctx, created.ID, `{"name":"Ana","mood":"high"}`, nil, nil, nil)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	publishVersionTwo(t, svc, ctx, created.ID, upgradeSchemaV2)

	needsValues, err := svc.UpgradeSubmission(ctx, submission.ID, nil)
	if err != nil {
		t.Fatalf("UpgradeSubmission: %v", err)
	}
	if needsValues.Status != UpgradeNeedsValues {
		t.Fatalf("expected NEEDS_VALUES, got %q", needsValues.Status)
	}
	if needsValues.Version != 2 {
		t.Fatalf("expected version 2, got %d", needsValues.Version)
	}
	if strings.Join(needsValues.MissingKeys, ",") != "risk" {
		t.Fatalf("expected risk to be missing, got %v", needsValues.MissingKeys)
	}
	if strings.Join(needsValues.RemovedKeys, ",") != "mood" {
		t.Fatalf("expected the changed answer type to be dropped, got %v", needsValues.RemovedKeys)
	}
	var carried map[string]any
	if err := json.Unmarshal([]byte(needsValues.Values), &carried); err != nil {
		t.Fatalf("carried values are not JSON: %v", err)
	}
	if carried["name"] != "Ana" || carried["mood"] != nil {
		t.Fatalf("unexpected carried values: %v", carried)
	}
	if len(repo.submissions) != 1 {
		t.Fatalf("expected no new submission yet, got %d", len(repo.submissions))
	}

	answer := `{"name":"Ana","risk":"low"}`
	updated, err := svc.UpgradeSubmission(ctx, submission.ID, &answer)
	if err != nil {
		t.Fatalf("UpgradeSubmission with answers: %v", err)
	}
	if updated.Status != UpgradeUpdated || updated.Version != 2 {
		t.Fatalf("expected an updated v2 submission, got %+v", updated)
	}
	if len(repo.submissions) != 2 {
		t.Fatalf("expected the upgraded submission to be appended, got %d", len(repo.submissions))
	}
	if repo.submissions[1].TemplateTitle != "Follow-up form" || repo.submissions[1].TemplateVersionID != "version-new" {
		t.Fatalf("expected the new version snapshot, got %+v", repo.submissions[1])
	}
}

func TestUpgradeSubmissionCarriesCompatibleAnswersWithoutPrompting(t *testing.T) {
	repo := newFakeTemplateRepo()
	svc := newTestService(repo)
	ctx := testContext()

	const compatible = `{
	  "schemaVersion": 1,
	  "components": [
	    {"id":"name","key":"name","type":"longText","label":"Name","width":12,"required":true,"options":[]},
	    {"id":"note","key":"note","type":"shortText","label":"Note","width":12,"required":false,"options":[]}
	  ]
	}`

	created, err := svc.Create(ctx, "Intake", "other", nil, nil, upgradeSchemaV1)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := svc.Publish(ctx, created.ID); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	submission, err := svc.Submit(ctx, created.ID, `{"name":"Ana","mood":"low"}`, nil, nil, nil)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	publishVersionTwo(t, svc, ctx, created.ID, compatible)

	upgraded, err := svc.UpgradeSubmission(ctx, submission.ID, nil)
	if err != nil {
		t.Fatalf("UpgradeSubmission: %v", err)
	}
	if upgraded.Status != UpgradeUpdated {
		t.Fatalf("expected a compatible upgrade, got %+v", upgraded)
	}
	if strings.Join(upgraded.RemovedKeys, ",") != "mood" {
		t.Fatalf("expected mood to be dropped, got %v", upgraded.RemovedKeys)
	}
	var values map[string]any
	if err := json.Unmarshal([]byte(upgraded.Values), &values); err != nil {
		t.Fatalf("upgraded values are not JSON: %v", err)
	}
	if values["name"] != "Ana" || values["mood"] != nil {
		t.Fatalf("unexpected upgraded values: %v", values)
	}
}

func TestUpgradeSubmissionAtLatestVersionCreatesNoDuplicate(t *testing.T) {
	repo := newFakeTemplateRepo()
	svc := newTestService(repo)
	ctx := testContext()

	created, err := svc.Create(ctx, "Intake", "other", nil, nil, minimalSchema)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := svc.Publish(ctx, created.ID); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	submission, err := svc.Submit(ctx, created.ID, `{"name":"Ana"}`, nil, nil, nil)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}

	result, err := svc.UpgradeSubmission(ctx, submission.ID, nil)
	if err != nil {
		t.Fatalf("UpgradeSubmission: %v", err)
	}
	if result.Status != UpgradeUpdated || result.Submission == nil || result.Submission.ID != submission.ID {
		t.Fatalf("expected the existing submission back, got %+v", result)
	}
	if len(repo.submissions) != 1 {
		t.Fatalf("expected no duplicate submission, got %d", len(repo.submissions))
	}
}

func strPtr(value string) *string {
	return &value
}

const patientConditionSchema = `{
  "schemaVersion": 1,
  "components": [
    {"id":"extra","key":"extra","type":"shortText","label":"Extra","width":12,"required":false,"options":[],
     "condition":{"rules":[{"source":"patient","patientField":"sex","operator":"is","value":"female"}],"mode":"all","onlyShowWhenSatisfied":false}},
    {"id":"age_note","key":"age_note","type":"shortText","label":"Age note","width":12,"required":false,"options":[],
     "condition":{"rules":[{"source":"patient","patientField":"age","operator":"between","value":[5,10]}],"mode":"all","onlyShowWhenSatisfied":true}},
    {"id":"required_male","key":"required_male","type":"shortText","label":"Male note","width":12,"required":true,"options":[],
     "condition":{"rules":[{"source":"patient","patientField":"sex","operator":"is","value":"male"}],"mode":"all","onlyShowWhenSatisfied":false}}
  ]
}`

func TestSchemaAcceptsSectionsAndPatientConditions(t *testing.T) {
	repo := newFakeTemplateRepo()
	svc := newTestService(repo)
	ctx := testContext()

	const schema = `{
	  "schemaVersion": 1,
	  "components": [
	    {"id":"profile","key":"profile","type":"section","label":"Profile","helpText":"","width":12,"required":false,"options":[]},
	    {"id":"name","key":"name","type":"shortText","label":"Name","width":12,"required":true,"options":[]},
	    {"id":"profile_end","key":"profile_end","type":"sectionEnd","label":"Section end","helpText":"","width":12,"required":false,"options":[]}
	  ]
	}`
	if _, err := svc.Create(ctx, "With section", "assessment", nil, nil, schema); err != nil {
		t.Fatalf("Create with section: %v", err)
	}
	if _, err := svc.Create(ctx, "With patient rules", "assessment", nil, nil, patientConditionSchema); err != nil {
		t.Fatalf("Create with patient conditions: %v", err)
	}
}

func TestSchemaRejectsInvalidPatientConditions(t *testing.T) {
	svc := newTestService(newFakeTemplateRepo())
	ctx := testContext()

	cases := map[string]string{
		"unknown field":  `{"schemaVersion":1,"components":[{"id":"a","key":"a","type":"shortText","label":"A","width":12,"required":false,"options":[],"condition":{"rules":[{"source":"patient","patientField":"height","operator":"is","value":"tall"}]}}]}`,
		"sex comparison": `{"schemaVersion":1,"components":[{"id":"a","key":"a","type":"shortText","label":"A","width":12,"required":false,"options":[],"condition":{"rules":[{"source":"patient","patientField":"sex","operator":"greaterThan","value":3}]}}]}`,
		"age comparison": `{"schemaVersion":1,"components":[{"id":"a","key":"a","type":"shortText","label":"A","width":12,"required":false,"options":[],"condition":{"rules":[{"source":"patient","patientField":"age","operator":"contains","value":"ten"}]}}]}`,
	}
	for name, schema := range cases {
		if _, err := svc.Create(ctx, name, "assessment", nil, nil, schema); err == nil {
			t.Fatalf("%s: expected the patient condition to be rejected", name)
		}
	}
}

func TestPatientConditionsUsePatientDataWhenSubmitting(t *testing.T) {
	repo := newFakeTemplateRepo()
	svc := newTestService(repo)
	ctx := testContext()

	template, err := svc.Create(ctx, "Patient rules", "assessment", nil, nil, patientConditionSchema)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := svc.Publish(ctx, template.ID); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	appointmentID := "11111111-1111-4111-8111-111111111111"
	contextType := "appointment"
	age := 7
	svc.PatientContext = func(context.Context, string, string) (*PatientContext, error) {
		return &PatientContext{Sex: "female", Age: &age}, nil
	}
	// Female answers see "extra" and "age_note", but patient conditions never
	// make them required while the explicit "required" flag on "required_male"
	// is hidden for this patient.
	if _, err := svc.Submit(ctx, template.ID, `{}`, &contextType, &appointmentID, nil); err != nil {
		t.Fatalf("Submit for a matching female patient: %v", err)
	}
	if _, err := svc.Submit(ctx, template.ID, `{"extra":"ok","age_note":"seen"}`, &contextType, &appointmentID, nil); err != nil {
		t.Fatalf("Submit with patient answers: %v", err)
	}

	svc.PatientContext = func(context.Context, string, string) (*PatientContext, error) {
		return &PatientContext{Sex: "male", Age: &age}, nil
	}
	if _, err := svc.Submit(ctx, template.ID, `{}`, &contextType, &appointmentID, nil); err == nil {
		t.Fatal("expected the explicitly required male question to be required")
	}
	if _, err := svc.Submit(ctx, template.ID, `{"required_male":"ok"}`, &contextType, &appointmentID, nil); err != nil {
		t.Fatalf("Submit for a male patient: %v", err)
	}
}

func TestPatientConditionsHideWhenPatientDataIsUnavailable(t *testing.T) {
	repo := newFakeTemplateRepo()
	svc := newTestService(repo)
	ctx := testContext()

	template, err := svc.Create(ctx, "Patient rules", "assessment", nil, nil, patientConditionSchema)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := svc.Publish(ctx, template.ID); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	// No lookup wired: patient conditions never match, so neither question is
	// required and the hidden item stays hidden.
	if _, err := svc.Submit(ctx, template.ID, `{}`, nil, nil, nil); err != nil {
		t.Fatalf("Submit without patient data: %v", err)
	}
}

func TestMixedConditionsStillRequireAnAnswer(t *testing.T) {
	repo := newFakeTemplateRepo()
	svc := newTestService(repo)
	ctx := testContext()

	const schema = `{
	  "schemaVersion": 1,
	  "components": [
	    {"id":"trigger","key":"trigger","type":"shortText","label":"Trigger","width":12,"required":false,"options":[]},
	    {"id":"follow","key":"follow","type":"shortText","label":"Follow up","width":12,"required":false,"options":[],
	     "condition":{"rules":[
	       {"source":"patient","patientField":"sex","operator":"is","value":"male"},
	       {"fieldId":"trigger","operator":"isFilled"}
	     ],"mode":"all","onlyShowWhenSatisfied":false}}
	  ]
	}`
	template, err := svc.Create(ctx, "Mixed conditions", "assessment", nil, nil, schema)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := svc.Publish(ctx, template.ID); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	appointmentID := "11111111-1111-4111-8111-111111111111"
	contextType := "appointment"
	svc.PatientContext = func(context.Context, string, string) (*PatientContext, error) {
		return &PatientContext{Sex: "male"}, nil
	}
	if _, err := svc.Submit(ctx, template.ID, `{}`, &contextType, &appointmentID, nil); err != nil {
		t.Fatalf("Submit while the mixed condition is unmet: %v", err)
	}
	if _, err := svc.Submit(ctx, template.ID, `{"trigger":"yes"}`, &contextType, &appointmentID, nil); err == nil {
		t.Fatal("expected the mixed condition to require the follow-up answer")
	}
	if _, err := svc.Submit(ctx, template.ID, `{"trigger":"yes","follow":"noted"}`, &contextType, &appointmentID, nil); err != nil {
		t.Fatalf("Submit with the follow-up answer: %v", err)
	}
}
