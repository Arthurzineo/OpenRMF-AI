package projects

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestEnumValidation(t *testing.T) {
	validAITypes := []AIType{
		AITypeLLMChatbot,
		AITypeRAG,
		AITypeClassicalML,
		AITypeComputerVision,
		AITypeRecommendationSystem,
		AITypeAutonomousAgent,
		AITypeThirdPartyAI,
		AITypeSecurityAI,
		AITypeOther,
	}
	for _, aiType := range validAITypes {
		if !aiType.Valid() {
			t.Fatalf("AIType(%q).Valid() = false, want true", aiType)
		}
	}
	if AIType("unknown").Valid() {
		t.Fatal(`AIType("unknown").Valid() = true, want false`)
	}

	validEnvironments := []Environment{
		EnvironmentIdeation,
		EnvironmentDevelopment,
		EnvironmentHomologation,
		EnvironmentProduction,
		EnvironmentSuspended,
		EnvironmentRetired,
	}
	for _, environment := range validEnvironments {
		if !environment.Valid() {
			t.Fatalf("Environment(%q).Valid() = false, want true", environment)
		}
	}
	if Environment("unknown").Valid() {
		t.Fatal(`Environment("unknown").Valid() = true, want false`)
	}

	validStatuses := []Status{
		StatusDraft,
		StatusUnderAssessment,
		StatusApproved,
		StatusInProduction,
		StatusSuspended,
		StatusRetired,
	}
	for _, status := range validStatuses {
		if !status.Valid() {
			t.Fatalf("Status(%q).Valid() = false, want true", status)
		}
	}
	if Status("unknown").Valid() {
		t.Fatal(`Status("unknown").Valid() = true, want false`)
	}

	validCriticalities := []Criticality{
		CriticalityLow,
		CriticalityMedium,
		CriticalityHigh,
		CriticalityCritical,
	}
	for _, criticality := range validCriticalities {
		if !criticality.Valid() {
			t.Fatalf("Criticality(%q).Valid() = false, want true", criticality)
		}
	}
	if Criticality("unknown").Valid() {
		t.Fatal(`Criticality("unknown").Valid() = true, want false`)
	}
}

