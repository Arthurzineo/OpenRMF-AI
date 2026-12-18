package organizations_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/middleware"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizations"
)

func TestMountMembersReadRequiresRBACAction(t *testing.T) {
	orgID := uuid.New()
	userID := uuid.New()
	router := chi.NewRouter()
	organizations.Mount(router, organizations.NewHandler(nil, nil, nil), func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := auth.WithRole(r.Context(), string(auth.RoleRiskAnalyst))
			ctx = auth.WithUserID(ctx, userID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := auth.WithOrganizationID(r.Context(), orgID)
			ctx = organizations.WithOrganizationID(ctx, orgID)
			ctx = organizations.WithRole(ctx, string(auth.RoleRiskAnalyst))
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}, middleware.RequireAction(auth.ActionRiskRead), middleware.RequireAction(auth.ActionOrgMembersRead), middleware.RequireAction(auth.ActionOrgMembersManage))

	req := httptest.NewRequest(http.MethodGet, "/organization/members", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("GET /organization/members status = %d, want %d; body=%s", rec.Code, http.StatusForbidden, rec.Body.String())
	}
}
