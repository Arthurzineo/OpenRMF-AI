package governance

import (
	"time"

	"github.com/google/uuid"
)

type Type string

const (
	TypeAIPolicy                 Type = "ai_policy"
	TypeRolesResponsibilities    Type = "roles_responsibilities"
	TypeRiskAppetite             Type = "risk_appetite"
	TypeApprovalCriteria         Type = "approval_criteria"
	TypeReviewFrequency          Type = "review_frequency"
	TypeDocumentationRequirement Type = "documentation_requirement"
	TypeIncidentResponseCriteria Type = "incident_response_criteria"
	TypeOther                    Type = "other"
)

func (t Type) Valid() bool {
	switch t {
	case TypeAIPolicy,
		TypeRolesResponsibilities,
		TypeRiskAppetite,
		TypeApprovalCriteria,
		TypeReviewFrequency,
		TypeDocumentationRequirement,
		TypeIncidentResponseCriteria,
		TypeOther:
		return true
	default:
		return false
	}
}

type Status string

const (
	StatusDraft       Status = "draft"
	StatusActive      Status = "active"
	StatusUnderReview Status = "under_review"
	StatusDeprecated  Status = "deprecated"
)

func (s Status) Valid() bool {
	switch s {
	case StatusDraft, StatusActive, StatusUnderReview, StatusDeprecated:
		return true
	default:
		return false
	}
}

type GovernanceItem struct {
	ID               uuid.UUID
	OrganizationID   uuid.UUID
	Type             Type
	Title            string
	Description      *string
	Status           Status
	SeverityLimit    int
	MaturityLevel    *int
	OwnerUserID      *uuid.UUID
	LastReviewAt     *time.Time
	NextReviewAt     *time.Time
	EvidenceRequired bool
	CreatedAt        time.Time
	UpdatedAt        time.Time
}
