package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/clinicmanager/services/template/db"
	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

type TemplateRepository interface {
	List(ctx context.Context, tenantID, branchID string) ([]*db.BunFormTemplate, error)
	Find(ctx context.Context, tenantID, branchID, id string) (*db.BunFormTemplate, error)
	CurrentVersion(ctx context.Context, template *db.BunFormTemplate, publishedOnly bool) (*db.BunFormTemplateVersion, error)
	Create(ctx context.Context, template *db.BunFormTemplate, schema string) error
	SaveDraft(ctx context.Context, tenantID, branchID string, template *db.BunFormTemplate, schema string, actorID *string) error
	Publish(ctx context.Context, tenantID, branchID, id, expectedVersionID, expectedSchema string) error
	Archive(ctx context.Context, tenantID, branchID, id string) error
	CreateSubmission(ctx context.Context, submission *db.BunFormSubmission) error
}

type TemplateRepo struct {
	raw *bun.DB
}

func NewTemplateRepo(raw *bun.DB) *TemplateRepo {
	return &TemplateRepo{raw: raw}
}

func (r *TemplateRepo) List(ctx context.Context, tenantID, branchID string) ([]*db.BunFormTemplate, error) {
	var templates []*db.BunFormTemplate
	err := r.raw.NewSelect().Model(&templates).
		Where("tenant_id = ?", tenantID).
		Where("branch_id = ?", branchID).
		Where("status <> 'archived'").
		Order("updated_at DESC").
		Scan(ctx)
	return templates, err
}

func (r *TemplateRepo) Find(ctx context.Context, tenantID, branchID, id string) (*db.BunFormTemplate, error) {
	template := new(db.BunFormTemplate)
	err := r.raw.NewSelect().Model(template).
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
	err := r.raw.NewSelect().Model(version).
		Where("id = ?", *versionID).
		Where("template_id = ?", template.ID).
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return version, err
}

func (r *TemplateRepo) Create(ctx context.Context, template *db.BunFormTemplate, schema string) error {
	tx, err := r.raw.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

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
	if _, err := tx.NewInsert().Model(template).Exec(ctx); err != nil {
		return err
	}
	if _, err := tx.NewInsert().Model(version).Exec(ctx); err != nil {
		return err
	}
	template.DraftVersionID = &version.ID
	if _, err := tx.NewUpdate().Model(template).
		Column("draft_version_id").
		Where("id = ?", template.ID).
		Exec(ctx); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *TemplateRepo) SaveDraft(ctx context.Context, tenantID, branchID string, template *db.BunFormTemplate, schema string, actorID *string) error {
	tx, err := r.raw.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	current := new(db.BunFormTemplate)
	err = tx.NewSelect().Model(current).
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
		result, updateErr := tx.NewUpdate().Model((*db.BunFormTemplateVersion)(nil)).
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
		err = tx.NewSelect().Model(&latest).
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
		if _, err = tx.NewInsert().Model(draft).Exec(ctx); err != nil {
			return err
		}
		current.DraftVersionID = &draft.ID
	}

	current.Title = template.Title
	current.TemplateType = template.TemplateType
	current.Status = "draft"
	current.UpdatedAt = time.Now()
	current.UpdatedBy = actorID
	_, err = tx.NewUpdate().Model(current).
		Column("title", "template_type", "status", "draft_version_id", "updated_at", "updated_by").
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
	tx, err := r.raw.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	template := new(db.BunFormTemplate)
	err = tx.NewSelect().Model(template).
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
	err = tx.NewSelect().Model(version).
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
	result, err := tx.NewUpdate().Model((*db.BunFormTemplateVersion)(nil)).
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
	result, err = tx.NewUpdate().Model(template).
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
	result, err := r.raw.NewUpdate().Model((*db.BunFormTemplate)(nil)).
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
	_, err := r.raw.NewInsert().Model(submission).Exec(ctx)
	return err
}
