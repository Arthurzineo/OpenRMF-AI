package management

import (
	"time"

	"github.com/google/uuid"
)

type TreatmentDecision string

const (
	TreatmentDecisionMitigate TreatmentDecision = "mitigate"
	TreatmentDecisionAccept   TreatmentDecision = "accept"
	TreatmentDecisionTransfer TreatmentDecision = "transfer"
	TreatmentDecisionAvoid    TreatmentDecision = "avoid"
	TreatmentDecisionMonitor  TreatmentDecision = "monitor"
)

func (t TreatmentDecision) Valid() bool {
	switch t {
	case TreatmentDecisionMitigate,
		TreatmentDecisionAccept,
		TreatmentDecisionTransfer,
		TreatmentDecisionAvoid,
		TreatmentDecisionMonitor:
		return true
	default:
		return false
	}
}

type Priority string

const (
	PriorityLow      Priority = "low"
	PriorityMedium   Priority = "medium"
	PriorityHigh     Priority = "high"
	PriorityCritical Priority = "critical"
)

func (p Priority) Valid() bool {
	switch p {
	case PriorityLow,
		PriorityMedium,
		PriorityHigh,
		PriorityCritical:
		return true
	default:
		return false
	}
}

type Status string

const (
	StatusNew             Status = "new"
	StatusUnderReview     Status = "under_review"
	StatusPlanDefined     Status = "plan_defined"
	StatusInMitigation    Status = "in_mitigation"
	StatusWaitingEvidence Status = "waiting_evidence"
	StatusAccepted        Status = "accepted"
	StatusMitigated       Status = "mitigated"
	StatusMonitoring      Status = "monitoring"
	StatusClosed          Status = "closed"
)

func (s Status) Valid() bool {
	switch s {
	case StatusNew,
		StatusUnderReview,
		StatusPlanDefined,
		StatusInMitigation,
		StatusWaitingEvidence,
		StatusAccepted,
		StatusMitigated,
		StatusMonitoring,
		StatusClosed:
		return true
	default:
		return false
	}
}

var allowedTransitions = map[Status][]Status{
	StatusNew:             {StatusUnderReview},
	StatusUnderReview:     {StatusNew, StatusPlanDefined, StatusAccepted, StatusClosed},
	StatusPlanDefined:     {StatusUnderReview, StatusInMitigation, StatusAccepted},
	StatusInMitigation:    {StatusPlanDefined, StatusWaitingEvidence, StatusMitigated},
	StatusWaitingEvidence: {StatusMitigated, StatusInMitigation},
	StatusMitigated:       {StatusInMitigation, StatusWaitingEvidence, StatusMonitoring, StatusClosed},
	StatusAccepted:        {StatusUnderReview, StatusPlanDefined, StatusMonitoring, StatusClosed},
	StatusMonitoring:      {StatusMitigated, StatusAccepted, StatusClosed},
	StatusClosed:          {StatusUnderReview, StatusMitigated, StatusAccepted, StatusMonitoring},
}

func isAllowedStatusTransition(from, to Status) bool {
	if from == to {
		return true
	}
	for _, allowed := range allowedTransitions[from] {
		if allowed == to {
			return true
		}
	}
	return false
}

type ManagementAction struct {
	ID                uuid.UUID          `json:"id" db:"id"`
	OrganizationID    uuid.UUID          `json:"organization_id" db:"organization_id"`
	RiskID            *uuid.UUID         `json:"risk_id" db:"risk_id"`
	ProfileItemID     *uuid.UUID         `json:"profile_item_id" db:"profile_item_id"`
	Title             string             `json:"title" db:"title"`
	Description       *string            `json:"description" db:"description"`
	TreatmentDecision *TreatmentDecision `json:"treatment_decision" db:"treatment_decision"`
	OwnerUserID       *uuid.UUID         `json:"owner_user_id" db:"owner_user_id"`
	DueDate           *time.Time         `json:"due_date" db:"due_date"`
	Priority          *Priority          `json:"priority" db:"priority"`
	Status            Status             `json:"status" db:"status"`
	ExpectedEvidence  *string            `json:"expected_evidence" db:"expected_evidence"`
	ResidualRiskNotes *string            `json:"residual_risk_notes" db:"residual_risk_notes"`
	CreatedAt         time.Time          `json:"created_at" db:"created_at"`
	UpdatedAt         time.Time          `json:"updated_at" db:"updated_at"`
}
