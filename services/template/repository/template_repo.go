package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/clinicmanager/services/template/db"
	shareddb "github.com/clinicmanager/shared/db"
	"github.com/google/uuid"
)

type TemplateRepository interface {
	List(ctx context.Context, tenantID, branchID string) ([]*db.BunFormTemplate, error)
	Find(ctx context.Context, tenantID, branchID, id string) (*db.BunFormTemplate, error)
	CurrentVersion(ctx context.Context, template *db.BunFormTemplate, publishedOnly bool) (*db.BunFormTemplateVersion, error)
	FindVersion(ctx context.Context, templateID, versionID string) (*db.BunFormTemplateVersion, error)
	Create(ctx context.Context, template *db.BunFormTemplate, schema string) error
	SaveDraft(ctx context.Context, tenantID, branchID string, template *db.BunFormTemplate, schema string, actorID *string) error
	Publish(ctx context.Context, tenantID, branchID, id, expectedVersionID, expectedSchema string) error
	Archive(ctx context.Context, tenantID, branchID, id string) error
	CreateSubmission(ctx context.Context, submission *db.BunFormSubmission) error
	FindSubmission(ctx context.Context, tenantID, branchID, id string) (*db.BunFormSubmission, error)
	ListSubmissionsByContext(ctx context.Context, tenantID, branchID, contextType, contextID string) ([]*SubmissionRow, error)
}

// SubmissionRow is a submission with the form snapshot it answered.
type SubmissionRow struct {
	ID                string          `bun:"id"`
	TemplateID        string          `bun:"template_id"`
	TemplateTitle     string          `bun:"template_title"`
	TemplateVersion   int             `bun:"template_version"`
	TemplateVersionID string          `bun:"template_version_id"`
	SchemaJSON        json.RawMessage `bun:"schema_json"`
	ValuesJSON        json.RawMessage `bun:"values_json"`
	CreatedAt         time.Time       `bun:"created_at"`
}

type TemplateRepo struct {
	branchdb *shareddb.ScopedDB
}

func NewTemplateRepo(dbs *shareddb.DBSet) *TemplateRepo {
	return &TemplateRepo{branchdb: dbs.BranchDB}
}

func (r *TemplateRepo) List(ctx context.Context, tenantID, branchID string) ([]*db.BunFormTemplate, error) {
	var templates []*db.BunFormTemplate
	err := r.branchdb.NewSelect(ctx, &templates).
		Where("tenant_id = ?", tenantID).
		Where("branch_id = ?", branchID).
		Where("status <> 'archived'").
		Order("updated_at DESC").
		Scan(ctx)
	return templates, err
}

func (r *TemplateRepo) Find(ctx context.Context, tenantID, branchID, id string) (*db.BunFormTemplate, error) {
	template := new(db.BunFormTemplate)
	err := r.branchdb.NewSelect(ctx, template).
		Where("id = ?", id).
		Where("tenant_id = ?", tenantID).
		Where("branch_id = ?", branchID).
		Where("status <> 'archived'").
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return template, nil
}

func (r *TemplateRepo) CurrentVersion(ctx context.Context, template *db.BunFormTemplate, publishedOnly bool) (*db.BunFormTemplateVersion, error) {
	versionID := template.DraftVersionID
	if publishedOnly || versionID == nil {
		versionID = template.PublishedVersionID
	}
	if versionID == nil {
		return nil, nil
	}
	version := new(db.BunFormTemplateVersion)
	err := r.branchdb.NewSelect(ctx, version).
		Where("id = ?", *versionID).
		Where("template_id = ?", template.ID).
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return version, err
}

func (r *TemplateRepo) FindVersion(ctx context.Context, templateID, versionID string) (*db.BunFormTemplateVersion, error) {
	version := new(db.BunFormTemplateVersion)
	err := r.branchdb.NewSelect(ctx, version).
		Where("id = ?", versionID).
		Where("template_id = ?", templateID).
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return version, nil
}

