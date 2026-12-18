package map_assessments

import (
	"time"

	"github.com/google/uuid"
)

type Status string

const (
	StatusDraft       Status = "draft"
	StatusInProgress  Status = "in_progress"
	StatusCompleted   Status = "completed"
	StatusUnderReview Status = "under_review"
	StatusApproved    Status = "approved"
	StatusReplaced    Status = "replaced"
)

func (s Status) Valid() bool {
	switch s {
	case StatusDraft,
		StatusInProgress,
		StatusCompleted,
		StatusUnderReview,
		StatusApproved,
		StatusReplaced:
		return true
	default:
		return false
	}
}

type MapAssessment struct {
	ID                      uuid.UUID
	OrganizationID          uuid.UUID
	ProjectID               uuid.UUID
	Purpose                 *string
	ContextOfUse            *string
	ExpectedBenefits        *string
	NonAIAlternatives       *string
	DirectUsers             *string
	IndirectlyAffectedUsers *string
	InternalStakeholders    *string
	ExternalStakeholders    *string
	InputDataDescription    *string
	OutputDataDescription   *string
	ExternalDependencies    *string
	Vendors                 *string
	Integrations            *string
	KnownLimitations        *string
	MisuseScenarios         *string
	PotentialImpacts        *string
	HumanOversight          *string
	DocumentationStatus     *string
	PersonalData            bool
	SensitiveData           bool
	Status                  Status
	CreatedAt               time.Time
	UpdatedAt               time.Time
}
