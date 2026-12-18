package dashboard

import (
	"time"

	"github.com/google/uuid"
)

type SummaryResponse struct {
	Alerts         Alerts           `json:"alerts"`
	Projects       ProjectsStats    `json:"projects"`
	Risks          RisksStats       `json:"risks"`
	Profile        ProfileSummary   `json:"profile"`
	Evidences      EvidencesStats   `json:"evidences"`
	RecentActivity []RecentActivity `json:"recent_activity"`
}

type ProjectsStats struct {
	Total           int `json:"total"`
	InProduction    int `json:"in_production"`
	UnderAssessment int `json:"under_assessment"`
	HighCriticality int `json:"high_criticality"`
}

type RisksStats struct {
	Total          int `json:"total"`
	Critical       int `json:"critical"`
	High           int `json:"high"`
	Medium         int `json:"medium"`
	Low            int `json:"low"`
	WithoutOwner   int `json:"without_owner"`
	OverdueActions int `json:"overdue_actions"`
}

type ProfileSummary struct {
	CurrentScore       float64            `json:"current_score"`
	TargetScore        float64            `json:"target_score"`
	ProgressPercentage float64            `json:"progress_percentage"`
	ScoresByFunction   map[string]float64 `json:"scores_by_function"`
}

type EvidencesStats struct {
	Total   int `json:"total"`
	Pending int `json:"pending"`
	Expired int `json:"expired"`
}

type RecentActivity struct {
	Action     string     `json:"action"`
	EntityType string     `json:"entity_type"`
	EntityID   *uuid.UUID `json:"entity_id"`
	UserName   *string    `json:"user_name"`
	At         time.Time  `json:"at"`
}
