package measurements

import (
	"time"

	"github.com/google/uuid"
)

const timestampLayout = time.RFC3339

type CreateRequest struct {
	InherentImpact      *int    `json:"inherent_impact"`
	InherentProbability *int    `json:"inherent_probability"`
	ResidualImpact      *int    `json:"residual_impact"`
	ResidualProbability *int    `json:"residual_probability"`
	ConfidenceLevel     *string `json:"confidence_level"`
	Detectability       *string `json:"detectability"`
	ExistingControls    *string `json:"existing_controls"`
	Notes               *string `json:"notes"`
}

type UpdateRequest struct {
	InherentImpact      *int    `json:"inherent_impact"`
	InherentProbability *int    `json:"inherent_probability"`
	ResidualImpact      *int    `json:"residual_impact"`
	ResidualProbability *int    `json:"residual_probability"`
	ConfidenceLevel     *string `json:"confidence_level"`
	Detectability       *string `json:"detectability"`
	ExistingControls    *string `json:"existing_controls"`
	Notes               *string `json:"notes"`
}

type Response struct {
	ID                  uuid.UUID  `json:"id"`
	OrganizationID      uuid.UUID  `json:"organization_id"`
	RiskID              uuid.UUID  `json:"risk_id"`
	InherentImpact      *int       `json:"inherent_impact"`
	InherentProbability *int       `json:"inherent_probability"`
	InherentScore       *int       `json:"inherent_score,omitempty"`
	ResidualImpact      *int       `json:"residual_impact"`
	ResidualProbability *int       `json:"residual_probability"`
	ResidualScore       *int       `json:"residual_score,omitempty"`
	ConfidenceLevel     *string    `json:"confidence_level"`
	Detectability       *string    `json:"detectability"`
	ExistingControls    *string    `json:"existing_controls"`
	Notes               *string    `json:"notes"`
	MeasuredBy          *uuid.UUID `json:"measured_by"`
	CreatedAt           string     `json:"created_at"`
	UpdatedAt           string     `json:"updated_at"`
}

func ToResponse(m *Measurement) Response {
	if m == nil {
		return Response{}
	}

	return Response{
		ID:                  m.ID,
		OrganizationID:      m.OrganizationID,
		RiskID:              m.RiskID,
		InherentImpact:      m.InherentImpact,
		InherentProbability: m.InherentProbability,
		InherentScore:       m.InherentScore,
		ResidualImpact:      m.ResidualImpact,
		ResidualProbability: m.ResidualProbability,
		ResidualScore:       m.ResidualScore,
		ConfidenceLevel:     confidenceLevelString(m.ConfidenceLevel),
		Detectability:       detectabilityString(m.Detectability),
		ExistingControls:    m.ExistingControls,
		Notes:               m.Notes,
		MeasuredBy:          m.MeasuredBy,
		CreatedAt:           m.CreatedAt.Format(timestampLayout),
		UpdatedAt:           m.UpdatedAt.Format(timestampLayout),
	}
}

func confidenceLevelString(value *ConfidenceLevel) *string {
	if value == nil {
		return nil
	}
	result := string(*value)
	return &result
}

func detectabilityString(value *Detectability) *string {
	if value == nil {
		return nil
	}
	result := string(*value)
	return &result
}
