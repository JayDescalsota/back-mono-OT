package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/clinicmanager/services/messaging/db"
	"github.com/clinicmanager/services/messaging/graph/model"
	"github.com/clinicmanager/services/messaging/repository"
	"github.com/clinicmanager/shared/cache"
	sharedCtx "github.com/clinicmanager/shared/context"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type MessagingService struct {
	Repo  *repository.MessagingRepository
	Cache *redis.Client
}

func NewMessagingService(repo *repository.MessagingRepository, cacheClient *redis.Client) *MessagingService {
	return &MessagingService{Repo: repo, Cache: cacheClient}
}

func (s *MessagingService) cacheGet(ctx context.Context, key string, dest interface{}) (bool, error) {
	if s.Cache == nil {
		return false, nil
	}
	val, err := s.Cache.Get(ctx, key).Bytes()
	if err != nil {
		if err == redis.Nil {
			return false, nil
		}
		return false, err
	}
	if err := json.Unmarshal(val, dest); err != nil {
		return false, err
	}
	return true, nil
}

func (s *MessagingService) cacheSet(ctx context.Context, key string, val interface{}) error {
	if s.Cache == nil {
		return nil
	}
	data, err := json.Marshal(val)
	if err != nil {
		return err
	}
	return s.Cache.Set(ctx, key, data, cache.DefaultTTL).Err()
}

func (s *MessagingService) cacheDel(ctx context.Context, keys ...string) {
	if s.Cache == nil {
		return
	}
	s.Cache.Del(ctx, keys...)
}

// Thread

// requireActiveParticipant refuses the caller unless they are an ACTIVE
// participant of the thread. Every thread-scoped read or mutation goes
// through this so metadata (members, keys, title) is never enumerable by
// non-members, and removed participants lose access immediately.
func (s *MessagingService) requireActiveParticipant(ctx context.Context, threadID string) error {
	tctx := sharedCtx.FromContext(ctx)
	if tctx.UserID == "" {
		return fmt.Errorf("user not authenticated")
	}
	participantIDs, err := s.Repo.FindParticipantIDsByThread(ctx, threadID)
	if err != nil {
		return err
	}
	for _, pid := range participantIDs {
		if pid == tctx.UserID {
			return nil
		}
	}
	return fmt.Errorf("access denied: not a participant of this thread")
}

func (s *MessagingService) GetThreadByID(ctx context.Context, id string) (*db.BunMessageThread, error) {
	if err := s.requireActiveParticipant(ctx, id); err != nil {
		return nil, err
	}
	ck := cache.Key("messaging", "thread", id)
	var cached db.BunMessageThread
	if ok, _ := s.cacheGet(ctx, ck, &cached); ok {
		return &cached, nil
	}
	m, err := s.Repo.FindThreadByID(ctx, id)
	if err != nil || m == nil {
		return m, err
	}
	s.cacheSet(ctx, ck, m)
	return m, nil
}

func (s *MessagingService) GetThreadsByParticipant(ctx context.Context, participantID *string) ([]*db.BunMessageThread, error) {
	tctx := sharedCtx.FromContext(ctx)
	if tctx.UserID == "" {
		return nil, fmt.Errorf("user not authenticated")
	}
	// The caller's OWN identity always wins: listing another user's threads
	// is not allowed, so the participant_id argument is deliberately ignored.
	return s.Repo.FindThreadsByParticipant(ctx, tctx.UserID)
}

var errDirectThreadAlreadyExists = errors.New("direct conversation already exists")

func directThreadKey(userID string, input model.ThreadInput) *string {
	if userID == "" || !strings.EqualFold(input.Type, "direct") {
		return nil
	}

	participants := map[string]struct{}{userID: {}}
	for _, participant := range input.Participants {
		if participant != nil && participant.ParticipantID != "" {
			participants[participant.ParticipantID] = struct{}{}
		}
	}
	if len(participants) != 2 {
		return nil
	}

	var otherID string
	for participantID := range participants {
		if participantID != userID {
			otherID = participantID
			break
		}
	}
	if userID > otherID {
		userID, otherID = otherID, userID
	}
	key := userID + ":" + otherID
	return &key
}