func (r *TemplateRepo) Create(ctx context.Context, template *db.BunFormTemplate, schema string) error {
	tx, err := r.branchdb.Raw().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	txDB := r.branchdb.WithTx(tx)

	version := &db.BunFormTemplateVersion{
		ID:         uuid.NewString(),
		TemplateID: template.ID,
		Version:    1,
		SchemaJSON: json.RawMessage(schema),
		Status:     "draft",
		CreatedAt:  time.Now(),
		CreatedBy:  template.CreatedBy,
	}
	template.DraftVersionID = nil
	if _, err := txDB.NewInsert(ctx, template).Exec(ctx); err != nil {
		return err
	}
	if _, err := txDB.NewInsert(ctx, version).Exec(ctx); err != nil {
		return err
	}
	template.DraftVersionID = &version.ID
	if _, err := txDB.NewUpdate(ctx, template).
		Column("draft_version_id").
		Where("id = ?", template.ID).
		Exec(ctx); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *TemplateRepo) SaveDraft(ctx context.Context, tenantID, branchID string, template *db.BunFormTemplate, schema string, actorID *string) error {
	tx, err := r.branchdb.Raw().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	txDB := r.branchdb.WithTx(tx)

	current := new(db.BunFormTemplate)
	err = txDB.NewSelect(ctx, current).
		Where("id = ?", template.ID).
		Where("tenant_id = ?", tenantID).
		Where("branch_id = ?", branchID).
		Where("status <> 'archived'").
		For("UPDATE").
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("template not found")
	}
	if err != nil {
		return err
	}

	if current.DraftVersionID != nil {
		result, updateErr := txDB.NewUpdate(ctx, (*db.BunFormTemplateVersion)(nil)).
			Set("schema_json = ?::jsonb", schema).
			Where("id = ?", *current.DraftVersionID).
			Where("template_id = ?", current.ID).
			Where("status = 'draft'").
			Exec(ctx)
		if updateErr != nil {
			return updateErr
		}
		if count, err := result.RowsAffected(); err != nil {
			return err
		} else if count != 1 {
			return fmt.Errorf("draft version is no longer editable")
		}
	} else {
		var latest db.BunFormTemplateVersion
		err = txDB.NewSelect(ctx, &latest).
			Where("template_id = ?", current.ID).
			Order("version DESC").
			Limit(1).
			Scan(ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("published template has no version")
		}
		if err != nil {
			return err
		}
		draft := &db.BunFormTemplateVersion{
			ID:         uuid.NewString(),
			TemplateID: current.ID,
			Version:    latest.Version + 1,
			SchemaJSON: json.RawMessage(schema),
			Status:     "draft",
			CreatedAt:  time.Now(),
			CreatedBy:  actorID,
		}
		if _, err = txDB.NewInsert(ctx, draft).Exec(ctx); err != nil {
			return err
		}
		current.DraftVersionID = &draft.ID
	}

	current.Title = template.Title
	current.TemplateType = template.TemplateType
	current.AppointmentTypeID = template.AppointmentTypeID
	current.DisciplineID = template.DisciplineID
	current.Status = "draft"
	current.UpdatedAt = time.Now()
	current.UpdatedBy = actorID
	_, err = txDB.NewUpdate(ctx, current).
		Column("title", "template_type", "appointment_type_id", "discipline_id", "status", "draft_version_id", "updated_at", "updated_by").
		Where("id = ?", current.ID).
		Where("tenant_id = ?", tenantID).
		Where("branch_id = ?", branchID).
		Exec(ctx)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (r *TemplateRepo) Publish(ctx context.Context, tenantID, branchID, id, expectedVersionID, expectedSchema string) error {
	tx, err := r.branchdb.Raw().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	txDB := r.branchdb.WithTx(tx)

	template := new(db.BunFormTemplate)
	err = txDB.NewSelect(ctx, template).
		Where("id = ?", id).
		Where("tenant_id = ?", tenantID).
		Where("branch_id = ?", branchID).
		Where("status <> 'archived'").
		For("UPDATE").
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("template not found")
	}
	if err != nil {
		return err
	}
	if template.DraftVersionID == nil || *template.DraftVersionID != expectedVersionID {
		return fmt.Errorf("there is no draft to publish")
	}

	version := new(db.BunFormTemplateVersion)
	err = txDB.NewSelect(ctx, version).
		Where("id = ?", expectedVersionID).
		Where("template_id = ?", template.ID).
		For("UPDATE").
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("draft version not found")
	}
	if err != nil {
		return err
	}
	if version.Status != "draft" || string(version.SchemaJSON) != expectedSchema {
		return fmt.Errorf("draft changed while publishing; save and try again")
	}

	now := time.Now()
	result, err := txDB.NewUpdate(ctx, (*db.BunFormTemplateVersion)(nil)).
		Set("status = 'published'").
		Set("published_at = ?", now).
		Where("id = ?", expectedVersionID).
		Where("template_id = ?", template.ID).
		Where("status = 'draft'").
		Exec(ctx)
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil {
		return err
	} else if count != 1 {
		return fmt.Errorf("draft version is no longer editable")
	}
	template.PublishedVersionID = template.DraftVersionID
	template.DraftVersionID = nil
	template.Status = "published"
	template.UpdatedAt = now
	result, err = txDB.NewUpdate(ctx, template).
		Column("published_version_id", "draft_version_id", "status", "updated_at").
		Where("id = ?", template.ID).
		Where("tenant_id = ?", tenantID).
		Where("branch_id = ?", branchID).
		Exec(ctx)
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil {
		return err
	} else if count != 1 {
		return fmt.Errorf("template changed while publishing")
	}
	return tx.Commit()
}

