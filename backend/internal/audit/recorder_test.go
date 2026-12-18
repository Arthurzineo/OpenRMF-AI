package audit

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
)

type fakeRepository struct {
	item AuditLog
	err  error
}

func (f *fakeRepository) Create(_ context.Context, item AuditLog) error {
	f.item = item
	return f.err
}

func (f *fakeRepository) List(_ context.Context, _ uuid.UUID, _ ListFilters) ([]AuditLog, int, error) {
	return nil, 0, f.err
}

func (f *fakeRepository) RecentActivity(_ context.Context, _ uuid.UUID, _ int) ([]RecentActivityItem, error) {
	return nil, f.err
}

func TestRecorderRecordCreatesAuditLog(t *testing.T) {
	orgID := uuid.New()
	userID := uuid.New()
	entityID := uuid.New()
	repo := &fakeRepository{}
	recorder := NewRecorder(repo)
	ctx := auth.WithUserID(auth.WithOrganizationID(context.Background(), orgID), userID)
	ctx = WithIPAddress(ctx, "192.0.2.10")
	ctx = WithUserAgent(ctx, "Bearer should-not-be-audited")
	ctx = context.WithValue(ctx, chimiddleware.RequestIDKey, "request-"+strings.Repeat("x", 12))

	oldValue := map[string]string{"status": "new"}
	newValue := map[string]string{"status": "active"}
	if err := recorder.Record(ctx, ActionStatusChanged, EntityProject, &entityID, oldValue, newValue); err != nil {
		t.Fatalf("Record() error = %v, want nil", err)
	}

	if repo.item.OrganizationID != orgID {
		t.Fatalf("organization_id = %s, want %s", repo.item.OrganizationID, orgID)
	}
	if repo.item.UserID == nil || *repo.item.UserID != userID {
		t.Fatalf("user_id = %v, want %s", repo.item.UserID, userID)
	}
	if repo.item.Action != ActionStatusChanged || repo.item.EntityType != EntityProject {
		t.Fatalf("action/entity = %q/%q", repo.item.Action, repo.item.EntityType)
	}
	if repo.item.EntityID == nil || *repo.item.EntityID != entityID {
		t.Fatalf("entity_id = %v, want %s", repo.item.EntityID, entityID)
	}

	var oldPayload map[string]string
	if err := json.Unmarshal(repo.item.OldValue, &oldPayload); err != nil {
		t.Fatalf("old_value JSON error = %v", err)
	}
	if oldPayload["status"] != "new" {
		t.Fatalf("old_value = %#v", oldPayload)
	}
	var newPayload map[string]string
	if err := json.Unmarshal(repo.item.NewValue, &newPayload); err != nil {
		t.Fatalf("new_value JSON error = %v", err)
	}
	if newPayload["status"] != "active" {
		t.Fatalf("new_value = %#v", newPayload)
	}
	var metadata map[string]string
	if err := json.Unmarshal(repo.item.Metadata, &metadata); err != nil {
		t.Fatalf("metadata JSON error = %v", err)
	}
	if _, ok := metadata["ip_address"]; ok {
		t.Fatalf("audit metadata retained IP address: %#v", metadata)
	}
	if _, ok := metadata["user_agent"]; ok {
		t.Fatalf("audit metadata retained untrusted user agent: %#v", metadata)
	}
	if metadata["request_id"] != "request-"+strings.Repeat("x", 12) {
		t.Fatalf("audit metadata lost request_id: %#v", metadata)
	}
}

func TestRecorderRecordOmitsSensitiveFields(t *testing.T) {
	orgID := uuid.New()
	repo := &fakeRepository{}
	recorder := NewRecorder(repo)
	ctx := auth.WithOrganizationID(context.Background(), orgID)

	oldValue := map[string]any{
		"email":         "ada@example.com",
		"password_hash": "hash-secret",
		"profile": map[string]any{
			"authorization": "Bearer secret",
			"status":        "active",
		},
	}
	newValue := map[string]any{
		"password":     "plain-secret",
		"access_token": "token-secret",
		"jwt":          "jwt-secret",
		"name":         "Ada",
	}
	if err := recorder.Record(ctx, ActionUpdated, EntityProject, nil, oldValue, newValue); err != nil {
		t.Fatalf("Record() error = %v, want nil", err)
	}

	combined := string(repo.item.OldValue) + string(repo.item.NewValue)
	for _, forbidden := range []string{"password_hash", "hash-secret", "authorization", "Bearer secret", "password", "plain-secret", "access_token", "token-secret", "jwt", "jwt-secret"} {
		if strings.Contains(combined, forbidden) {
			t.Fatalf("audit payload leaked %q: old=%s new=%s", forbidden, repo.item.OldValue, repo.item.NewValue)
		}
	}
	if !strings.Contains(combined, "ada@example.com") || !strings.Contains(combined, "active") || !strings.Contains(combined, "Ada") {
		t.Fatalf("audit payload removed non-sensitive fields: old=%s new=%s", repo.item.OldValue, repo.item.NewValue)
	}
}

func TestRecordUsesConfiguredRepository(t *testing.T) {
	orgID := uuid.New()
	entityID := uuid.New()
	repo := &fakeRepository{}
	Configure(repo)
	t.Cleanup(func() { Configure(nil) })

	ctx := auth.WithOrganizationID(context.Background(), orgID)
	if err := Record(ctx, ActionCreated, EntityRisk, &entityID, nil, map[string]string{"title": "risk"}); err != nil {
		t.Fatalf("Record() error = %v, want nil", err)
	}

	if repo.item.Action != ActionCreated || repo.item.EntityType != EntityRisk {
		t.Fatalf("action/entity = %q/%q", repo.item.Action, repo.item.EntityType)
	}
	if repo.item.EntityID == nil || *repo.item.EntityID != entityID {
		t.Fatalf("entity_id = %v, want %s", repo.item.EntityID, entityID)
	}
}

func TestRecorderRecordPropagatesRepositoryError(t *testing.T) {
	dbErr := errors.New("db unavailable")
	recorder := NewRecorder(&fakeRepository{err: dbErr})
	ctx := auth.WithOrganizationID(context.Background(), uuid.New())

	if err := recorder.Record(ctx, ActionCreated, EntityRisk, nil, nil, map[string]string{"title": "risk"}); !errors.Is(err, dbErr) {
		t.Fatalf("Record() error = %v, want %v", err, dbErr)
	}
}

func TestRecorderRejectsMissingOrganization(t *testing.T) {
	recorder := NewRecorder(&fakeRepository{})
	if err := recorder.Record(context.Background(), ActionCreated, EntityRisk, nil, nil, nil); !errors.Is(err, ErrMissingOrganizationID) {
		t.Fatalf("Record() error = %v, want missing organization", err)
	}
}

func TestRecorderRejectsMissingRepository(t *testing.T) {
	if err := NewRecorder(nil).Record(context.Background(), ActionCreated, EntityRisk, nil, nil, nil); !errors.Is(err, ErrRecorderNotConfigured) {
		t.Fatalf("Record() error = %v, want recorder not configured", err)
	}
}
