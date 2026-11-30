package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	notificationdb "github.com/clinicmanager/services/notification/db"
	notificationmodel "github.com/clinicmanager/services/notification/model"
	sharedCtx "github.com/clinicmanager/shared/context"
)

// Modules and actions pair up into the topics users subscribe to.
const (
	ModuleBooking = "booking"

	ActionCreated     = "created"
	ActionConfirmed   = "confirmed"
	ActionCancelled   = "cancelled"
	ActionRescheduled = "rescheduled"
	ActionAssigned    = "assigned"
)

const (
	entityAppointment = "appointment"
)

// RedisNotificationStream carries saved notifications to the SSE endpoint so
// the bell updates without polling.
const RedisNotificationStream = "notifications:events"

// NotificationStore is the persistence surface the service needs. Declared
// as an interface (like FundsLedger in booking) so the service can be tested
// without a database.
type NotificationStore interface {
	Create(ctx context.Context, n *notificationdb.BunNotification) error
	ListByRecipient(ctx context.Context, recipientID string, unreadOnly bool, limit int) ([]*notificationdb.BunNotification, error)
	CountUnread(ctx context.Context, recipientID string) (int, error)
	MarkRead(ctx context.Context, recipientID, id string) error
	MarkAllRead(ctx context.Context, recipientID string) error
	GetPreferences(ctx context.Context, userID string) (*notificationdb.BunNotificationPreference, []*notificationdb.BunNotificationSubscription, error)
	ReplaceSubscriptions(ctx context.Context, userID string, topics []notificationmodel.Topic) error
}

type NotificationService struct {
	Repo  NotificationStore
	Cache *redis.Client
}

func NewNotificationService(repo NotificationStore, cache *redis.Client) *NotificationService {
	return &NotificationService{Repo: repo, Cache: cache}
}

// New builds an unsaved notification. Module and action define the topic that
// subscription preferences are matched against.
func New(recipientID, module, action, title, body, entityType, entityID string) *notificationdb.BunNotification {
	now := time.Now()
	n := &notificationdb.BunNotification{
		ID:            uuid.NewString(),
		RecipientID:   recipientID,
		Type:          module + "." + action,
		Module:        module,
		Action:        action,
		Title:         title,
		Body:          body,
		IsActive:      true,
		CreatedAt:     now,
		UpdatedAt:     now,
		CreatedAction: "CREATE",
		UpdatedAction: "CREATE",
	}
	if entityType != "" {
		n.EntityType = &entityType
	}
	if entityID != "" {
		n.EntityID = &entityID
	}
	return n
}

// Topics is the subscribable catalog shown in the preference checklist.
func (s *NotificationService) Topics() []notificationmodel.Topic {
	return notificationmodel.Catalog
}

// Subscriptions returns the topics a user currently receives. A user who has
// never opened the checklist is subscribed to everything.
func (s *NotificationService) Subscriptions(ctx context.Context) ([]notificationmodel.Topic, error) {
	userID := sharedCtx.UserIDFromCtx(ctx)
	if userID == "" {
		return nil, fmt.Errorf("user not authenticated")
	}
	preference, subscriptions, err := s.Repo.GetPreferences(ctx, userID)
	if err != nil {
		return nil, err
	}
	if preference == nil {
		return notificationmodel.Catalog, nil
	}
	enabled := make(map[string]struct{}, len(subscriptions))
	for _, subscription := range subscriptions {
		enabled[subscription.Module+"."+subscription.Action] = struct{}{}
	}
	out := make([]notificationmodel.Topic, 0, len(enabled))
	for _, topic := range notificationmodel.Catalog {
		if _, ok := enabled[topic.Key()]; ok {
			out = append(out, topic)
		}
	}
	return out, nil
}

// SetSubscriptions replaces the user's enabled topics. Every pair is checked
// against the catalog so a stale client cannot invent topics.
func (s *NotificationService) SetSubscriptions(ctx context.Context, topics []notificationmodel.Topic) ([]notificationmodel.Topic, error) {
	userID := sharedCtx.UserIDFromCtx(ctx)
	if userID == "" {
		return nil, fmt.Errorf("user not authenticated")
	}
	seen := make(map[string]struct{}, len(topics))
	valid := make([]notificationmodel.Topic, 0, len(topics))
	for _, topic := range topics {
		catalogTopic, ok := notificationmodel.LookupTopic(topic.Module, topic.Action)
		if !ok {
			return nil, fmt.Errorf("unknown notification topic %s.%s", topic.Module, topic.Action)
		}
		if _, duplicate := seen[catalogTopic.Key()]; duplicate {
			continue
		}
		seen[catalogTopic.Key()] = struct{}{}
		valid = append(valid, catalogTopic)
	}
	if err := s.Repo.ReplaceSubscriptions(ctx, userID, valid); err != nil {
		return nil, err
	}
	return valid, nil
}