func TestCreateRequestValidate(t *testing.T) {
	invalidEnvironment := "pilot"
	validEnvironment := string(EnvironmentDevelopment)
	invalidCriticality := "urgent"
	validCriticality := string(CriticalityHigh)
	invalidOwnerUserID := "not-a-uuid"
	validOwnerUserID := "f4fd2641-f97a-4cf1-9c96-04f87cb9f5a2"

	tests := []struct {
		name      string
		request   CreateRequest
		wantField string
		wantErr   bool
	}{
		{
			name:      "missing name",
			request:   CreateRequest{AIType: string(AITypeRAG), Status: string(StatusDraft)},
			wantField: "name",
			wantErr:   true,
		},
		{
			name:      "empty name",
			request:   CreateRequest{Name: "   ", AIType: string(AITypeRAG), Status: string(StatusDraft)},
			wantField: "name",
			wantErr:   true,
		},
		{
			name:      "missing ai type",
			request:   CreateRequest{Name: "Claims triage", Status: string(StatusDraft)},
			wantField: "ai_type",
			wantErr:   true,
		},
		{
			name:      "invalid ai type",
			request:   CreateRequest{Name: "Claims triage", AIType: "workflow", Status: string(StatusDraft)},
			wantField: "ai_type",
			wantErr:   true,
		},
		{
			name:      "missing status",
			request:   CreateRequest{Name: "Claims triage", AIType: string(AITypeRAG)},
			wantField: "status",
			wantErr:   true,
		},
		{
			name:      "invalid status",
			request:   CreateRequest{Name: "Claims triage", AIType: string(AITypeRAG), Status: "published"},
			wantField: "status",
			wantErr:   true,
		},
		{
			name:      "invalid environment",
			request:   CreateRequest{Name: "Claims triage", AIType: string(AITypeRAG), Status: string(StatusDraft), Environment: &invalidEnvironment},
			wantField: "environment",
			wantErr:   true,
		},
		{
			name:      "invalid criticality",
			request:   CreateRequest{Name: "Claims triage", AIType: string(AITypeRAG), Status: string(StatusDraft), Criticality: &invalidCriticality},
			wantField: "criticality",
			wantErr:   true,
		},
		{
			name:      "invalid owner user id",
			request:   CreateRequest{Name: "Claims triage", AIType: string(AITypeRAG), Status: string(StatusDraft), OwnerUserID: &invalidOwnerUserID},
			wantField: "owner_user_id",
			wantErr:   true,
		},
		{
			name: "happy path",
			request: CreateRequest{
				Name:        "Claims triage",
				AIType:      string(AITypeRAG),
				Status:      string(StatusDraft),
				Environment: &validEnvironment,
				Criticality: &validCriticality,
				OwnerUserID: &validOwnerUserID,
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
	emptyName := "   "
	invalidAIType := "workflow"
	validAIType := string(AITypeComputerVision)
	invalidStatus := "published"
	validStatus := string(StatusApproved)
	invalidEnvironment := "pilot"
	validEnvironment := string(EnvironmentProduction)
	invalidCriticality := "urgent"
	validCriticality := string(CriticalityCritical)
	invalidOwnerUserID := "not-a-uuid"
	validOwnerUserID := "f4fd2641-f97a-4cf1-9c96-04f87cb9f5a2"

	tests := []struct {
		name      string
		request   UpdateRequest
		wantField string
		wantErr   bool
	}{
		{name: "empty name", request: UpdateRequest{Name: &emptyName}, wantField: "name", wantErr: true},
		{name: "invalid ai type", request: UpdateRequest{AIType: &invalidAIType}, wantField: "ai_type", wantErr: true},
		{name: "invalid status", request: UpdateRequest{Status: &invalidStatus}, wantField: "status", wantErr: true},
		{name: "invalid environment", request: UpdateRequest{Environment: &invalidEnvironment}, wantField: "environment", wantErr: true},
		{name: "invalid criticality", request: UpdateRequest{Criticality: &invalidCriticality}, wantField: "criticality", wantErr: true},
		{name: "invalid owner user id", request: UpdateRequest{OwnerUserID: &invalidOwnerUserID}, wantField: "owner_user_id", wantErr: true},
		{name: "happy path empty", request: UpdateRequest{}},
		{
			name: "happy path populated",
			request: UpdateRequest{
				AIType:      &validAIType,
				Status:      &validStatus,
				Environment: &validEnvironment,
				Criticality: &validCriticality,
				OwnerUserID: &validOwnerUserID,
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

func TestToResponse(t *testing.T) {
	if got := ToResponse(nil); got != (Response{}) {
		t.Fatalf("ToResponse(nil) = %#v, want empty Response", got)
	}

	id := uuid.MustParse("4b9e9b36-9227-47f2-82af-eb4dcb0a958d")
	orgID := uuid.MustParse("7f00de3d-610b-4815-8078-0a246fca97e5")
	ownerID := uuid.MustParse("f4fd2641-f97a-4cf1-9c96-04f87cb9f5a2")
	description := "Assists analysts with claims triage"
	department := "Operations"
	modelName := "gpt-4.1"
	provider := "OpenAI"
	purpose := "Triage incoming claims"
	inputData := "Claim notes"
	outputData := "Suggested category"
	affectedUsers := "Claims analysts"
	environment := EnvironmentProduction
	criticality := CriticalityHigh
	createdAt := time.Date(2026, 5, 15, 13, 30, 0, 0, time.UTC)
	updatedAt := time.Date(2026, 5, 15, 14, 30, 0, 0, time.UTC)

	got := ToResponse(&AIProject{
		ID:             id,
		OrganizationID: orgID,
		Name:           "Claims triage",
		Description:    &description,
		OwnerUserID:    &ownerID,
		Department:     &department,
		AIType:         AITypeRAG,
		ModelName:      &modelName,
		Provider:       &provider,
		Purpose:        &purpose,
		InputData:      &inputData,
		OutputData:     &outputData,
		AffectedUsers:  &affectedUsers,
		Environment:    &environment,
		Status:         StatusApproved,
		Criticality:    &criticality,
		CreatedAt:      createdAt,
		UpdatedAt:      updatedAt,
	})

	if got.ID != id || got.OrganizationID != orgID || got.Name != "Claims triage" {
		t.Fatalf("ToResponse() identifiers/name mismatch: %#v", got)
	}
	if got.AIType != string(AITypeRAG) || got.Status != string(StatusApproved) {
		t.Fatalf("ToResponse() enum strings mismatch: %#v", got)
	}
	if got.Environment == nil || *got.Environment != string(EnvironmentProduction) {
		t.Fatalf("ToResponse() environment = %#v, want %q", got.Environment, EnvironmentProduction)
	}
	if got.Criticality == nil || *got.Criticality != string(CriticalityHigh) {
		t.Fatalf("ToResponse() criticality = %#v, want %q", got.Criticality, CriticalityHigh)
	}
	if got.CreatedAt != "2026-05-15T13:30:00Z" || got.UpdatedAt != "2026-05-15T14:30:00Z" {
		t.Fatalf("ToResponse() timestamps mismatch: %#v", got)
	}
}
