package repository_test

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/clinicmanager/services/template/db"
	"github.com/clinicmanager/services/template/repository"
	sharedctx "github.com/clinicmanager/shared/context"
	shareddb "github.com/clinicmanager/shared/db"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
)

func TestCreateStoresSchemaAsJSONBObject(t *testing.T) {
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()

	repo := repository.NewTemplateRepo(shareddb.NewDBSet(bun.NewDB(sqlDB, pgdialect.New())))
	ctx := sharedctx.SetBranchID(sharedctx.SetTenantID(context.Background(), "tenant-id"), "branch-id")
	template := &db.BunFormTemplate{
		ID:           "template-id",
		TenantID:     "tenant-id",
		BranchID:     "branch-id",
		Title:        "Assessment",
		TemplateType: "assessment",
		Status:       "draft",
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}

	const schema = `{"schemaVersion":1,"components":[]}`

	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO "template_definitions".+'tenant-id'.+'branch-id'`).
		WillReturnRows(sqlmock.NewRows([]string{
			"draft_version_id", "published_version_id", "created_by", "updated_by",
		}).AddRow(nil, nil, nil, nil))
	mock.ExpectQuery(`INSERT INTO "template_versions".*` + regexp.QuoteMeta(`'`+schema+`'`)).
		WillReturnRows(sqlmock.NewRows([]string{
			"published_at", "created_by",
		}).AddRow(nil, nil))
	mock.ExpectExec(`UPDATE "template_definitions"`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	if err := repo.Create(ctx, template, schema); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
