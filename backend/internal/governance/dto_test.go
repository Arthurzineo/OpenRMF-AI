package governance

import (
	"errors"
	"testing"
	"time"
)

func TestToResponseNormalizesReviewDatesToUTC(t *testing.T) {
	utcMidnight := time.Date(2027, time.June, 1, 0, 0, 0, 0, time.UTC)
	local := utcMidnight.In(time.FixedZone("local", -3*60*60))
	got := ToResponse(&GovernanceItem{LastReviewAt: &local, NextReviewAt: &local, CreatedAt: local, UpdatedAt: local})
	if got.LastReviewAt == nil || *got.LastReviewAt != "2027-06-01T00:00:00Z" || got.NextReviewAt == nil || *got.NextReviewAt != "2027-06-01T00:00:00Z" {
		t.Fatalf("review dates should preserve UTC calendar date: %#v", got)
	}
}

func TestEnumValidation(t *testing.T) {
	validTypes := []Type{
		TypeAIPolicy,
		TypeRolesResponsibilities,
		TypeRiskAppetite,
		TypeApprovalCriteria,
		TypeReviewFrequency,
		TypeDocumentationRequirement,
		TypeIncidentResponseCriteria,
		TypeOther,
	}
	for _, typ := range validTypes {
		if !typ.Valid() {
			t.Fatalf("Type(%q).Valid() = false, want true", typ)
		}
	}
	if Type("unknown").Valid() {
		t.Fatal(`Type("unknown").Valid() = true, want false`)
	}

	validStatuses := []Status{
		StatusDraft,
		StatusActive,
		StatusUnderReview,
		StatusDeprecated,
	}
	for _, status := range validStatuses {
		if !status.Valid() {
			t.Fatalf("Status(%q).Valid() = false, want true", status)
		}
	}
	if Status("unknown").Valid() {
		t.Fatal(`Status("unknown").Valid() = true, want false`)
	}
}

func TestCreateRequestValidate(t *testing.T) {
	low := -1
	high := 6
	malformedTimestamp := "2026-05-14 10:30:00"
	validLastReviewAt := "2026-05-14T10:30:00Z"
	validNextReviewAt := "2026-06-14T10:30:00Z"
	level := 3

	tests := []struct {
		name      string
		request   CreateRequest
		wantField string
		wantErr   bool
	}{
		{
			name:      "missing type",
			request:   CreateRequest{Title: "AI usage policy", Status: string(StatusDraft)},
			wantField: "type",
			wantErr:   true,
		},
		{
			name:      "invalid type",
			request:   CreateRequest{Type: "charter", Title: "AI usage policy", Status: string(StatusDraft)},
			wantField: "type",
			wantErr:   true,
		},
		{
			name:      "missing title",
			request:   CreateRequest{Type: string(TypeAIPolicy), Status: string(StatusDraft)},
			wantField: "title",
			wantErr:   true,
		},
		{
			name:      "empty title",
			request:   CreateRequest{Type: string(TypeAIPolicy), Title: "   ", Status: string(StatusDraft)},
			wantField: "title",
			wantErr:   true,
		},
		{
			name:      "missing status",
			request:   CreateRequest{Type: string(TypeAIPolicy), Title: "AI usage policy"},
			wantField: "status",
			wantErr:   true,
		},
		{
			name:      "invalid status",
			request:   CreateRequest{Type: string(TypeAIPolicy), Title: "AI usage policy", Status: "published"},
			wantField: "status",
			wantErr:   true,
		},
		{
			name:      "maturity level below range",
			request:   CreateRequest{Type: string(TypeAIPolicy), Title: "AI usage policy", Status: string(StatusDraft), MaturityLevel: &low},
			wantField: "maturity_level",
			wantErr:   true,
		},
		{
			name:      "maturity level above range",
			request:   CreateRequest{Type: string(TypeAIPolicy), Title: "AI usage policy", Status: string(StatusDraft), MaturityLevel: &high},
			wantField: "maturity_level",
			wantErr:   true,
		},
		{
			name:      "malformed last review timestamp",
			request:   CreateRequest{Type: string(TypeAIPolicy), Title: "AI usage policy", Status: string(StatusDraft), LastReviewAt: &malformedTimestamp},
			wantField: "last_review_at",
			wantErr:   true,
		},
		{
			name:      "malformed next review timestamp",
			request:   CreateRequest{Type: string(TypeAIPolicy), Title: "AI usage policy", Status: string(StatusDraft), NextReviewAt: &malformedTimestamp},
			wantField: "next_review_at",
			wantErr:   true,
		},
		{
			name: "happy path",
			request: CreateRequest{
				Type:          string(TypeAIPolicy),
				Title:         "AI usage policy",
				Status:        string(StatusDraft),
				MaturityLevel: &level,
				LastReviewAt:  &validLastReviewAt,
				NextReviewAt:  &validNextReviewAt,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errs, err := tt.request.Validate()
			if tt.wantErr {
				if !errors.Is(err, ErrInvalid) {
					t.Fatalf("Validate() error = %v, want %v", err, ErrInvalid)
				}
				if len(errs[tt.wantField]) == 0 {
					t.Fatalf("Validate() errors[%q] is empty; got %#v", tt.wantField, errs)
				}
				return
			}
			if err != nil {
				t.Fatalf("Validate() error = %v", err)
			}
			if errs != nil {
				t.Fatalf("Validate() errors = %#v, want nil", errs)
			}
		})
	}
}

