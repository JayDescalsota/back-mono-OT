package repository

import (
	"context"
	"database/sql"
	"time"

	"github.com/clinicmanager/services/messaging/db"
	shareddb "github.com/clinicmanager/shared/db"
	bun "github.com/uptrace/bun"
)

type MessagingRepository struct {
	branchdb *shareddb.ScopedDB
	tenantdb *shareddb.ScopedDB
	alldb    *shareddb.ScopedDB
	raw      *bun.DB
}

func NewMessagingRepository(dbs *shareddb.DBSet) *MessagingRepository {
	return &MessagingRepository{
		branchdb: dbs.BranchDB,
		tenantdb: dbs.TenantDB,
		alldb:    dbs.AllDB,
		raw:      dbs.AllDB.Raw(),
	}
}

// Thread
//
// Participant-scoped reads below intentionally use alldb (unscoped).
// Participants can span tenants (e.g. a platform admin chatting with branch
// staff), so scoping these lookups to the VIEWER's tenant would hide the
// conversation from legitimate members. Membership is the authorization
// boundary instead: every method here is only called after the service has
// verified the caller is an active participant of the thread.

func (r *MessagingRepository) FindThreadByID(ctx context.Context, id string) (*db.BunMessageThread, error) {
	var m db.BunMessageThread
	err := r.alldb.NewSelect(ctx, &m).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *MessagingRepository) FindDirectThreadByKey(ctx context.Context, directKey string) (*db.BunMessageThread, error) {
	var m db.BunMessageThread
	err := r.tenantdb.NewSelect(ctx, &m).
		Where("direct_key = ?", directKey).
		Where("is_active = true").
		Limit(1).
		Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *MessagingRepository) FindThreadsByParticipant(ctx context.Context, participantID string) ([]*db.BunMessageThread, error) {
	var participants []*db.BunMessageParticipant
	err := r.alldb.NewSelect(ctx, &participants).
		Column("thread_id").
		Where("participant_id = ? AND is_active = true", participantID).
		Scan(ctx)
	if err != nil {
		return nil, err
	}
	if len(participants) == 0 {
		return nil, nil
	}
	threadIDs := make([]string, len(participants))
	for i, p := range participants {
		threadIDs[i] = p.ThreadID
	}
	var threads []*db.BunMessageThread
	err = r.alldb.NewSelect(ctx, &threads).Where("id IN (?)", bun.In(threadIDs)).Scan(ctx)
	if err != nil {
		return nil, err
	}
	return threads, nil
}

func (r *MessagingRepository) ListThreadsByBranch(ctx context.Context, branchID string) ([]*db.BunMessageThread, error) {
	var threads []*db.BunMessageThread
	err := r.tenantdb.NewSelect(ctx, &threads).Where("branch_id = ?", branchID).Scan(ctx)
	if err != nil {
		return nil, err
	}
	return threads, nil
}

func (r *MessagingRepository) CreateThread(ctx context.Context, m *db.BunMessageThread) error {
	_, err := r.branchdb.NewInsert(ctx, m).Exec(ctx)
	return err
}

func (r *MessagingRepository) UpdateThread(ctx context.Context, m *db.BunMessageThread) error {
	_, err := r.alldb.NewUpdate(ctx, m).Where("id = ?", m.ID).Exec(ctx)
	return err
}

// Message

func (r *MessagingRepository) FindMessageByID(ctx context.Context, id string) (*db.BunMessage, error) {
	var m db.BunMessage
	err := r.alldb.NewSelect(ctx, &m).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *MessagingRepository) FindMessagesByThread(ctx context.Context, threadID string) ([]*db.BunMessage, error) {
	var msgs []*db.BunMessage
	err := r.alldb.NewSelect(ctx, &msgs).Where("thread_id = ?", threadID).Order("created_at ASC").Scan(ctx)
	if err != nil {
		return nil, err
	}
	return msgs, nil
}

func (r *MessagingRepository) CreateMessage(ctx context.Context, m *db.BunMessage) error {
	// Unscoped insert: the service stamps the THREAD's tenant on the row, not
	// the sender's active tenant (a cross-tenant member's reply belongs to the
	// conversation's tenant, otherwise it fragments into the sender's tenant
	// and becomes invisible to everyone else).
	_, err := r.alldb.NewInsert(ctx, m).Exec(ctx)
	return err
}

