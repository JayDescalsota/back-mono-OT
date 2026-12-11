package service_test

// Tests for the platform account-setup invite: an admin emails an
// unvalidated account a one-time link; submitting a new password through it
// both validates the account and sets the password (see ResetPassword).

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/uptrace/bun"

	maildb "github.com/clinicmanager/services/mail/db"
	"github.com/clinicmanager/services/user/models"
	"github.com/clinicmanager/services/user/service"
)

// recordingOutbox doubles as the stub AND the assertion target for every
// auth-service test in this package: it records enqueued mail rows; set
// enqueueErr to simulate an outbox failure.
type recordingOutbox struct {
	rows       []*maildb.BunEmailOutbox
	enqueueErr error
}

func (o *recordingOutbox) Enqueue(_ context.Context, row *maildb.BunEmailOutbox) error {
	if o.enqueueErr != nil {
		return o.enqueueErr
	}
	o.rows = append(o.rows, row)
	return nil
}

func (o *recordingOutbox) EnqueueAtomic(ctx context.Context, row *maildb.BunEmailOutbox, write func(ctx context.Context, tx bun.Tx) error) error {
	if err := write(ctx, bun.Tx{}); err != nil {
		return err
	}
	return o.Enqueue(ctx, row)
}

func (o *recordingOutbox) ClaimBatch(_ context.Context, _ int) ([]*maildb.BunEmailOutbox, error) {
	return nil, nil
}
func (o *recordingOutbox) MarkSent(_ context.Context, _ []string) error { return nil }
func (o *recordingOutbox) Fail(_ context.Context, _, _ string) error    { return nil }
func (o *recordingOutbox) ReclaimStale(_ context.Context, _ time.Duration) (int64, error) {
	return 0, nil
}

func setupSvc(repo *mockRepo, outbox *recordingOutbox) *service.AuthService {
	svc := service.NewAuthService(repo, "test-secret", outbox, "http://api", 15*time.Minute, 7*24*time.Hour)
	svc.FrontendURL = "http://front:4200"
	return svc
}

func unvalidatedUserStub(id, email string) *models.User {
	return &models.User{ID: id, Email: email, IsActive: true, IsValidated: false}
}

func TestSendSetupInvite(t *testing.T) {
	repo := defaultMock()
	repo.findByIDFn = func(_ context.Context, _ string) (*models.User, error) {
		return unvalidatedUserStub("u-new", "new@clinic.com"), nil
	}
	mailer := &recordingOutbox{}
	svc := setupSvc(repo, mailer)

	if err := svc.SendSetupInvite(context.Background(), "u-new"); err != nil {
		t.Fatalf("SendSetupInvite: %v", err)
	}
	if len(repo.setResetTokens) != 1 || repo.setResetTokens[0][0] != "u-new" || len(repo.setResetTokens[0][1]) < 32 {
		t.Fatalf("one-time token not stored: %v", repo.setResetTokens)
	}
	if len(mailer.rows) != 1 || mailer.rows[0].ToAddr != "new@clinic.com" {
		t.Fatalf("invite not emailed to the account: %+v", mailer.rows)
	}
	if !strings.Contains(mailer.rows[0].Body, "http://front:4200/auth/reset-password?token="+repo.setResetTokens[0][1]) {
		t.Fatalf("email body missing frontend setup link: %q", mailer.rows[0].Body)
	}
}

func TestSendSetupInviteGuards(t *testing.T) {
	repo := defaultMock()
	repo.findByIDFn = func(_ context.Context, _ string) (*models.User, error) {
		u := unvalidatedUserStub("u-new", "new@clinic.com")
		u.IsValidated = true
		return u, nil
	}
	svc := setupSvc(repo, &recordingOutbox{})

	if err := svc.SendSetupInvite(context.Background(), "u-new"); err == nil {
		t.Fatal("validated accounts must use password reset, not setup invite")
	}

	repo.findByIDFn = func(_ context.Context, _ string) (*models.User, error) { return nil, nil }
	if err := svc.SendSetupInvite(context.Background(), "ghost"); err == nil {
		t.Fatal("expected error for unknown user")
	}
}

// Outbox failures must reach the caller: a mutation that reports success
// while no mail row exists would tell the admin "email sent" in the UI.
func TestQueueMailFailureSurfacesToMutation(t *testing.T) {
	repo := defaultMock()
	repo.findByIDFn = func(_ context.Context, _ string) (*models.User, error) {
		return unvalidatedUserStub("u-new", "new@clinic.com"), nil
	}
	outbox := &recordingOutbox{enqueueErr: fmt.Errorf("outbox down")}
	svc := setupSvc(repo, outbox)

	if err := svc.SendSetupInvite(context.Background(), "u-new"); err == nil {
		t.Fatal("expected the mutation to fail when the email cannot be queued")
	}
	if len(outbox.rows) != 0 {
		t.Fatalf("no mail row may survive the failed enqueue: %+v", outbox.rows)
	}
}

func TestResetPasswordValidatesAccount(t *testing.T) {
	repo := defaultMock()
	repo.findByResetTokenFn = func(_ context.Context, _ string) (*models.User, error) {
		return unvalidatedUserStub("u-new", "new@clinic.com"), nil
	}
	svc := setupSvc(repo, &recordingOutbox{})

	if err := svc.ResetPassword(context.Background(), "tok-abc", "newsecret1"); err != nil {
		t.Fatalf("ResetPassword: %v", err)
	}
	if len(repo.validatedIDs) != 1 || repo.validatedIDs[0] != "u-new" {
		t.Fatalf("reset must validate the account: %v", repo.validatedIDs)
	}
	if len(repo.resetPasswords) != 1 || repo.resetPasswords[0] != "u-new" {
		t.Fatalf("password not reset: %v", repo.resetPasswords)
	}
}

func TestResetPasswordKeepsValidatedAccount(t *testing.T) {
	repo := defaultMock()
	repo.findByResetTokenFn = func(_ context.Context, _ string) (*models.User, error) {
		u := unvalidatedUserStub("u-old", "old@clinic.com")
		u.IsValidated = true
		return u, nil
	}
	svc := setupSvc(repo, &recordingOutbox{})

	if err := svc.ResetPassword(context.Background(), "tok-abc", "newsecret1"); err != nil {
		t.Fatalf("ResetPassword: %v", err)
	}
	if len(repo.validatedIDs) != 0 {
		t.Fatal("already-validated accounts must not be re-validated")
	}
	if len(repo.resetPasswords) != 1 {
		t.Fatal("password reset must still happen")
	}
}