func TestUpdateRequestValidate(t *testing.T) {
	title := "   "
	invalidType := "charter"
	validType := string(TypeRiskAppetite)
	invalidStatus := "published"
	validStatus := string(StatusUnderReview)
	malformedTimestamp := "14-05-2026"
	validLastReviewAt := "2026-05-14T10:30:00Z"
	validNextReviewAt := "2026-06-14T10:30:00Z"
	low := -1
	high := 6
	level := 4

	tests := []struct {
		name      string
		request   UpdateRequest
		wantField string
		wantErr   bool
	}{
		{name: "invalid type", request: UpdateRequest{Type: &invalidType}, wantField: "type", wantErr: true},
		{name: "empty title", request: UpdateRequest{Title: &title}, wantField: "title", wantErr: true},
		{name: "invalid status", request: UpdateRequest{Status: &invalidStatus}, wantField: "status", wantErr: true},
		{name: "maturity level below range", request: UpdateRequest{MaturityLevel: &low}, wantField: "maturity_level", wantErr: true},
		{name: "maturity level above range", request: UpdateRequest{MaturityLevel: &high}, wantField: "maturity_level", wantErr: true},
		{name: "malformed last review timestamp", request: UpdateRequest{LastReviewAt: &malformedTimestamp}, wantField: "last_review_at", wantErr: true},
		{name: "malformed next review timestamp", request: UpdateRequest{NextReviewAt: &malformedTimestamp}, wantField: "next_review_at", wantErr: true},
		{name: "happy path empty", request: UpdateRequest{}},
		{
			name: "happy path populated",
			request: UpdateRequest{
				Type:          &validType,
				Status:        &validStatus,
				MaturityLevel: &level,
				LastReviewAt:  &validLastReviewAt,
				NextReviewAt:  &validNextReviewAt,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errs, err := tt.request.Validate()
			if tt.wantErr {
				if !errors.Is(err, ErrInvalid) {
					t.Fatalf("Validate() error = %v, want %v", err, ErrInvalid)
				}
				if len(errs[tt.wantField]) == 0 {
					t.Fatalf("Validate() errors[%q] is empty; got %#v", tt.wantField, errs)
				}
				return
			}
			if err != nil {
				t.Fatalf("Validate() error = %v", err)
			}
			if errs != nil {
				t.Fatalf("Validate() errors = %#v, want nil", errs)
			}
		})
	}
}

func TestSeverityLimit(t *testing.T) {
	for _, c := range []struct {
		kind  string
		limit int
		valid bool
	}{{"risk_appetite", 0, true}, {"risk_appetite", 25, true}, {"risk_appetite", 26, false}, {"risk_appetite", -1, false}, {"ai_policy", 5, false}} {
		_, err := (UpdateRequest{Type: &c.kind, SeverityLimit: &c.limit}).Validate()
		if (err == nil) != c.valid {
			t.Errorf("unexpected validation: %+v", c)
		}
	}
}