func (r *MessagingRepository) UpdateMessage(ctx context.Context, m *db.BunMessage) error {
	_, err := r.alldb.NewUpdate(ctx, m).Where("id = ?", m.ID).Exec(ctx)
	return err
}

// Participant

func (r *MessagingRepository) FindParticipantByID(ctx context.Context, id string) (*db.BunMessageParticipant, error) {
	var m db.BunMessageParticipant
	err := r.alldb.NewSelect(ctx, &m).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *MessagingRepository) FindParticipantsByThread(ctx context.Context, threadID string) ([]*db.BunMessageParticipant, error) {
	var participants []*db.BunMessageParticipant
	err := r.alldb.NewSelect(ctx, &participants).Where("thread_id = ? AND is_active = true", threadID).Scan(ctx)
	if err != nil {
		return nil, err
	}
	return participants, nil
}

func (r *MessagingRepository) FindParticipantByThreadAndUser(ctx context.Context, threadID, participantID string) (*db.BunMessageParticipant, error) {
	var m db.BunMessageParticipant
	err := r.alldb.NewSelect(ctx, &m).Where("thread_id = ? AND participant_id = ?", threadID, participantID).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *MessagingRepository) FindParticipantIDsByThread(ctx context.Context, threadID string) ([]string, error) {
	var ids []string
	err := r.alldb.NewSelect(ctx, (*db.BunMessageParticipant)(nil)).
		Column("participant_id").
		Where("thread_id = ? AND is_active = true", threadID).
		Scan(ctx, &ids)
	if err != nil {
		return nil, err
	}
	return ids, nil
}

func (r *MessagingRepository) CreateParticipant(ctx context.Context, m *db.BunMessageParticipant) error {
	// Unscoped for the same reason as CreateMessage: the row carries the
	// thread's tenant, which may differ from the acting user's tenant.
	_, err := r.alldb.NewInsert(ctx, m).Exec(ctx)
	return err
}

func (r *MessagingRepository) UpdateParticipant(ctx context.Context, m *db.BunMessageParticipant) error {
	_, err := r.alldb.NewUpdate(ctx, m).Where("id = ?", m.ID).Exec(ctx)
	return err
}

// E2EE Public Keys

func (r *MessagingRepository) SaveUserPublicKey(ctx context.Context, m *db.BunUserPublicKey) error {
	_, err := r.alldb.NewInsert(ctx, m).On("CONFLICT (user_id) DO UPDATE SET public_key = EXCLUDED.public_key").Exec(ctx)
	return err
}

func (r *MessagingRepository) FindUserPublicKey(ctx context.Context, userID string) (*db.BunUserPublicKey, error) {
	var m db.BunUserPublicKey
	err := r.alldb.NewSelect(ctx, &m).Where("user_id = ?", userID).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

// E2EE Thread Keys

func (r *MessagingRepository) SaveThreadKeys(ctx context.Context, keys []*db.BunThreadKey) error {
	if len(keys) == 0 {
		return nil
	}
	_, err := r.alldb.NewInsert(ctx, &keys).Exec(ctx)
	return err
}

func (r *MessagingRepository) FindThreadKey(ctx context.Context, threadID, userID string) (*db.BunThreadKey, error) {
	var m db.BunThreadKey
	err := r.alldb.NewSelect(ctx, &m).Where("thread_id = ? AND user_id = ?", threadID, userID).Scan(ctx)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

// MarkParticipantRead stamps the user's read cursor for a thread. The SSE
// stream and the thread list use last_read_at to decide what is unread.
// Unscoped: the row carries the thread's tenant, which may differ from the
// reader's active tenant.
func (r *MessagingRepository) MarkParticipantRead(ctx context.Context, threadID, participantID string) error {
	_, err := r.alldb.NewUpdate(ctx, (*db.BunMessageParticipant)(nil)).
		Set("last_read_at = ?, updated_at = ?, updated_action = 'READ'", time.Now(), time.Now()).
		Where("thread_id = ? AND participant_id = ? AND is_active = true", threadID, participantID).
		Exec(ctx)
	return err
}
