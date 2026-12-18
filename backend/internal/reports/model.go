package reports

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type ReportType string

const (
	ReportTypeOrganizationalMaturity ReportType = "organizational_maturity"
	ReportTypeCurrentVsTarget        ReportType = "current_vs_target"
	ReportTypeGapAnalysis            ReportType = "gap_analysis"
	ReportTypeAIProject              ReportType = "ai_project"
	ReportTypeRiskRegister           ReportType = "risk_register"
	ReportTypeRiskTreatmentPlan      ReportType = "risk_treatment_plan"
	ReportTypePendingEvidence        ReportType = "pending_evidence"
)

func (t ReportType) Valid() bool {
	switch t {
	case ReportTypeOrganizationalMaturity,
		ReportTypeCurrentVsTarget,
		ReportTypeGapAnalysis,
		ReportTypeAIProject,
		ReportTypeRiskRegister,
		ReportTypeRiskTreatmentPlan,
		ReportTypePendingEvidence:
		return true
	default:
		return false
	}
}

type Report struct {
	ID             uuid.UUID       `json:"id" db:"id"`
	OrganizationID uuid.UUID       `json:"organization_id" db:"organization_id"`
	Type           ReportType      `json:"type" db:"type"`
	Name           string          `json:"name" db:"name"`
	Description    *string         `json:"description,omitempty" db:"description"`
	Parameters     json.RawMessage `json:"parameters,omitempty" db:"parameters"`
	Content        json.RawMessage `json:"content" db:"content"`
	GeneratedBy    *uuid.UUID      `json:"generated_by,omitempty" db:"generated_by"`
	GeneratedAt    time.Time       `json:"generated_at" db:"generated_at"`
	CreatedAt      time.Time       `json:"created_at" db:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at" db:"updated_at"`
}
