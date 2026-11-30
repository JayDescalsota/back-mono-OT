package service

import (
	"context"
	"errors"
	"testing"

	notificationdb "github.com/clinicmanager/services/notification/db"
	notificationmodel "github.com/clinicmanager/services/notification/model"
	sharedCtx "github.com/clinicmanager/shared/context"
)

type fakeStore struct {
	created     []*notificationdb.BunNotification
	failWith    error
	preference  *notificationdb.BunNotificationPreference
	subs        []*notificationdb.BunNotificationSubscription
	replaced    []notificationmodel.Topic
	replaceCall int
}

func (f *fakeStore) Create(_ context.Context, n *notificationdb.BunNotification) error {
	if f.failWith != nil {
		return f.failWith
	}
	f.created = append(f.created, n)
	return nil
}

func (f *fakeStore) ListByRecipient(context.Context, string, bool, int) ([]*notificationdb.BunNotification, error) {
	return nil, nil
}

func (f *fakeStore) CountUnread(context.Context, string) (int, error) { return 0, nil }

func (f *fakeStore) MarkRead(context.Context, string, string) error { return nil }

func (f *fakeStore) MarkAllRead(context.Context, string) error { return nil }

func (f *fakeStore) GetPreferences(context.Context, string) (*notificationdb.BunNotificationPreference, []*notificationdb.BunNotificationSubscription, error) {
	return f.preference, f.subs, nil
}

func (f *fakeStore) ReplaceSubscriptions(_ context.Context, _ string, topics []notificationmodel.Topic) error {
	f.replaceCall++
	f.replaced = topics
	return nil
}

func tenantCtx() context.Context {
	ctx := context.Background()
	ctx = sharedCtx.SetTenantID(ctx, "tenant-1")
	ctx = sharedCtx.SetBranchID(ctx, "branch-1")
	ctx = sharedCtx.SetUserID(ctx, "user-1")
	return ctx
}

func TestNotifyFanOutDeduplicatesRecipients(t *testing.T) {
	store := &fakeStore{}
	svc := NewNotificationService(store, nil)

	err := svc.Notify(tenantCtx(),
		New("user-1", ModuleBooking, ActionCreated, "New message", "First copy.", "", ""),
		New("user-1", ModuleBooking, ActionCreated, "New message", "Duplicate copy.", "", ""),
		New("user-2", ModuleBooking, ActionCreated, "New message", "Second recipient.", "", ""),
	)
	if err != nil {
		t.Fatalf("Notify returned error: %v", err)
	}
	if len(store.created) != 2 {
		t.Fatalf("expected 2 notifications after dedupe, got %d", len(store.created))
	}
	for _, n := range store.created {
		if n.TenantID != "tenant-1" || n.BranchID != "branch-1" {
			t.Fatalf("expected tenant/branch from context, got %q/%q", n.TenantID, n.BranchID)
		}
		if n.ID == "" {
			t.Fatal("expected a generated id")
		}
		if n.Module != ModuleBooking || n.Action != ActionCreated {
			t.Fatalf("expected topic booking.created, got %s.%s", n.Module, n.Action)
		}
		if n.Type != "booking.created" {
			t.Fatalf("expected type to mirror the topic, got %q", n.Type)
		}
	}
}

func TestNotifySkipsEmptyRecipientsAndMessages(t *testing.T) {
	store := &fakeStore{}
	svc := NewNotificationService(store, nil)

	err := svc.Notify(tenantCtx(),
		New("", ModuleBooking, ActionCreated, "New message", "No recipient.", "", ""),
		New("user-1", ModuleBooking, ActionCreated, "", "No title.", "", ""),
	)
	if err != nil {
		t.Fatalf("Notify returned error: %v", err)
	}
	if len(store.created) != 0 {
		t.Fatalf("expected nothing stored, got %d", len(store.created))
	}
}

func TestNotifySurfacesStoreFailure(t *testing.T) {
	store := &fakeStore{failWith: errors.New("db down")}
	svc := NewNotificationService(store, nil)

	err := svc.Notify(tenantCtx(), New("user-1", ModuleBooking, ActionCreated, "New message", "Body.", "", ""))
	if err == nil {
		t.Fatal("expected the storage error to be returned")
	}
}

