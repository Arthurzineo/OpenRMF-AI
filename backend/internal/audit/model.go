package audit

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

const (
	ActionCreated                     = "created"
	ActionUpdated                     = "updated"
	ActionDeleted                     = "deleted"
	ActionStatusChanged               = "status_changed"
	ActionImpactProbabilityChanged    = "impact_probability_changed"
	ActionClosed                      = "closed"
	ActionEvidenceUploaded            = "uploaded"
	ActionEvidenceDeleted             = "deleted"
	ActionEvidenceReviewStatusChanged = "review_status_changed"
	ActionCurrentLevelChanged         = "current_level_changed"
	ActionTargetLevelChanged          = "target_level_changed"
)

const (
	EntityProject          = "project"
	EntityRisk             = "risk"
	EntityMeasurement      = "measurement"
	EntityManagementAction = "management_action"
	EntityEvidence         = "evidence"
	EntityProfileItem      = "profile_item"
	EntityGovernanceItem   = "governance_item"
	EntityReport           = "report"
)

type AuditLog struct {
	ID             uuid.UUID       `json:"id"`
	OrganizationID uuid.UUID       `json:"organization_id"`
	UserID         *uuid.UUID      `json:"user_id,omitempty"`
	Action         string          `json:"action"`
	EntityType     string          `json:"entity_type"`
	EntityID       *uuid.UUID      `json:"entity_id,omitempty"`
	OldValue       json.RawMessage `json:"old_value,omitempty"`
	NewValue       json.RawMessage `json:"new_value,omitempty"`
	Metadata       json.RawMessage `json:"metadata,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
}

type RecentActivityItem struct {
	Action     string     `json:"action"`
	EntityType string     `json:"entity_type"`
	EntityID   *uuid.UUID `json:"entity_id"`
	UserName   *string    `json:"user_name"`
	At         time.Time  `json:"at"`
}
