package map_assessments

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestStatusValidation(t *testing.T) {
	validStatuses := []Status{
		StatusDraft,
		StatusInProgress,
		StatusCompleted,
		StatusUnderReview,
		StatusApproved,
	}
	for _, status := range validStatuses {
		if !status.Valid() {
			t.Fatalf("Status(%q).Valid() = false, want true", status)
		}
	}
	if Status("published").Valid() {
		t.Fatal(`Status("published").Valid() = true, want false`)
	}
}

func TestCreateRequestValidate(t *testing.T) {
	t.Run("invalid status", func(t *testing.T) {
		request := CreateRequest{Status: "published"}

		errs, err := request.Validate()
		if !errors.Is(err, ErrInvalid) {
			t.Fatalf("Validate() error = %v, want %v", err, ErrInvalid)
		}
		if len(errs["status"]) == 0 {
			t.Fatalf("Validate() errors[status] is empty; got %#v", errs)
		}
	})

	t.Run("defaults status", func(t *testing.T) {
		request := CreateRequest{}

		errs, err := request.Validate()
		if err != nil {
			t.Fatalf("Validate() error = %v", err)
		}
		if errs != nil {
			t.Fatalf("Validate() errors = %#v, want nil", errs)
		}
		if request.Status != string(StatusDraft) {
			t.Fatalf("Validate() status = %q, want %q", request.Status, StatusDraft)
		}
	})

	t.Run("happy path with all fields", func(t *testing.T) {
		value := "documented"
		personalData := true
		sensitiveData := true
		request := CreateRequest{
			Purpose:                 &value,
			ContextOfUse:            &value,
			DirectUsers:             &value,
			IndirectlyAffectedUsers: &value,
			InternalStakeholders:    &value,
			ExternalStakeholders:    &value,
			InputDataDescription:    &value,
			OutputDataDescription:   &value,
			PersonalData:            &personalData,
			SensitiveData:           &sensitiveData,
			ExternalDependencies:    &value,
			Vendors:                 &value,
			Integrations:            &value,
			KnownLimitations:        &value,
			MisuseScenarios:         &value,
			PotentialImpacts:        &value,
			HumanOversight:          &value,
			DocumentationStatus:     &value,
			Status:                  string(StatusInProgress),
		}

		errs, err := request.Validate()
		if err != nil {
			t.Fatalf("Validate() error = %v", err)
		}
		if errs != nil {
			t.Fatalf("Validate() errors = %#v, want nil", errs)
		}
	})
}

func TestUpdateRequestValidate(t *testing.T) {
	t.Run("single field", func(t *testing.T) {
		status := string(StatusUnderReview)
		request := UpdateRequest{Status: &status}

		errs, err := request.Validate()
		if err != nil {
			t.Fatalf("Validate() error = %v", err)
		}
		if errs != nil {
			t.Fatalf("Validate() errors = %#v, want nil", errs)
		}
	})

	t.Run("invalid status", func(t *testing.T) {
		status := "published"
		request := UpdateRequest{Status: &status}

		errs, err := request.Validate()
		if !errors.Is(err, ErrInvalid) {
			t.Fatalf("Validate() error = %v, want %v", err, ErrInvalid)
		}
		if len(errs["status"]) == 0 {
			t.Fatalf("Validate() errors[status] is empty; got %#v", errs)
		}
	})
}

func TestToResponse(t *testing.T) {
	if got := ToResponse(nil); got != (Response{}) {
		t.Fatalf("ToResponse(nil) = %#v, want empty Response", got)
	}

	id := uuid.MustParse("4b9e9b36-9227-47f2-82af-eb4dcb0a958d")
	orgID := uuid.MustParse("7f00de3d-610b-4815-8078-0a246fca97e5")
	projectID := uuid.MustParse("f4fd2641-f97a-4cf1-9c96-04f87cb9f5a2")
	value := "documented"
	createdAt := time.Date(2026, 5, 15, 13, 30, 0, 0, time.UTC)
	updatedAt := time.Date(2026, 5, 15, 14, 30, 0, 0, time.UTC)

	got := ToResponse(&MapAssessment{
		ID:                  id,
		OrganizationID:      orgID,
		ProjectID:           projectID,
		Purpose:             &value,
		PersonalData:        true,
		SensitiveData:       true,
		DocumentationStatus: &value,
		Status:              StatusApproved,
		CreatedAt:           createdAt,
		UpdatedAt:           updatedAt,
	})

	if got.ID != id || got.OrganizationID != orgID || got.ProjectID != projectID {
		t.Fatalf("ToResponse() identifiers mismatch: %#v", got)
	}
	if got.Purpose == nil || *got.Purpose != value || got.DocumentationStatus == nil || *got.DocumentationStatus != value {
		t.Fatalf("ToResponse() text fields mismatch: %#v", got)
	}
	if !got.PersonalData || !got.SensitiveData || got.Status != string(StatusApproved) {
		t.Fatalf("ToResponse() values mismatch: %#v", got)
	}
	if got.CreatedAt != "2026-05-15T13:30:00Z" || got.UpdatedAt != "2026-05-15T14:30:00Z" {
		t.Fatalf("ToResponse() timestamps mismatch: %#v", got)
	}
}
