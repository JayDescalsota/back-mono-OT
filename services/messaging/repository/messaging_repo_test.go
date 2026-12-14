package repository_test

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/clinicmanager/services/messaging/repository"
	sharedctx "github.com/clinicmanager/shared/context"
	shareddb "github.com/clinicmanager/shared/db"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
)

func newMessagingRepo(t *testing.T) (*repository.MessagingRepository, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return repository.NewMessagingRepository(shareddb.NewDBSet(bun.NewDB(sqlDB, pgdialect.New()))), mock
}

// crossTenantCtx is a viewer whose active tenant differs from the
// conversation's tenant (e.g. a platform admin chatting with branch staff).
func crossTenantCtx() context.Context {
	ctx := sharedctx.SetTenantID(context.Background(), "tenant-viewer")
	return sharedctx.SetBranchID(sharedctx.SetUserID(ctx, "user-cross"), "branch-viewer")
}

// TestParticipantReadsIgnoreViewerTenant is the regression test for the
// "Juan doesn't receive Miguel's chat" bug: membership-scoped reads must NOT
// filter by the viewer's tenant, otherwise a cross-tenant participant's
// thread list, thread, and messages all come back empty.
func TestParticipantReadsIgnoreViewerTenant(t *testing.T) {
	ctx := crossTenantCtx()

	t.Run("FindThreadsByParticipant", func(t *testing.T) {
		repo, mock := newMessagingRepo(t)
		mock.ExpectQuery(`SELECT .+ FROM "messaging_participants".+WHERE \(participant_id = .+ AND is_active = true\)`).
			WillReturnRows(sqlmock.NewRows([]string{"thread_id"}).AddRow("thread-convo"))
		// The thread step must filter by ID only — a tenant_id condition here
		// is exactly what hid cross-tenant conversations.
		mock.ExpectQuery(`SELECT .+ FROM "messaging_threads".+WHERE \(id IN .+\)$`).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("thread-convo"))

		threads, err := repo.FindThreadsByParticipant(ctx, "user-cross")
		if err != nil {
			t.Fatal(err)
		}
		if len(threads) != 1 || threads[0].ID != "thread-convo" {
			t.Fatalf("expected the cross-tenant thread, got %+v", threads)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("FindThreadByID", func(t *testing.T) {
		repo, mock := newMessagingRepo(t)
		mock.ExpectQuery(`SELECT .+ FROM "messaging_threads".+WHERE \(id = .+\)$`).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("thread-convo"))

		thread, err := repo.FindThreadByID(ctx, "thread-convo")
		if err != nil {
			t.Fatal(err)
		}
		if thread == nil || thread.ID != "thread-convo" {
			t.Fatalf("expected the cross-tenant thread, got %+v", thread)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("FindMessagesByThread", func(t *testing.T) {
		repo, mock := newMessagingRepo(t)
		mock.ExpectQuery(`SELECT .+ FROM "messaging_messages".+WHERE \(thread_id = .+\) ORDER BY .+`).
			WillReturnRows(sqlmock.NewRows([]string{"id", "thread_id"}).AddRow("msg-1", "thread-convo"))

		msgs, err := repo.FindMessagesByThread(ctx, "thread-convo")
		if err != nil {
			t.Fatal(err)
		}
		if len(msgs) != 1 || msgs[0].ID != "msg-1" {
			t.Fatalf("expected the cross-tenant message, got %+v", msgs)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}
