package risks

import (
	"time"

	"github.com/google/uuid"
)

const timestampLayout = time.RFC3339

type CreateRequest struct {
	ProjectID         *uuid.UUID `json:"project_id"`
	MapAssessmentID   *uuid.UUID `json:"map_assessment_id"`
	Title             string     `json:"title"`
	Description       *string    `json:"description"`
	Source            string     `json:"source"`
	Category          string     `json:"category"`
	Cause             *string    `json:"cause"`
	Consequence       *string    `json:"consequence"`
	Impact            *int       `json:"impact"`
	Probability       *int       `json:"probability"`
	OwnerUserID       *uuid.UUID `json:"owner_user_id"`
	Status            *string    `json:"status"`
	TreatmentDecision *string    `json:"treatment_decision"`
}

type CreateFromMapInput struct {
	ProjectID       uuid.UUID
	MapAssessmentID uuid.UUID
	Title           string
	Description     string
	Category        string
	Cause           string
	Consequence     string
}

type UpdateRequest struct {
	ProjectID         *uuid.UUID `json:"project_id"`
	MapAssessmentID   *uuid.UUID `json:"map_assessment_id"`
	Title             *string    `json:"title"`
	Description       *string    `json:"description"`
	Source            *string    `json:"source"`
	Category          *string    `json:"category"`
	Cause             *string    `json:"cause"`
	Consequence       *string    `json:"consequence"`
	Impact            *int       `json:"impact"`
	Probability       *int       `json:"probability"`
	OwnerUserID       *uuid.UUID `json:"owner_user_id"`
	Status            *string    `json:"status"`
	TreatmentDecision *string    `json:"treatment_decision"`
}

type Response struct {
	ID                uuid.UUID  `json:"id"`
	OrganizationID    uuid.UUID  `json:"organization_id"`
	ProjectID         *uuid.UUID `json:"project_id"`
	MapAssessmentID   *uuid.UUID `json:"map_assessment_id"`
	Title             string     `json:"title"`
	Description       *string    `json:"description"`
	Source            string     `json:"source"`
	Category          string     `json:"category"`
	Cause             *string    `json:"cause"`
	Consequence       *string    `json:"consequence"`
	Impact            *int       `json:"impact"`
	Probability       *int       `json:"probability"`
	Severity          *int       `json:"severity,omitempty"`
	SeverityLabel     string     `json:"severity_label,omitempty"`
	OwnerUserID       *uuid.UUID `json:"owner_user_id"`
	Status            string     `json:"status"`
	TreatmentDecision *string    `json:"treatment_decision"`
	CreatedAt         string     `json:"created_at"`
	UpdatedAt         string     `json:"updated_at"`
}

func ToResponse(r *Risk) Response {
	if r == nil {
		return Response{}
	}

	return Response{
		ID:                r.ID,
		OrganizationID:    r.OrganizationID,
		ProjectID:         r.ProjectID,
		MapAssessmentID:   r.MapAssessmentID,
		Title:             r.Title,
		Description:       r.Description,
		Source:            string(r.Source),
		Category:          string(r.Category),
		Cause:             r.Cause,
		Consequence:       r.Consequence,
		Impact:            r.Impact,
		Probability:       r.Probability,
		Severity:          severityInt(r.Severity),
		SeverityLabel:     severityLabel(r.Severity),
		OwnerUserID:       r.OwnerUserID,
		Status:            string(r.Status),
		TreatmentDecision: treatmentDecisionString(r.TreatmentDecision),
		CreatedAt:         r.CreatedAt.Format(timestampLayout),
		UpdatedAt:         r.UpdatedAt.Format(timestampLayout),
	}
}

func severityInt(value *Severity) *int {
	if value == nil {
		return nil
	}
	result := int(*value)
	return &result
}

func severityLabel(value *Severity) string {
	if value == nil {
		return ""
	}
	return value.Label()
}

func treatmentDecisionString(value *TreatmentDecision) *string {
	if value == nil {
		return nil
	}
	result := string(*value)
	return &result
}
