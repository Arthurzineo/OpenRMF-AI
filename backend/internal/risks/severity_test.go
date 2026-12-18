package risks

import "testing"

func TestSeverityLabel(t *testing.T) {
	tests := []struct {
		name string
		in   Severity
		want string
	}{
		{name: "below range", in: 0, want: ""},
		{name: "low lower", in: 1, want: "low"},
		{name: "low upper", in: 4, want: "low"},
		{name: "medium lower", in: 5, want: "medium"},
		{name: "medium upper", in: 9, want: "medium"},
		{name: "high lower", in: 10, want: "high"},
		{name: "high upper", in: 16, want: "high"},
		{name: "critical lower", in: 17, want: "critical"},
		{name: "critical upper", in: 25, want: "critical"},
		{name: "above range", in: 26, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.in.Label(); got != tt.want {
				t.Fatalf("Label() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestComputeSeverityBoundaries(t *testing.T) {
	tests := []struct {
		name        string
		impact      int
		probability int
		wantScore   Severity
		wantLabel   string
	}{
		{name: "minimum low", impact: 1, probability: 1, wantScore: 1, wantLabel: "low"},
		{name: "low upper", impact: 1, probability: 4, wantScore: 4, wantLabel: "low"},
		{name: "medium lower", impact: 1, probability: 5, wantScore: 5, wantLabel: "medium"},
		{name: "medium upper", impact: 3, probability: 3, wantScore: 9, wantLabel: "medium"},
		{name: "high lower", impact: 2, probability: 5, wantScore: 10, wantLabel: "high"},
		{name: "high upper", impact: 4, probability: 4, wantScore: 16, wantLabel: "high"},
		{name: "critical lower", impact: 5, probability: 4, wantScore: 20, wantLabel: "critical"},
		{name: "critical upper", impact: 5, probability: 5, wantScore: 25, wantLabel: "critical"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := computeSeverity(tt.impact, tt.probability)
			if got == nil {
				t.Fatal("computeSeverity() = nil, want severity")
			}
			if *got != tt.wantScore {
				t.Fatalf("computeSeverity() score = %d, want %d", *got, tt.wantScore)
			}
			if got.Label() != tt.wantLabel {
				t.Fatalf("computeSeverity().Label() = %q, want %q", got.Label(), tt.wantLabel)
			}
		})
	}
}

func TestComputeSeverityInvalidRange(t *testing.T) {
	tests := []struct {
		name        string
		impact      int
		probability int
	}{
		{name: "impact below range", impact: 0, probability: 3},
		{name: "impact above range", impact: 6, probability: 3},
		{name: "probability below range", impact: 3, probability: 0},
		{name: "probability above range", impact: 3, probability: 6},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := computeSeverity(tt.impact, tt.probability); got != nil {
				t.Fatalf("computeSeverity() = %d, want nil", *got)
			}
		})
	}
}

func TestEnumValid(t *testing.T) {
	if !SourceManual.Valid() {
		t.Fatal("SourceManual should be valid")
	}
	if Source("unknown").Valid() {
		t.Fatal("unknown source should be invalid")
	}
	if !CategoryPrivacy.Valid() {
		t.Fatal("CategoryPrivacy should be valid")
	}
	if Category("unknown").Valid() {
		t.Fatal("unknown category should be invalid")
	}
	if !StatusNew.Valid() {
		t.Fatal("StatusNew should be valid")
	}
	if Status("unknown").Valid() {
		t.Fatal("unknown status should be invalid")
	}
	if !TreatmentDecisionMitigate.Valid() {
		t.Fatal("TreatmentDecisionMitigate should be valid")
	}
	if TreatmentDecision("unknown").Valid() {
		t.Fatal("unknown treatment decision should be invalid")
	}
	if !Severity(25).Valid() {
		t.Fatal("Severity(25) should be valid")
	}
	if Severity(26).Valid() {
		t.Fatal("Severity(26) should be invalid")
	}
}
