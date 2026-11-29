package service

import (
	"testing"

	"github.com/clinicmanager/services/messaging/graph/model"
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
