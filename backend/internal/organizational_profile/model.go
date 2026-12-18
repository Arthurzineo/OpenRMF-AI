package organizational_profile

import (
	"time"

	"github.com/google/uuid"
)

type Function string

const (
	FunctionGovern  Function = "govern"
	FunctionMap     Function = "map"
	FunctionMeasure Function = "measure"
	FunctionManage  Function = "manage"
)

func (f Function) Valid() bool {
	switch f {
	case FunctionGovern, FunctionMap, FunctionMeasure, FunctionManage:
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
	case PriorityLow, PriorityMedium, PriorityHigh, PriorityCritical:
		return true
	default:
		return false
	}
}

type Status string

const (
	StatusNotStarted    Status = "not_started"
	StatusInProgress    Status = "in_progress"
	StatusImplemented   Status = "implemented"
	StatusMonitoring    Status = "monitoring"
	StatusClosed        Status = "closed"
	StatusNotApplicable Status = "not_applicable"
)

func (s Status) Valid() bool {
	switch s {
	case StatusNotStarted, StatusInProgress, StatusImplemented, StatusMonitoring, StatusClosed, StatusNotApplicable:
		return true
	default:
		return false
	}
}

type ProfileItem struct {
	ID               uuid.UUID
	OrganizationID   uuid.UUID
	Function         Function
	Category         *string
	Code             *string
	Title            string
	Description      *string
	CurrentLevel     *int
	TargetLevel      *int
	Priority         *Priority
	PlanNotes        *string `json:"plan_notes" db:"plan_notes"`
	OwnerUserID      *uuid.UUID
	DueDate          *time.Time
	Status           *Status
	EvidenceRequired bool
	CreatedAt        time.Time
	UpdatedAt        time.Time
}