func (s *MessagingService) CreateThread(ctx context.Context, input model.ThreadInput) (*db.BunMessageThread, error) {
	tctx := sharedCtx.FromContext(ctx)
	if tctx.UserID == "" {
		return nil, fmt.Errorf("user not authenticated")
	}
	if tctx.TenantID == "" {
		return nil, fmt.Errorf("tenant not identified")
	}

	directKey := directThreadKey(tctx.UserID, input)
	if directKey != nil {
		existing, err := s.Repo.FindDirectThreadByKey(ctx, *directKey)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			return nil, errDirectThreadAlreadyExists
		}
	}

	now := time.Now()

	m := &db.BunMessageThread{
		ID:            uuid.NewString(),
		TenantID:      tctx.TenantID,
		BranchID:      tctx.BranchID,
		Title:         input.Title,
		Type:          input.Type,
		IsActive:      true,
		DirectKey:     directKey,
		CreatedAt:     now,
		UpdatedAt:     now,
		CreatedAction: "CREATE",
		UpdatedAction: "CREATE",
	}
	m.CreatedBy = &tctx.UserID
	if err := s.Repo.CreateThread(ctx, m); err != nil {
		if directKey != nil {
			existing, lookupErr := s.Repo.FindDirectThreadByKey(ctx, *directKey)
			if lookupErr != nil {
				return nil, fmt.Errorf("create direct thread: %v; check for existing thread: %w", err, lookupErr)
			}
			if existing != nil {
				return nil, errDirectThreadAlreadyExists
			}
		}
		return nil, err
	}

	// Add creator as participant
	participant := &db.BunMessageParticipant{
		ID:            uuid.NewString(),
		TenantID:      tctx.TenantID,
		ThreadID:      m.ID,
		ParticipantID: tctx.UserID,
		Role:          "ADMIN",
		LastReadAt:    now,
		IsActive:      true,
		CreatedAt:     now,
		UpdatedAt:     now,
		CreatedAction: "CREATE",
		UpdatedAction: "CREATE",
		CreatedBy:     &tctx.UserID,
	}
	if err := s.Repo.CreateParticipant(ctx, participant); err != nil {
		return nil, err
	}

	// Add additional participants
	for _, p := range input.Participants {
		participant := &db.BunMessageParticipant{
			ID:            uuid.NewString(),
			TenantID:      tctx.TenantID,
			ThreadID:      m.ID,
			ParticipantID: p.ParticipantID,
			Role:          p.Role,
			LastReadAt:    now,
			IsActive:      true,
			CreatedAt:     now,
			UpdatedAt:     now,
			CreatedAction: "CREATE",
			UpdatedAction: "CREATE",
		}
		if tctx.UserID != "" {
			participant.CreatedBy = &tctx.UserID
		}
		if err := s.Repo.CreateParticipant(ctx, participant); err != nil {
			return nil, err
		}
	}

	// Add thread keys for participants (E2EE)
	threadKeys := make([]*db.BunThreadKey, 0, len(input.Keys))
	for _, keyInput := range input.Keys {
		threadKeys = append(threadKeys, &db.BunThreadKey{
			ThreadID:     m.ID,
			UserID:       keyInput.UserID,
			EncryptedKey: keyInput.EncryptedKey,
			CreatedAt:    now,
		})
	}
	if err := s.Repo.SaveThreadKeys(ctx, threadKeys); err != nil {
		return nil, err
	}

	s.cacheDel(ctx, cache.Key("messaging", "thread", m.ID))
	return m, nil
}

func (s *MessagingService) UpdateThread(ctx context.Context, id string, input model.ThreadUpdateInput) (*db.BunMessageThread, error) {
	if err := s.requireActiveParticipant(ctx, id); err != nil {
		return nil, err
	}
	existing, err := s.Repo.FindThreadByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, nil
	}
	if input.Type != nil {
		existing.Type = *input.Type
	}
	if input.IsActive != nil {
		existing.IsActive = *input.IsActive
	}
	existing.UpdatedAt = time.Now()
	existing.UpdatedAction = "UPDATE"

	if err := s.Repo.UpdateThread(ctx, existing); err != nil {
		return nil, err
	}
	s.cacheDel(ctx, cache.Key("messaging", "thread", id))
	return existing, nil
}

