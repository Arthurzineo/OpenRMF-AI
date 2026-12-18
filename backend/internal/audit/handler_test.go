package audit

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/server"
)

type handlerRepository struct {
	items   []AuditLog
	total   int
	err     error
	called  bool
	orgID   uuid.UUID
	filters ListFilters
}

func (r *handlerRepository) Create(_ context.Context, _ AuditLog) error {
	return nil
}

func (r *handlerRepository) List(_ context.Context, orgID uuid.UUID, filters ListFilters) ([]AuditLog, int, error) {
	r.called = true
	r.orgID = orgID
	r.filters = filters
	return r.items, r.total, r.err
}

func (r *handlerRepository) RecentActivity(_ context.Context, _ uuid.UUID, _ int) ([]RecentActivityItem, error) {
	return nil, r.err
}

func TestHandlerListFiltersByEntity(t *testing.T) {
	orgID := uuid.New()
	entityID := uuid.New()
	repo := &handlerRepository{}
	handler := NewHandler(NewService(repo))

	req := httptest.NewRequest(http.MethodGet, "/audit/logs?entity_type=risk&entity_id="+entityID.String(), nil)
	req = req.WithContext(auth.WithOrganizationID(req.Context(), orgID))
	rec := httptest.NewRecorder()

	handler.List(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if !repo.called {
		t.Fatal("repo.List was not called")
	}
	if repo.orgID != orgID {
		t.Fatalf("orgID = %s, want %s", repo.orgID, orgID)
	}
	if repo.filters.EntityType == nil || *repo.filters.EntityType != EntityRisk {
		t.Fatalf("entity_type filter = %v, want %q", repo.filters.EntityType, EntityRisk)
	}
	if repo.filters.EntityID == nil || *repo.filters.EntityID != entityID {
		t.Fatalf("entity_id filter = %v, want %s", repo.filters.EntityID, entityID)
	}
}

func TestHandlerListValidatesFromToFormat(t *testing.T) {
	repo := &handlerRepository{}
	handler := NewHandler(NewService(repo))
	req := httptest.NewRequest(http.MethodGet, "/audit/logs?from=2026-13-01&to=not-a-date", nil)
	req = req.WithContext(auth.WithOrganizationID(req.Context(), uuid.New()))
	rec := httptest.NewRecorder()

	handler.List(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusUnprocessableEntity, rec.Body.String())
	}
	if repo.called {
		t.Fatal("repo.List was called for invalid date filters")
	}
	var payload struct {
		Error struct {
			Code    string              `json:"code"`
			Details map[string][]string `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.Error.Code != "VALIDATION_ERROR" {
		t.Fatalf("error code = %q, want VALIDATION_ERROR", payload.Error.Code)
	}
	if len(payload.Error.Details["from"]) == 0 || len(payload.Error.Details["to"]) == 0 {
		t.Fatalf("details = %#v, want from and to errors", payload.Error.Details)
	}
}

func TestHandlerListReturnsPaginationMeta(t *testing.T) {
	repo := &handlerRepository{
		total: 45,
		items: []AuditLog{{
			ID:             uuid.New(),
			OrganizationID: uuid.New(),
			Action:         ActionCreated,
			EntityType:     EntityProject,
			CreatedAt:      time.Date(2026, 5, 19, 12, 0, 0, 0, time.UTC),
		}},
	}
	handler := NewHandler(NewService(repo))
	req := httptest.NewRequest(http.MethodGet, "/audit/logs?page=2&page_size=10", nil)
	req = req.WithContext(auth.WithOrganizationID(req.Context(), uuid.New()))
	rec := httptest.NewRecorder()

	handler.List(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if repo.filters.Page != 2 || repo.filters.PageSize != 10 {
		t.Fatalf("repo page/pageSize = %d/%d, want 2/10", repo.filters.Page, repo.filters.PageSize)
	}
	var payload struct {
		Meta map[string]int `json:"meta"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	want := map[string]int{"page": 2, "page_size": 10, "total": 45, "total_pages": 5}
	for key, value := range want {
		if payload.Meta[key] != value {
			t.Fatalf("meta[%q] = %d, want %d; meta = %#v", key, payload.Meta[key], value, payload.Meta)
		}
	}
}

func TestMountRejectsRiskAnalyst(t *testing.T) {
	repo := &handlerRepository{}
	router := chi.NewRouter()
	Mount(router, NewHandler(NewService(repo)), passThroughMiddleware, passThroughMiddleware, requireAction)

	req := httptest.NewRequest(http.MethodGet, "/audit/logs", nil)
	ctx := auth.WithOrganizationID(req.Context(), uuid.New())
	ctx = auth.WithRole(ctx, string(auth.RoleRiskAnalyst))
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusForbidden, rec.Body.String())
	}
	if repo.called {
		t.Fatal("repo.List was called for forbidden role")
	}
}

func passThroughMiddleware(next http.Handler) http.Handler {
	return next
}

func requireAction(action auth.Action) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role, ok := auth.RoleFrom(r.Context())
			if !ok {
				server.WriteUnauthorized(w, "role is required")
				return
			}
			if !auth.CanDo(auth.Role(role), action) {
				server.WriteError(w, http.StatusForbidden, server.CodeForbidden, "action forbidden", nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
