package audit

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type Response struct {
	ID             uuid.UUID       `json:"id"`
	OrganizationID uuid.UUID       `json:"organizationId"`
	UserID         *uuid.UUID      `json:"userId,omitempty"`
	Action         string          `json:"action"`
	EntityType     string          `json:"entityType"`
	EntityID       *uuid.UUID      `json:"entityId,omitempty"`
	OldValue       json.RawMessage `json:"oldValue,omitempty"`
	NewValue       json.RawMessage `json:"newValue,omitempty"`
	Metadata       json.RawMessage `json:"metadata,omitempty"`
	CreatedAt      time.Time       `json:"createdAt"`
}

func ToResponse(item *AuditLog) Response {
	if item == nil {
		return Response{}
	}
	return Response{
		ID:             item.ID,
		OrganizationID: item.OrganizationID,
		UserID:         item.UserID,
		Action:         item.Action,
		EntityType:     item.EntityType,
		EntityID:       item.EntityID,
		OldValue:       item.OldValue,
		NewValue:       item.NewValue,
		Metadata:       item.Metadata,
		CreatedAt:      item.CreatedAt,
	}
}
