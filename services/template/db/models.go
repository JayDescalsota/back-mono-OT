package db

import (
	"encoding/json"
	"time"

	"github.com/uptrace/bun"
)

type BunFormTemplate struct {
	bun.BaseModel `bun:"table:template_definitions"`

	ID                 string    `bun:"id,pk"`
	TenantID           string    `bun:"tenant_id,notnull"`
	BranchID           string    `bun:"branch_id,notnull"`
	Title              string    `bun:"title,notnull"`
	TemplateType       string    `bun:"template_type,notnull"`
	AppointmentTypeID  *string   `bun:"appointment_type_id"`
	DisciplineID       *string   `bun:"discipline_id"`
	Status             string    `bun:"status,notnull"`
	DraftVersionID     *string   `bun:"draft_version_id"`
	PublishedVersionID *string   `bun:"published_version_id"`
	CreatedAt          time.Time `bun:"created_at"`
	UpdatedAt          time.Time `bun:"updated_at"`
	CreatedBy          *string   `bun:"created_by"`
	UpdatedBy          *string   `bun:"updated_by"`
}

type BunFormTemplateVersion struct {
	bun.BaseModel `bun:"table:template_versions"`

	ID          string          `bun:"id,pk"`
	TemplateID  string          `bun:"template_id,notnull"`
	Version     int             `bun:"version,notnull"`
	SchemaJSON  json.RawMessage `bun:"schema_json,type:jsonb,notnull"`
	Status      string          `bun:"status,notnull"`
	CreatedAt   time.Time       `bun:"created_at"`
	PublishedAt *time.Time      `bun:"published_at"`
	CreatedBy   *string         `bun:"created_by"`
}

type BunFormSubmission struct {
	bun.BaseModel `bun:"table:template_submissions"`

	ID                string          `bun:"id,pk"`
	TenantID          string          `bun:"tenant_id,notnull"`
	BranchID          string          `bun:"branch_id,notnull"`
	TemplateID        string          `bun:"template_id,notnull"`
	TemplateVersionID string          `bun:"template_version_id,notnull"`
	TemplateTitle     string          `bun:"template_title,notnull"`
	SchemaJSON        json.RawMessage `bun:"schema_json,type:jsonb,notnull"`
	ValuesJSON        json.RawMessage `bun:"values_json,type:jsonb,notnull"`
	ContextType       *string         `bun:"context_type"`
	ContextID         *string         `bun:"context_id"`
	CreatedAt         time.Time       `bun:"created_at"`
	CreatedBy         *string         `bun:"created_by"`
}
