package repository

import (
	"context"
	"database/sql"
	"time"

	notificationdb "github.com/clinicmanager/services/notification/db"
	notificationmodel "github.com/clinicmanager/services/notification/model"
	sharedctx "github.com/clinicmanager/shared/context"
	shareddb "github.com/clinicmanager/shared/db"
)

type NotificationRepository struct {
	branchdb *shareddb.ScopedDB
	tenantdb *shareddb.ScopedDB
	alldb    *shareddb.ScopedDB
}

func NewNotificationRepository(dbs *shareddb.DBSet) *NotificationRepository {
	return &NotificationRepository{
		branchdb: dbs.BranchDB,
		tenantdb: dbs.TenantDB,
		alldb:    dbs.AllDB,
	}
}

func (r *NotificationRepository) Create(ctx context.Context, n *notificationdb.BunNotification) error {
	_, err := r.branchdb.NewInsert(ctx, n).Exec(ctx)
	return err
}

// ListByRecipient returns a recipient's newest notifications, newest first.
// The explicit recipient filter is authoritative: inbox reads must not be
// widened or narrowed by the request's active branch.
func (r *NotificationRepository) ListByRecipient(ctx context.Context, recipientID string, unreadOnly bool, limit int) ([]*notificationdb.BunNotification, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	var rows []*notificationdb.BunNotification
	q := r.alldb.NewSelect(ctx, &rows).
		Where("recipient_id = ?", recipientID).
		Where("is_active = true").
		Order("created_at DESC").
		Limit(limit)
	if unreadOnly {
		q = q.Where("read_at IS NULL")
	}
	if err := q.Scan(ctx); err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	return rows, nil
}

func (r *NotificationRepository) CountUnread(ctx context.Context, recipientID string) (int, error) {
	count, err := r.alldb.NewSelect(ctx, (*notificationdb.BunNotification)(nil)).
		Where("recipient_id = ?", recipientID).
		Where("is_active = true").
		Where("read_at IS NULL").
		Count(ctx)
	if err != nil {
		return 0, err
	}
	return count, nil
}

// MarkRead only touches rows owned by recipientID, so an id from another
// inbox cannot be marked read.
func (r *NotificationRepository) MarkRead(ctx context.Context, recipientID, id string) error {
	now := time.Now()
	_, err := r.alldb.NewUpdate(ctx, (*notificationdb.BunNotification)(nil)).
		Set("read_at = ?, updated_at = ?, updated_action = 'MARK_READ'", now, now).
		Where("id = ?", id).
		Where("recipient_id = ?", recipientID).
		Where("read_at IS NULL").
		Exec(ctx)
	return err
}

func (r *NotificationRepository) MarkAllRead(ctx context.Context, recipientID string) error {
	now := time.Now()
	_, err := r.alldb.NewUpdate(ctx, (*notificationdb.BunNotification)(nil)).
		Set("read_at = ?, updated_at = ?, updated_action = 'MARK_ALL_READ'", now, now).
		Where("recipient_id = ?", recipientID).
		Where("read_at IS NULL").
		Exec(ctx)
	return err
}

// Topic subscriptions

// GetPreferences returns the user's row plus their enabled topics. A missing
// row means the user never customised the checklist, so callers treat every
// topic as enabled.
func (r *NotificationRepository) GetPreferences(ctx context.Context, userID string) (*notificationdb.BunNotificationPreference, []*notificationdb.BunNotificationSubscription, error) {
	var preference notificationdb.BunNotificationPreference
	err := r.tenantdb.NewSelect(ctx, &preference).
		Where("user_id = ?", userID).
		Scan(ctx)
	if err != nil && err != sql.ErrNoRows {
		return nil, nil, err
	}
	hasPreference := err == nil

	var subscriptions []*notificationdb.BunNotificationSubscription
	if err := r.tenantdb.NewSelect(ctx, &subscriptions).
		Where("user_id = ?", userID).
		Scan(ctx); err != nil && err != sql.ErrNoRows {
		return nil, nil, err
	}

	if !hasPreference {
		return nil, subscriptions, nil
	}
	return &preference, subscriptions, nil
}

// ReplaceSubscriptions stores the exact enabled set and flips `configured`,
// so an empty list is a real "nothing" rather than "use the default".
func (r *NotificationRepository) ReplaceSubscriptions(ctx context.Context, userID string, topics []notificationmodel.Topic) error {
	tctx := sharedctx.FromContext(ctx)
	now := time.Now()

	tx, err := r.tenantdb.Raw().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	txDB := r.tenantdb.WithTx(tx)

	if _, err := txDB.NewInsert(ctx, &notificationdb.BunNotificationPreference{
		TenantID:   tctx.TenantID,
		UserID:     userID,
		Configured: true,
		UpdatedAt:  now,
	}).On("CONFLICT (tenant_id, user_id) DO UPDATE SET configured = EXCLUDED.configured, updated_at = EXCLUDED.updated_at").
		Exec(ctx); err != nil {
		return err
	}

	if _, err := txDB.NewDelete(ctx, (*notificationdb.BunNotificationSubscription)(nil)).
		Where("tenant_id = ?", tctx.TenantID).
		Where("user_id = ?", userID).
		Exec(ctx); err != nil {
		return err
	}

	if len(topics) > 0 {
		rows := make([]*notificationdb.BunNotificationSubscription, 0, len(topics))
		for _, topic := range topics {
			rows = append(rows, &notificationdb.BunNotificationSubscription{
				TenantID:  tctx.TenantID,
				UserID:    userID,
				Module:    topic.Module,
				Action:    topic.Action,
				CreatedAt: now,
			})
		}
		if _, err := txDB.NewInsert(ctx, &rows).Exec(ctx); err != nil {
			return err
		}
	}

	return tx.Commit()
}
