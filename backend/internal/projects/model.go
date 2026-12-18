package projects

import (
	"time"

	"github.com/google/uuid"
)

type AIType string

const (
	AITypeLLMChatbot           AIType = "llm_chatbot"
	AITypeRAG                  AIType = "rag"
	AITypeClassicalML          AIType = "classical_ml"
	AITypeComputerVision       AIType = "computer_vision"
	AITypeRecommendationSystem AIType = "recommendation_system"
	AITypeAutonomousAgent      AIType = "autonomous_agent"
	AITypeThirdPartyAI         AIType = "third_party_ai"
	AITypeSecurityAI           AIType = "security_ai"
	AITypeOther                AIType = "other"
)

func (t AIType) Valid() bool {
	switch t {
	case AITypeLLMChatbot,
		AITypeRAG,
		AITypeClassicalML,
		AITypeComputerVision,
		AITypeRecommendationSystem,
		AITypeAutonomousAgent,
		AITypeThirdPartyAI,
		AITypeSecurityAI,
		AITypeOther:
		return true
	default:
		return false
	}
}

type Environment string

const (
	EnvironmentIdeation     Environment = "ideation"
	EnvironmentDevelopment  Environment = "development"
	EnvironmentHomologation Environment = "homologation"
	EnvironmentProduction   Environment = "production"
	EnvironmentSuspended    Environment = "suspended"
	EnvironmentRetired      Environment = "retired"
)

func (e Environment) Valid() bool {
	switch e {
	case EnvironmentIdeation,
		EnvironmentDevelopment,
		EnvironmentHomologation,
		EnvironmentProduction,
		EnvironmentSuspended,
		EnvironmentRetired:
		return true
	default:
		return false
	}
}

type Status string

const (
	StatusDraft           Status = "draft"
	StatusUnderAssessment Status = "under_assessment"
	StatusApproved        Status = "approved"
	StatusInProduction    Status = "in_production"
	StatusSuspended       Status = "suspended"
	StatusRetired         Status = "retired"
)

func (s Status) Valid() bool {
	switch s {
	case StatusDraft,
		StatusUnderAssessment,
		StatusApproved,
		StatusInProduction,
		StatusSuspended,
		StatusRetired:
		return true
	default:
		return false
	}
}

type Criticality string

const (
	CriticalityLow      Criticality = "low"
	CriticalityMedium   Criticality = "medium"
	CriticalityHigh     Criticality = "high"
	CriticalityCritical Criticality = "critical"
)

func (c Criticality) Valid() bool {
	switch c {
	case CriticalityLow,
		CriticalityMedium,
		CriticalityHigh,
		CriticalityCritical:
		return true
	default:
		return false
	}
}

type AIProject struct {
	ID                          uuid.UUID
	OrganizationID              uuid.UUID
	Name                        string
	Description                 *string
	OwnerUserID                 *uuid.UUID
	Department                  *string
	AIType                      AIType
	ModelName                   *string
	Provider                    *string
	Purpose                     *string
	InputData                   *string
	OutputData                  *string
	AffectedUsers               *string
	Environment                 *Environment
	Status                      Status
	Criticality                 *Criticality
	RetirementCommunicationPlan *string
	RetirementRollbackPlan      *string
	RetirementRetentionPlan     *string
	RetirementApprovedBy        *uuid.UUID
	RetirementApprovedAt        *time.Time
	RetirementExecutedBy        *uuid.UUID
	RetirementExecutedAt        *time.Time
	CreatedAt                   time.Time
	UpdatedAt                   time.Time
}