func (s *MessagingService) DeleteThread(ctx context.Context, id string) (bool, error) {
	if err := s.requireActiveParticipant(ctx, id); err != nil {
		return false, err
	}
	existing, err := s.Repo.FindThreadByID(ctx, id)
	if err != nil {
		return false, err
	}
	if existing == nil {
		return false, nil
	}
	existing.IsActive = false
	existing.UpdatedAt = time.Now()
	existing.UpdatedAction = "DELETE"
	if err := s.Repo.UpdateThread(ctx, existing); err != nil {
		return false, err
	}
	s.cacheDel(ctx, cache.Key("messaging", "thread", id))
	return true, nil
}

// Message

func (s *MessagingService) GetMessageByID(ctx context.Context, id string) (*db.BunMessage, error) {
	ck := cache.Key("messaging", "message", id)
	var cached db.BunMessage
	if ok, _ := s.cacheGet(ctx, ck, &cached); ok {
		return &cached, nil
	}
	m, err := s.Repo.FindMessageByID(ctx, id)
	if err != nil || m == nil {
		return m, err
	}
	s.cacheSet(ctx, ck, m)
	return m, nil
}

func (s *MessagingService) GetMessagesByThread(ctx context.Context, threadID string) ([]*db.BunMessage, error) {
	if err := s.requireActiveParticipant(ctx, threadID); err != nil {
		return nil, err
	}

	msgs, err := s.Repo.FindMessagesByThread(ctx, threadID)
	if err != nil {
		return nil, err
	}
	return msgs, nil
}

// Message payload caps. Chat messages are short text encrypted with
// AES-GCM; the caps stop a participant (or a spoofed client) from stuffing
// unbounded blobs into the messages table and the Redis stream.
const (
	maxMessageBodyBytes = 64 * 1024 // base64 ciphertext of a chat message
	maxMessageNonceLen  = 64        // base64 of a 12-byte GCM IV
)

func (s *MessagingService) SendMessage(ctx context.Context, input model.MessageInput) (*db.BunMessage, error) {
	tctx := sharedCtx.FromContext(ctx)
	if tctx.UserID == "" {
		return nil, fmt.Errorf("user not authenticated")
	}
	if tctx.TenantID == "" {
		return nil, fmt.Errorf("tenant not identified")
	}

	// E2EE enforcement: every message must carry its AES-GCM nonce. A body
	// without a nonce is plaintext, and plaintext messages would let any
	// thread writer inject unencrypted content that clients render verbatim
	// (bypassing encryption entirely). The body itself must also be present —
	// an empty ciphertext carries no information and only pads the table.
	if strings.TrimSpace(input.Body) == "" {
		return nil, fmt.Errorf("message body is required")
	}
	if strings.TrimSpace(input.Nonce) == "" {
		return nil, fmt.Errorf("nonce is required: messages must be encrypted end-to-end")
	}
	if len(input.Body) > maxMessageBodyBytes {
		return nil, fmt.Errorf("message body exceeds the maximum size of %d bytes", maxMessageBodyBytes)
	}
	if len(input.Nonce) > maxMessageNonceLen {
		return nil, fmt.Errorf("nonce exceeds the maximum size of %d bytes", maxMessageNonceLen)
	}

	if err := s.requireActiveParticipant(ctx, input.ThreadID); err != nil {
		return nil, err
	}

	// New rows belong to the CONVERSATION's tenant, not the sender's active
	// tenant: a cross-tenant member's reply must land in the same tenant as
	// the thread, otherwise it fragments into the sender's tenant and becomes
	// invisible to everyone else.
	thread, err := s.Repo.FindThreadByID(ctx, input.ThreadID)
	if err != nil {
		return nil, err
	}
	if thread == nil {
		return nil, fmt.Errorf("thread not found")
	}

	now := time.Now()

	m := &db.BunMessage{
		ID:            uuid.NewString(),
		TenantID:      thread.TenantID,
		ThreadID:      input.ThreadID,
		SenderID:      tctx.UserID,
		Body:          input.Body,
		Nonce:         input.Nonce,
		IsActive:      true,
		CreatedAt:     now,
		UpdatedAt:     now,
		CreatedAction: "CREATE",
		UpdatedAction: "CREATE",
		CreatedBy:     &tctx.UserID,
	}
	if err := s.Repo.CreateMessage(ctx, m); err != nil {
		return nil, err
	}
	s.cacheDel(ctx, cache.Key("messaging", "message", m.ID), cache.Key("messaging", "thread", input.ThreadID, "messages"))

	s.publishMessage(ctx, m)
	return m, nil
}

