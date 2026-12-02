package service

import (
	"context"
	"strings"
	"testing"
)

func TestNormalizeBranchProviderRoleNames(t *testing.T) {
	ctx := context.Background()

	t.Run("trims and drops duplicates", func(t *testing.T) {
		svc := &BookingService{}
		got, err := svc.normalizeBranchProviderRoleNames(ctx, []string{" therapist ", "therapist", "", "assistant_ot"})
		if err != nil {
			t.Fatalf("normalizeBranchProviderRoleNames: %v", err)
		}
		if strings.Join(got, ",") != "therapist,assistant_ot" {
			t.Fatalf("expected trimmed dedupe, got %v", got)
		}
	})

	t.Run("keeps the list when no role source is wired", func(t *testing.T) {
		svc := &BookingService{}
		got, err := svc.normalizeBranchProviderRoleNames(ctx, []string{"anything"})
		if err != nil || len(got) != 1 {
			t.Fatalf("expected the name to pass through, got %v err %v", got, err)
		}
	})

	t.Run("rejects a role the branch does not have", func(t *testing.T) {
		svc := &BookingService{ProviderRoleNames: func(context.Context) ([]string, error) {
			return []string{"therapist", "front_desk"}, nil
		}}
		if _, err := svc.normalizeBranchProviderRoleNames(ctx, []string{"surgeon"}); err == nil {
			t.Fatal("expected an unknown role to be rejected")
		}
	})

	t.Run("caps how many roles one service may list", func(t *testing.T) {
		svc := &BookingService{}
		many := make([]string, 13)
		for i := range many {
			many[i] = strings.Repeat("r", i+1)
		}
		if _, err := svc.normalizeBranchProviderRoleNames(ctx, many); err == nil {
			t.Fatal("expected the role list to be capped")
		}
	})
}

func TestValidatePractitionerRoleNeedsNoCheckWithoutAPractitioner(t *testing.T) {
	svc := &BookingService{}
	// An unassigned booking is legal even for a required service; the role is
	// only checked once somebody is named.
	if err := svc.validatePractitionerRole(context.Background(), "type-1", ""); err != nil {
		t.Fatalf("validatePractitionerRole with no practitioner: %v", err)
	}
}

func TestRoleNameMatches(t *testing.T) {
	tests := []struct {
		name    string
		allowed []string
		held    []string
		want    bool
	}{
		{name: "one role matches", allowed: []string{"therapist"}, held: []string{"therapist"}, want: true},
		{name: "any selected role matches", allowed: []string{"therapist", "assistant_ot"}, held: []string{"assistant_ot"}, want: true},
		{name: "no intersection", allowed: []string{"therapist"}, held: []string{"front_desk"}, want: false},
		{name: "empty service role list fails closed", allowed: nil, held: []string{"therapist"}, want: false},
		{name: "empty staff role list fails closed", allowed: []string{"therapist"}, held: nil, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := roleNameMatches(tt.allowed, tt.held); got != tt.want {
				t.Fatalf("roleNameMatches(%v, %v) = %t, want %t", tt.allowed, tt.held, got, tt.want)
			}
		})
	}
}