func (r *TemplateRepo) Archive(ctx context.Context, tenantID, branchID, id string) error {
	result, err := r.branchdb.NewUpdate(ctx, (*db.BunFormTemplate)(nil)).
		Set("status = 'archived'").
		Set("updated_at = ?", time.Now()).
		Where("id = ?", id).
		Where("tenant_id = ?", tenantID).
		Where("branch_id = ?", branchID).
		Where("status <> 'archived'").
		Exec(ctx)
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil {
		return err
	} else if count == 0 {
		return fmt.Errorf("template not found")
	}
	return nil
}

func (r *TemplateRepo) CreateSubmission(ctx context.Context, submission *db.BunFormSubmission) error {
	_, err := r.branchdb.NewInsert(ctx, submission).Exec(ctx)
	return err
}

func (r *TemplateRepo) FindSubmission(ctx context.Context, tenantID, branchID, id string) (*db.BunFormSubmission, error) {
	submission := new(db.BunFormSubmission)
	err := r.branchdb.NewSelect(ctx, submission).
		Where("id = ?", id).
		Where("tenant_id = ?", tenantID).
		Where("branch_id = ?", branchID).
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return submission, nil
}

func (r *TemplateRepo) ListSubmissionsByContext(ctx context.Context, tenantID, branchID, contextType, contextID string) ([]*SubmissionRow, error) {
	rows := []*SubmissionRow{}
	err := r.branchdb.Raw().NewRaw(`
		SELECT s.id,
		       s.template_id,
		       COALESCE(s.template_title, d.title) AS template_title,
		       v.version AS template_version,
		       s.template_version_id,
		       COALESCE(s.schema_json, v.schema_json) AS schema_json,
		       s.values_json,
		       s.created_at
		FROM template_submissions s
		LEFT JOIN template_definitions d ON d.id = s.template_id
		LEFT JOIN template_versions v ON v.id = s.template_version_id
		WHERE s.tenant_id = ? AND s.branch_id = ? AND s.context_type = ? AND s.context_id = ?
		ORDER BY s.created_at DESC
	`, tenantID, branchID, contextType, contextID).Scan(ctx, &rows)
	if err != nil {
		return nil, err
	}
	return rows, nil
}
