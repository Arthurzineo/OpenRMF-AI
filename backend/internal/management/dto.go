package management

import (
	"time"

	"github.com/google/uuid"
)

const (
	timestampLayout = time.RFC3339
	dateLayout      = "2006-01-02"
)

type CreateRequest struct {
	RiskID            *uuid.UUID `json:"risk_id"`
	ProfileItemID     *uuid.UUID `json:"profile_item_id"`
	Title             string     `json:"title"`
	Description       *string    `json:"description"`
	TreatmentDecision *string    `json:"treatment_decision"`
	OwnerUserID       *uuid.UUID `json:"owner_user_id"`
	DueDate           *string    `json:"due_date"`
	Priority          *string    `json:"priority"`
	Status            *string    `json:"status"`
	ExpectedEvidence  *string    `json:"expected_evidence"`
	ResidualRiskNotes *string    `json:"residual_risk_notes"`
}

type UpdateRequest struct {
	RiskID            *uuid.UUID `json:"risk_id"`
	ProfileItemID     *uuid.UUID `json:"profile_item_id"`
	Title             *string    `json:"title"`
	Description       *string    `json:"description"`
	TreatmentDecision *string    `json:"treatment_decision"`
	OwnerUserID       *uuid.UUID `json:"owner_user_id"`
	DueDate           *string    `json:"due_date"`
	Priority          *string    `json:"priority"`
	Status            *string    `json:"status"`
	ExpectedEvidence  *string    `json:"expected_evidence"`
	ResidualRiskNotes *string    `json:"residual_risk_notes"`
}

type Response struct {
	ID                uuid.UUID  `json:"id"`
	OrganizationID    uuid.UUID  `json:"organization_id"`
	RiskID            *uuid.UUID `json:"risk_id"`
	ProfileItemID     *uuid.UUID `json:"profile_item_id"`
	Title             string     `json:"title"`
	Description       *string    `json:"description"`
	TreatmentDecision *string    `json:"treatment_decision"`
	OwnerUserID       *uuid.UUID `json:"owner_user_id"`
	DueDate           *string    `json:"due_date"`
	Priority          *string    `json:"priority"`
	Status            string     `json:"status"`
	ExpectedEvidence  *string    `json:"expected_evidence"`
	ResidualRiskNotes *string    `json:"residual_risk_notes"`
	CreatedAt         string     `json:"created_at"`
	UpdatedAt         string     `json:"updated_at"`
}

type KanbanItem struct {
	ID            uuid.UUID  `json:"id"`
	Title         string     `json:"title"`
	OwnerUserID   *uuid.UUID `json:"owner_user_id"`
	Priority      *string    `json:"priority"`
	DueDate       *string    `json:"due_date"`
	RiskID        *uuid.UUID `json:"risk_id"`
	ProfileItemID *uuid.UUID `json:"profile_item_id"`
}

type KanbanBoard struct {
	New             []KanbanItem `json:"new"`
	UnderReview     []KanbanItem `json:"under_review"`
	PlanDefined     []KanbanItem `json:"plan_defined"`
	InMitigation    []KanbanItem `json:"in_mitigation"`
	WaitingEvidence []KanbanItem `json:"waiting_evidence"`
	Accepted        []KanbanItem `json:"accepted"`
	Mitigated       []KanbanItem `json:"mitigated"`
	Monitoring      []KanbanItem `json:"monitoring"`
	Closed          []KanbanItem `json:"closed"`
}

func ToResponse(action *ManagementAction) Response {
	if action == nil {
		return Response{}
	}

	return Response{
		ID:                action.ID,
		OrganizationID:    action.OrganizationID,
		RiskID:            action.RiskID,
		ProfileItemID:     action.ProfileItemID,
		Title:             action.Title,
		Description:       action.Description,
		TreatmentDecision: treatmentDecisionString(action.TreatmentDecision),
		OwnerUserID:       action.OwnerUserID,
		DueDate:           dateString(action.DueDate),
		Priority:          priorityString(action.Priority),
		Status:            string(action.Status),
		ExpectedEvidence:  action.ExpectedEvidence,
		ResidualRiskNotes: action.ResidualRiskNotes,
		CreatedAt:         action.CreatedAt.Format(timestampLayout),
		UpdatedAt:         action.UpdatedAt.Format(timestampLayout),
	}
}

func NewKanbanBoard() KanbanBoard {
	return KanbanBoard{
		New:             []KanbanItem{},
		UnderReview:     []KanbanItem{},
		PlanDefined:     []KanbanItem{},
		InMitigation:    []KanbanItem{},
		WaitingEvidence: []KanbanItem{},
		Accepted:        []KanbanItem{},
		Mitigated:       []KanbanItem{},
		Monitoring:      []KanbanItem{},
		Closed:          []KanbanItem{},
	}
}

func ToKanbanItem(action *ManagementAction) KanbanItem {
	if action == nil {
		return KanbanItem{}
	}

	return KanbanItem{
		ID:            action.ID,
		Title:         action.Title,
		OwnerUserID:   action.OwnerUserID,
		Priority:      priorityString(action.Priority),
		DueDate:       dateString(action.DueDate),
		RiskID:        action.RiskID,
		ProfileItemID: action.ProfileItemID,
	}
}

func treatmentDecisionString(value *TreatmentDecision) *string {
	if value == nil {
		return nil
	}
	result := string(*value)
	return &result
}

func priorityString(value *Priority) *string {
	if value == nil {
		return nil
	}
	result := string(*value)
	return &result
}

func dateString(value *time.Time) *string {
	if value == nil {
		return nil
	}
	result := value.Format(dateLayout)
	return &result
}