func (s *MessagingService) publishMessage(ctx context.Context, msg *db.BunMessage) {
	if s.Cache == nil {
		return
	}
	participantIDs, err := s.Repo.FindParticipantIDsByThread(ctx, msg.ThreadID)
	if err != nil {
		return
	}
	participantsJSON, _ := json.Marshal(participantIDs)
	s.Cache.XAdd(ctx, &redis.XAddArgs{
		Stream: "messaging:messages",
		MaxLen: 10000,
		Approx: true,
		Values: map[string]any{
			"id":           msg.ID,
			"thread_id":    msg.ThreadID,
			"sender_id":    msg.SenderID,
			"body":         msg.Body,
			"nonce":        msg.Nonce,
			"created_at":   msg.CreatedAt.Format(time.RFC3339),
			"participants": string(participantsJSON),
		},
	})
}

func (s *MessagingService) DeleteMessage(ctx context.Context, id string) (bool, error) {
	existing, err := s.Repo.FindMessageByID(ctx, id)
	if err != nil {
		return false, err
	}
	if existing == nil {
		return false, nil
	}
	// Only an active participant of the thread may delete its messages.
	if err := s.requireActiveParticipant(ctx, existing.ThreadID); err != nil {
		return false, err
	}
	existing.IsActive = false
	existing.UpdatedAt = time.Now()
	existing.UpdatedAction = "DELETE"
	if err := s.Repo.UpdateMessage(ctx, existing); err != nil {
		return false, err
	}
	s.cacheDel(ctx, cache.Key("messaging", "message", id))
	return true, nil
}

// Participant

func (s *MessagingService) GetParticipantsByThread(ctx context.Context, threadID string) ([]*db.BunMessageParticipant, error) {
	if err := s.requireActiveParticipant(ctx, threadID); err != nil {
		return nil, err
	}
	return s.Repo.FindParticipantsByThread(ctx, threadID)
}

func (s *MessagingService) AddParticipant(ctx context.Context, input model.ParticipantInput) (*db.BunMessageParticipant, error) {
	tctx := sharedCtx.FromContext(ctx)
	now := time.Now()

	// Only an active participant of the thread may extend it.
	if err := s.requireActiveParticipant(ctx, input.ThreadID); err != nil {
		return nil, err
	}

	// Check if already a participant
	existing, err := s.Repo.FindParticipantByThreadAndUser(ctx, input.ThreadID, input.ParticipantID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		if !existing.IsActive {
			existing.IsActive = true
			existing.UpdatedAt = now
			existing.UpdatedAction = "REACTIVATE"
			if err := s.Repo.UpdateParticipant(ctx, existing); err != nil {
				return nil, err
			}
		}
		return existing, nil
	}

	// The participant row belongs to the conversation's tenant, matching the
	// sibling rows (see SendMessage).
	thread, err := s.Repo.FindThreadByID(ctx, input.ThreadID)
	if err != nil {
		return nil, err
	}
	if thread == nil {
		return nil, fmt.Errorf("thread not found")
	}

	m := &db.BunMessageParticipant{
		ID:            uuid.NewString(),
		TenantID:      thread.TenantID,
		ThreadID:      input.ThreadID,
		ParticipantID: input.ParticipantID,
		Role:          input.Role,
		LastReadAt:    now,
		IsActive:      true,
		CreatedAt:     now,
		UpdatedAt:     now,
		CreatedAction: "CREATE",
		UpdatedAction: "CREATE",
	}
	if tctx.UserID != "" {
		m.CreatedBy = &tctx.UserID
	}
	if err := s.Repo.CreateParticipant(ctx, m); err != nil {
		return nil, err
	}
	return m, nil
}