func TestNotifyAppointmentSkipsUnassigned(t *testing.T) {
	store := &fakeStore{}
	svc := NewNotificationService(store, nil)

	if err := svc.NotifyAppointment(tenantCtx(), "", ModuleBooking, ActionCreated, "New appointment", "Body.", "appointment-1"); err != nil {
		t.Fatalf("NotifyAppointment returned error: %v", err)
	}
	if len(store.created) != 0 {
		t.Fatalf("expected no notification without a practitioner, got %d", len(store.created))
	}
}

func TestUnconfiguredUserIsSubscribedToEverything(t *testing.T) {
	store := &fakeStore{}
	svc := NewNotificationService(store, nil)

	topics, err := svc.Subscriptions(tenantCtx())
	if err != nil {
		t.Fatalf("Subscriptions returned error: %v", err)
	}
	if len(topics) != len(notificationmodel.Catalog) {
		t.Fatalf("expected the whole catalog by default, got %d of %d", len(topics), len(notificationmodel.Catalog))
	}
}

func TestConfiguredUserOnlyGetsEnabledTopics(t *testing.T) {
	store := &fakeStore{
		preference: &notificationdb.BunNotificationPreference{Configured: true},
		subs: []*notificationdb.BunNotificationSubscription{
			{Module: ModuleBooking, Action: ActionCreated},
		},
	}
	svc := NewNotificationService(store, nil)

	topics, err := svc.Subscriptions(tenantCtx())
	if err != nil {
		t.Fatalf("Subscriptions returned error: %v", err)
	}
	if len(topics) != 1 || topics[0].Key() != "booking.created" {
		t.Fatalf("expected only booking.created, got %+v", topics)
	}
}

func TestNotifySkipsTopicsTheRecipientUnsubscribedFrom(t *testing.T) {
	store := &fakeStore{
		preference: &notificationdb.BunNotificationPreference{Configured: true},
		subs: []*notificationdb.BunNotificationSubscription{
			{Module: ModuleBooking, Action: ActionCreated},
		},
	}
	svc := NewNotificationService(store, nil)

	err := svc.Notify(tenantCtx(), New("user-1", ModuleBooking, ActionCancelled, "Appointment cancelled", "Body.", "", ""))
	if err != nil {
		t.Fatalf("Notify returned error: %v", err)
	}
	if len(store.created) != 0 {
		t.Fatalf("expected the unsubscribed topic to be filtered out, got %d rows", len(store.created))
	}
}

func TestSetSubscriptionsValidatesAndDeduplicates(t *testing.T) {
	store := &fakeStore{}
	svc := NewNotificationService(store, nil)

	saved, err := svc.SetSubscriptions(tenantCtx(), []notificationmodel.Topic{
		{Module: ModuleBooking, Action: ActionCreated},
		{Module: ModuleBooking, Action: ActionCreated},
		{Module: ModuleBooking, Action: ActionCancelled},
	})
	if err != nil {
		t.Fatalf("SetSubscriptions returned error: %v", err)
	}
	if len(saved) != 2 {
		t.Fatalf("expected 2 unique topics, got %d", len(saved))
	}
	if store.replaceCall != 1 || len(store.replaced) != 2 {
		t.Fatalf("expected one replace call with 2 topics, got %d/%d", store.replaceCall, len(store.replaced))
	}
}

func TestSetSubscriptionsRejectsUnknownTopic(t *testing.T) {
	store := &fakeStore{}
	svc := NewNotificationService(store, nil)

	if _, err := svc.SetSubscriptions(tenantCtx(), []notificationmodel.Topic{{Module: "billing", Action: "refunded"}}); err == nil {
		t.Fatal("expected an unknown topic to be rejected")
	}
	if store.replaceCall != 0 {
		t.Fatal("expected nothing to be persisted for an invalid selection")
	}
}

func TestUnselectAllPersistsAnEmptySelection(t *testing.T) {
	store := &fakeStore{}
	svc := NewNotificationService(store, nil)

	saved, err := svc.SetSubscriptions(tenantCtx(), nil)
	if err != nil {
		t.Fatalf("SetSubscriptions returned error: %v", err)
	}
	if len(saved) != 0 {
		t.Fatalf("expected an empty selection, got %d", len(saved))
	}
	if store.replaceCall != 1 {
		t.Fatal("expected the empty selection to be persisted so it is not treated as 'all'")
	}
}
