package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
)

type Recorder struct {
	repo Repository
}

var (
	defaultMu       sync.RWMutex
	defaultRecorder *Recorder
)

func NewRecorder(repo Repository) *Recorder {
	return &Recorder{repo: repo}
}

func Configure(repo Repository) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	defaultRecorder = NewRecorder(repo)
}

func Record(ctx context.Context, action string, entityType string, entityID *uuid.UUID, oldValue any, newValue any) error {
	defaultMu.RLock()
	recorder := defaultRecorder
	defaultMu.RUnlock()
	if recorder == nil {
		return ErrRecorderNotConfigured
	}
	return recorder.Record(ctx, action, entityType, entityID, oldValue, newValue)
}

func (r *Recorder) Record(ctx context.Context, action string, entityType string, entityID *uuid.UUID, oldValue any, newValue any) error {
	if r == nil || r.repo == nil {
		return ErrRecorderNotConfigured
	}

	orgID, ok := auth.OrgIDFrom(ctx)
	if !ok || orgID == uuid.Nil {
		return ErrMissingOrganizationID
	}

	var userID *uuid.UUID
	if value, ok := auth.UserIDFrom(ctx); ok && value != uuid.Nil {
		userID = &value
	}

	item := AuditLog{
		OrganizationID: orgID,
		UserID:         userID,
		Action:         action,
		EntityType:     entityType,
		EntityID:       entityID,
		OldValue:       marshalAuditJSONOrNull(oldValue),
		NewValue:       marshalAuditJSONOrNull(newValue),
		Metadata:       marshalAuditJSONOrNull(metadataFromContext(ctx)),
	}

	if err := r.repo.Create(ctx, item); err != nil {
		return fmt.Errorf("create audit log: %w", err)
	}
	return nil
}

func marshalAuditJSONOrNull(value any) json.RawMessage {
	data, err := json.Marshal(value)
	if err != nil {
		return json.RawMessage("null")
	}
	var decoded any
	if err := json.Unmarshal(data, &decoded); err != nil {
		return json.RawMessage(data)
	}
	scrubSensitiveAuditFields(decoded)
	data, err = json.Marshal(decoded)
	if err != nil {
		return json.RawMessage("null")
	}
	return json.RawMessage(data)
}

func scrubSensitiveAuditFields(value any) {
	switch typed := value.(type) {
	case map[string]any:
		for key, child := range typed {
			if isSensitiveAuditKey(key) {
				delete(typed, key)
				continue
			}
			scrubSensitiveAuditFields(child)
		}
	case []any:
		for _, child := range typed {
			scrubSensitiveAuditFields(child)
		}
	}
}

func isSensitiveAuditKey(key string) bool {
	normalized := strings.ToLower(strings.NewReplacer("_", "", "-", "").Replace(key))
	return strings.Contains(normalized, "password") ||
		strings.Contains(normalized, "token") ||
		strings.Contains(normalized, "jwt") ||
		strings.Contains(normalized, "authorization")
}

func metadataFromContext(ctx context.Context) map[string]string {
	metadata := map[string]string{}
	if requestID := chimiddleware.GetReqID(ctx); requestID != "" {
		metadata["request_id"] = requestID
	}
	return metadata
}