func (s *MessagingService) RemoveParticipant(ctx context.Context, id string) (bool, error) {
	existing, err := s.Repo.FindParticipantByID(ctx, id)
	if err != nil {
		return false, err
	}
	if existing == nil {
		return false, nil
	}
	// Only an active participant of the thread may remove members.
	if err := s.requireActiveParticipant(ctx, existing.ThreadID); err != nil {
		return false, err
	}
	existing.IsActive = false
	existing.UpdatedAt = time.Now()
	existing.UpdatedAction = "DELETE"
	if err := s.Repo.UpdateParticipant(ctx, existing); err != nil {
		return false, err
	}
	return true, nil
}

// MarkThreadRead moves the caller's read cursor to now, which clears the
// unread badge for that thread.
func (s *MessagingService) MarkThreadRead(ctx context.Context, threadID string) (bool, error) {
	tctx := sharedCtx.FromContext(ctx)
	if tctx.UserID == "" {
		return false, fmt.Errorf("user not authenticated")
	}
	if threadID == "" {
		return false, fmt.Errorf("thread id is required")
	}
	// Only members move a cursor — otherwise anyone could probe thread IDs
	// (a silent no-op today, but fail closed on principle).
	if err := s.requireActiveParticipant(ctx, threadID); err != nil {
		return false, err
	}
	if err := s.Repo.MarkParticipantRead(ctx, threadID, tctx.UserID); err != nil {
		return false, err
	}
	s.cacheDel(ctx, cache.Key("messaging", "thread", threadID, "messages"))
	return true, nil
}

// E2EE Key Methods

// maxPublicKeyBytes bounds a registered JWK (an RSA-2048 JWK is ~700 bytes;
// the cap stops unbounded strings from being stored per user).
const maxPublicKeyBytes = 4096

func (s *MessagingService) RegisterPublicKey(ctx context.Context, publicKey string) (bool, error) {
	tctx := sharedCtx.FromContext(ctx)
	if tctx.UserID == "" {
		return false, fmt.Errorf("unauthenticated")
	}
	if err := validatePublicKeyJWK(publicKey); err != nil {
		return false, err
	}
	m := &db.BunUserPublicKey{
		UserID:    tctx.UserID,
		PublicKey: publicKey,
		CreatedAt: time.Now(),
	}
	if err := s.Repo.SaveUserPublicKey(ctx, m); err != nil {
		return false, err
	}
	return true, nil
}

// validatePublicKeyJWK enforces the shape the E2EE client actually produces:
// a JSON Web Key with kty=RSA carrying a modulus (n) and exponent (e). It
// rejects empty strings and arbitrary blobs so the key store only ever holds
// keys the crypto layer can import. (It cannot prove possession of the
// matching private key — that needs a challenge-response flow, tracked
// separately.)
func validatePublicKeyJWK(publicKey string) error {
	if strings.TrimSpace(publicKey) == "" {
		return fmt.Errorf("public key is required")
	}
	if len(publicKey) > maxPublicKeyBytes {
		return fmt.Errorf("public key exceeds the maximum size of %d bytes", maxPublicKeyBytes)
	}
	var jwk struct {
		Kty string `json:"kty"`
		N   string `json:"n"`
		E   string `json:"e"`
	}
	if err := json.Unmarshal([]byte(publicKey), &jwk); err != nil {
		return fmt.Errorf("public key must be a JSON Web Key")
	}
	if !strings.EqualFold(jwk.Kty, "RSA") || jwk.N == "" || jwk.E == "" {
		return fmt.Errorf("public key must be an RSA JWK with n and e")
	}
	return nil
}

func (s *MessagingService) GetUserPublicKey(ctx context.Context, userID string) (string, error) {
	m, err := s.Repo.FindUserPublicKey(ctx, userID)
	if err != nil {
		return "", err
	}
	if m == nil {
		return "", nil
	}
	return m.PublicKey, nil
}

func (s *MessagingService) GetThreadKey(ctx context.Context, threadID string) (string, error) {
	// Only ACTIVE participants may fetch the wrapped thread key. Without this
	// check a removed participant keeps their key row forever and can still
	// decrypt the whole conversation history.
	if err := s.requireActiveParticipant(ctx, threadID); err != nil {
		return "", err
	}
	m, err := s.Repo.FindThreadKey(ctx, threadID, sharedCtx.UserIDFromCtx(ctx))
	if err != nil {
		return "", err
	}
	if m == nil {
		return "", nil
	}
	return m.EncryptedKey, nil
}
