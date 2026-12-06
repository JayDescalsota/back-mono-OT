package service

import "testing"

func TestCanonicalVitalConvertsToMetric(t *testing.T) {
	cases := []struct {
		value, unit string
		wantValue   string
		wantUnit    string
	}{
		{"160", "lb", "72.57", "kg"},
		{"160", "lbs", "72.57", "kg"},
		{"76", "kg", "76", "kg"},
		{"76.00", "kg", "76", "kg"},
		{"5'11", "ft'in", "180.34", "cm"},
		{"180", "cm", "180", "cm"},
		{"70", "in", "177.8", "cm"},
		{"98.6", "°F", "37", "°C"},
		{"37", "°C", "37", "°C"},
		{"120/80", "mmHg", "120/80", "mmHg"},
		{"72", "bpm", "72", "bpm"},
	}
	for _, tc := range cases {
		gotValue, gotUnit, err := canonicalVital(tc.value, tc.unit)
		if err != nil {
			t.Fatalf("canonicalVital(%q, %q) returned error: %v", tc.value, tc.unit, err)
		}
		if gotValue != tc.wantValue || gotUnit != tc.wantUnit {
			t.Errorf("canonicalVital(%q, %q) = (%q, %q), want (%q, %q)",
				tc.value, tc.unit, gotValue, gotUnit, tc.wantValue, tc.wantUnit)
		}
	}
}

func TestCanonicalVitalRejectsNonNumericValues(t *testing.T) {
	if _, _, err := canonicalVital("heavy", "lb"); err == nil {
		t.Fatal("expected an error for a non-numeric weight")
	}
	if _, _, err := canonicalVital("5'12", "ft'in"); err == nil {
		t.Fatal("expected an error for inches above 11")
	}
}

func TestSplitVitalValueReturnsMetric(t *testing.T) {
	cases := []struct {
		raw, kind string
		wantValue string
		wantUnit  string
	}{
		{"167.6 lb", "weight", "76.02", "kg"},
		{"62 kg", "weight", "62", "kg"},
		{"180 cm", "height", "180", "cm"},
		{`5'11"`, "height", "180.34", "cm"},
		{"", "weight", "", ""},
	}
	for _, tc := range cases {
		gotValue, gotUnit, err := splitVitalValue(tc.raw, tc.kind)
		if err != nil {
			t.Fatalf("splitVitalValue(%q) returned error: %v", tc.raw, err)
		}
		if gotValue != tc.wantValue || gotUnit != tc.wantUnit {
			t.Errorf("splitVitalValue(%q, %q) = (%q, %q), want (%q, %q)",
				tc.raw, tc.kind, gotValue, gotUnit, tc.wantValue, tc.wantUnit)
		}
	}
}

func TestCanonicalMeasurementStoresMetric(t *testing.T) {
	raw := "160 lb"
	got, err := canonicalMeasurement(&raw, "weight")
	if err != nil {
		t.Fatalf("canonicalMeasurement returned error: %v", err)
	}
	if got == nil || *got != "72.57 kg" {
		t.Fatalf("canonicalMeasurement(%q) = %v, want 72.57 kg", raw, got)
	}

	empty := ""
	got, err = canonicalMeasurement(&empty, "height")
	if err != nil {
		t.Fatalf("canonicalMeasurement returned error: %v", err)
	}
	if got == nil || *got != "" {
		t.Fatalf("canonicalMeasurement(\"\") = %v, want an empty string", got)
	}

	if got, err := canonicalMeasurement(nil, "height"); err != nil || got != nil {
		t.Fatalf("canonicalMeasurement(nil) = (%v, %v), want (nil, nil)", got, err)
	}
}

func TestSameMeasurementIgnoresFormatting(t *testing.T) {
	cases := []struct {
		valueA, unitA, valueB, unitB string
		want                         bool
	}{
		{"76", "kg", "76.00", "kg", true},
		{"76", "kg", "76.004", "kg", true},
		{"76", "kg", "76.02", "kg", true},
		{"170", "cm", "170.2", "cm", true},
		{"76", "kg", "77", "kg", false},
		{"170", "cm", "171", "cm", false},
		{"160", "lb", "160", "kg", false},
		{"120/80", "mmHg", "120/80", "mmHg", true},
		{"120/80", "mmHg", "130/85", "mmHg", false},
	}
	for _, tc := range cases {
		if got := sameMeasurement(tc.valueA, tc.unitA, tc.valueB, tc.unitB); got != tc.want {
			t.Errorf("sameMeasurement(%q, %q, %q, %q) = %v, want %v",
				tc.valueA, tc.unitA, tc.valueB, tc.unitB, got, tc.want)
		}
	}
}
