package service

import (
	"context"
	"testing"

	"github.com/clinicmanager/services/messaging/graph/model"
	sharedCtx "github.com/clinicmanager/shared/context"
)

func TestDirectThreadKeyIsCanonicalForParticipantPair(t *testing.T) {
	input := model.ThreadInput{
		Type: "DIRECT",
		Participants: []*model.ParticipantRefInput{
			{ParticipantID: "user-b"},
			{ParticipantID: "user-a"},
			{ParticipantID: "user-a"},
		},
	}

	key := directThreadKey("user-a", input)
	if key == nil || *key != "user-a:user-b" {
		t.Fatalf("expected canonical pair key user-a:user-b, got %v", key)
	}
}

func TestDirectThreadKeyDoesNotApplyToGroupThreads(t *testing.T) {
	input := model.ThreadInput{
		Type: "group",
		Participants: []*model.ParticipantRefInput{
			{ParticipantID: "user-b"},
		},
	}

	if key := directThreadKey("user-a", input); key != nil {
		t.Fatalf("expected no direct key for a group thread, got %q", *key)
	}
}

// authedCtx builds a request context carrying a user and tenant, the minimum
// the messaging service needs before it starts validating a payload.
func authedCtx(userID, tenantID string) context.Context {
	return sharedCtx.SetTenantID(sharedCtx.SetUserID(context.Background(), userID), tenantID)
}

// SendMessage rejects payloads that would bypass or abuse E2EE before it ever
// touches the database, so these run against a service with no repository.
func TestSendMessageRejectsEmptyBody(t *testing.T) {
	svc := NewMessagingService(nil, nil)
	_, err := svc.SendMessage(authedCtx("user-a", "tenant-1"), model.MessageInput{
		ThreadID: "thread-1",
		Body:     "   ",
		Nonce:    "nonce-1",
	})
	if err == nil {
		t.Fatal("expected an empty body to be rejected")
	}
}

func TestSendMessageRejectsMissingNonce(t *testing.T) {
	svc := NewMessagingService(nil, nil)
	_, err := svc.SendMessage(authedCtx("user-a", "tenant-1"), model.MessageInput{
		ThreadID: "thread-1",
		Body:     "cipher-text",
		Nonce:    "",
	})
	if err == nil {
		t.Fatal("expected a missing nonce to be rejected")
	}
}

func TestSendMessageRejectsOversizedPayloads(t *testing.T) {
	svc := NewMessagingService(nil, nil)

	_, err := svc.SendMessage(authedCtx("user-a", "tenant-1"), model.MessageInput{
		ThreadID: "thread-1",
		Body:     string(make([]byte, maxMessageBodyBytes+1)),
		Nonce:    "nonce-1",
	})
	if err == nil {
		t.Fatal("expected an oversized body to be rejected")
	}

	_, err = svc.SendMessage(authedCtx("user-a", "tenant-1"), model.MessageInput{
		ThreadID: "thread-1",
		Body:     "cipher-text",
		Nonce:    string(make([]byte, maxMessageNonceLen+1)),
	})
	if err == nil {
		t.Fatal("expected an oversized nonce to be rejected")
	}
}
