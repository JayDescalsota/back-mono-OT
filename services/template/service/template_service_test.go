package service

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/clinicmanager/services/template/db"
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

	created, err := svc.Create(ctx, "  Intake  ", "intake", minimalSchema)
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

	draft, err := svc.Save(ctx, created.ID, "Intake update", "intake", minimalSchema)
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

func TestSubmitValidatesConditionalRequiredAndChoiceAnswers(t *testing.T) {
	repo := newFakeTemplateRepo()
	svc := newTestService(repo)
	ctx := testContext()
	template, err := svc.Create(ctx, "Assessment", "assessment", conditionalSchema)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := svc.Publish(ctx, template.ID); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	if _, err := svc.Submit(ctx, template.ID, `{"reason":"review"}`, nil, nil); err == nil {
		t.Fatal("expected conditional required field to be enforced")
	}
	if _, err := svc.Submit(ctx, template.ID, `{"reason":"review","details":"other"}`, nil, nil); err == nil {
		t.Fatal("expected unknown choice to be rejected")
	}
	submission, err := svc.Submit(ctx, template.ID, `{"reason":"review","details":"yes"}`, nil, nil)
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
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			svc := newTestService(newFakeTemplateRepo())
			if _, err := svc.Create(testContext(), "Form", "other", test.schema); err == nil {
				t.Fatal("expected invalid schema to be rejected")
			}
		})
	}
}

func TestAdminActionsRequireAuthorization(t *testing.T) {
	svc := NewTemplateService(newFakeTemplateRepo(), func(context.Context, string) error {
		return fmt.Errorf("forbidden")
	}, func(context.Context) error { return nil })
	if _, err := svc.Create(testContext(), "Form", "other", `{"schemaVersion":1,"components":[]}`); err == nil {
		t.Fatal("expected create to require template write permission")
	}
}

func TestSubmitRequiresActiveBranchMembershipAndConsistentContext(t *testing.T) {
	repo := newFakeTemplateRepo()
	allowedAdmin := func(context.Context, string) error { return nil }
	svc := NewTemplateService(repo, allowedAdmin, func(context.Context) error {
		return fmt.Errorf("branch membership required")
	})
	template, err := svc.Create(testContext(), "Form", "other", minimalSchema)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := svc.Publish(testContext(), template.ID); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if _, err := svc.Submit(testContext(), template.ID, `{}`, nil, nil); err == nil {
		t.Fatal("expected submission to require active branch membership")
	}

	svc = newTestService(repo)
	if _, err := svc.Submit(testContext(), template.ID, `{}`, strPtr("patient"), nil); err == nil {
		t.Fatal("expected context type and ID to be provided together")
	}
	if _, err := svc.Submit(testContext(), template.ID, `{}`, strPtr("patient"), strPtr("not-a-uuid")); err == nil {
		t.Fatal("expected context ID to be validated")
	}
}

func strPtr(value string) *string {
	return &value
}
