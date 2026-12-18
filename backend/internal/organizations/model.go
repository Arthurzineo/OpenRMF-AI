package organizations

import (
	"time"

	"github.com/google/uuid"
)

type Organization struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Slug        *string   `json:"slug"`
	Description *string   `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type OrgWithRole struct {
	Organization
	Role string `json:"role"`
}

const (
	roleAdmin               = "admin"
	roleAIGovernanceManager = "ai_governance_manager"
	roleRiskAnalyst         = "risk_analyst"
	roleProjectOwner        = "project_owner"
	roleAuditor             = "auditor"
)