// Notify persists one inbox row per recipient that is subscribed to the
// notification's topic. Duplicate recipients collapse, ids are generated, and
// storage errors are surfaced so callers know the event was lost.
func (s *NotificationService) Notify(ctx context.Context, notifications ...*notificationdb.BunNotification) error {
	tctx := sharedCtx.FromContext(ctx)
	seen := make(map[string]struct{}, len(notifications))
	for _, n := range notifications {
		if n == nil || n.RecipientID == "" {
			continue
		}
		if _, duplicate := seen[n.RecipientID]; duplicate {
			continue
		}
		seen[n.RecipientID] = struct{}{}

		n.TenantID = tctx.TenantID
		n.BranchID = tctx.BranchID
		if n.Title == "" || n.Body == "" {
			continue
		}
		subscribed, err := s.isSubscribed(ctx, n.RecipientID, n.Module, n.Action)
		if err != nil {
			return fmt.Errorf("check notification subscription: %w", err)
		}
		if !subscribed {
			continue
		}
		if utf8.RuneCountInString(n.Title) > 160 {
			n.Title = string([]rune(n.Title)[:160])
		}
		if utf8.RuneCountInString(n.Body) > 500 {
			n.Body = string([]rune(n.Body)[:500])
		}
		if err := s.Repo.Create(ctx, n); err != nil {
			return fmt.Errorf("create notification: %w", err)
		}
		s.publish(ctx, n)
	}
	return nil
}

// isSubscribed applies the "never configured means everything" default.
func (s *NotificationService) isSubscribed(ctx context.Context, userID, module, action string) (bool, error) {
	preference, subscriptions, err := s.Repo.GetPreferences(ctx, userID)
	if err != nil {
		return false, err
	}
	if preference == nil {
		return true, nil
	}
	for _, subscription := range subscriptions {
		if subscription.Module == module && subscription.Action == action {
			return true, nil
		}
	}
	return false, nil
}

// publish pushes the saved notification onto the Redis stream the SSE handler
// tails. Realtime delivery is best-effort; the row is already persisted.
func (s *NotificationService) publish(ctx context.Context, n *notificationdb.BunNotification) {
	if s.Cache == nil {
		return
	}
	entityType := ""
	if n.EntityType != nil {
		entityType = *n.EntityType
	}
	entityID := ""
	if n.EntityID != nil {
		entityID = *n.EntityID
	}
	payload, err := json.Marshal(map[string]any{
		"id":           n.ID,
		"recipient_id": n.RecipientID,
		"module":       n.Module,
		"action":       n.Action,
		"title":        n.Title,
		"body":         n.Body,
		"entity_type":  entityType,
		"entity_id":    entityID,
		"created_at":   n.CreatedAt.UTC().Format(time.RFC3339),
	})
	if err != nil {
		return
	}
	_ = s.Cache.XAdd(ctx, &redis.XAddArgs{
		Stream: RedisNotificationStream,
		MaxLen: 1000,
		Approx: true,
		Values: map[string]any{
			"recipient_id": n.RecipientID,
			"payload":      string(payload),
		},
	}).Err()
}

// NotifyAppointment fans an appointment event out to the practitioner working
// it. An appointment with no assigned practitioner has nobody to notify.
func (s *NotificationService) NotifyAppointment(
	ctx context.Context,
	practitionerID, module, action, title, body, appointmentID string,
) error {
	if practitionerID == "" {
		return nil
	}
	return s.Notify(ctx, New(practitionerID, module, action, title, body, entityAppointment, appointmentID))
}

func (s *NotificationService) List(ctx context.Context, unreadOnly bool, limit int) ([]*notificationdb.BunNotification, error) {
	userID := sharedCtx.UserIDFromCtx(ctx)
	if userID == "" {
		return nil, fmt.Errorf("user not authenticated")
	}
	return s.Repo.ListByRecipient(ctx, userID, unreadOnly, limit)
}

func (s *NotificationService) UnreadCount(ctx context.Context) (int, error) {
	userID := sharedCtx.UserIDFromCtx(ctx)
	if userID == "" {
		return 0, fmt.Errorf("user not authenticated")
	}
	return s.Repo.CountUnread(ctx, userID)
}

func (s *NotificationService) MarkRead(ctx context.Context, id string) error {
	userID := sharedCtx.UserIDFromCtx(ctx)
	if userID == "" {
		return fmt.Errorf("user not authenticated")
	}
	return s.Repo.MarkRead(ctx, userID, id)
}

func (s *NotificationService) MarkAllRead(ctx context.Context) error {
	userID := sharedCtx.UserIDFromCtx(ctx)
	if userID == "" {
		return fmt.Errorf("user not authenticated")
	}
	return s.Repo.MarkAllRead(ctx, userID)
}
