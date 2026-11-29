package service

import (
	"context"
	"strings"
	"testing"
)

func TestCreateAppointmentTypeValidatesCatalogInputBeforePersistence(t *testing.T) {
	service := &BookingService{
		ServiceCatalogAuthorization: func(context.Context, string) error { return nil },
	}
	tests := []struct {
		name           string
		code           string
		serviceName    string
		disciplineMode string
		disciplineIDs  []string
		wantError      string
	}{
		{
			name:           "name without letters or numbers",
			code:           "",
			serviceName:    "!!!",
			disciplineMode: "hidden",
			wantError:      "service code",
		},
		{
			name:           "missing service name",
			code:           "initial-service",
			disciplineMode: "hidden",
			wantError:      "service name is required",
		},
		{
			name:           "required discipline missing",
			code:           "initial-service",
			serviceName:    "Initial Service",
			disciplineMode: "required",
			wantError:      "select at least one discipline",
		},
		{
			name:           "discipline selected for hidden mode",
			code:           "initial-service",
			serviceName:    "Initial Service",
			disciplineMode: "hidden",
			disciplineIDs:  []string{"00000000-0000-4000-8000-000000000001"},
			wantError:      "only be selected",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := service.CreateAppointmentType(
				context.Background(),
				tt.code,
				tt.serviceName,
				tt.disciplineMode,
				tt.disciplineIDs,
			)
			if err == nil || !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("CreateAppointmentType() error = %v, want text %q", err, tt.wantError)
			}
		})
	}
}

func TestNormalizeCatalogCode(t *testing.T) {
	tests := map[string]string{
		"Regular Therapy":               "regular_therapy",
		"Physical Therapy (PT)":         "physical_therapy",
		"  Initial Consultation  ":      "initial_consultation",
		"Assessment / Evaluation":       "assessment_evaluation",
		"Group Therapy — Social Skills": "group_therapy_social_skills",
	}
	for name, want := range tests {
		if got := normalizeCatalogCode(name); got != want {
			t.Errorf("normalizeCatalogCode(%q) = %q, want %q", name, got, want)
		}
	}
}
