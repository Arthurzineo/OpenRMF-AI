//go:build integration

package platform

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/database"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/middleware"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizations"
)

func TestPlatformReadIsolationIntegration(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://openrmf:openrmf@localhost:5433/openrmf_ai?sslmode=disable"
	}
	ctx := context.Background()
	if err := database.Up(ctx, url, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	operatorID, auditorID, tenantAdminID, orgID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{operatorID, auditorID, tenantAdminID} {
		if _, err := pool.Exec(ctx, `INSERT INTO users (id,name,email,password_hash) VALUES ($1,'test',$2,'test-only')`, id, id.String()+"@example.test"); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM platform_operators WHERE user_id=$1`, operatorID)
		pool.Exec(ctx, `DELETE FROM platform_operators WHERE user_id=$1`, auditorID)
		pool.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID)
		pool.Exec(ctx, `DELETE FROM users WHERE id IN ($1,$2,$3)`, operatorID, auditorID, tenantAdminID)
		pool.Close()
	})
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id,name,slug) VALUES ($1,'Institution Sentinel',$2)`, orgID, "org-"+orgID.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO organization_members (organization_id,user_id,role) VALUES ($1,$2,'admin')`, orgID, tenantAdminID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO ai_projects (organization_id,name,ai_type,status) VALUES ($1,'Private project sentinel','rag','draft')`, orgID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO platform_operators (user_id,role) VALUES ($1,'owner')`, operatorID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO platform_operators (user_id,role) VALUES ($1,'auditor')`, auditorID); err != nil { t.Fatal(err) }
	if _, err := organizations.NewMembersRepository(pool).LookupRole(ctx, orgID, operatorID); err == nil {
		t.Fatal("platform operator acquired tenant membership implicitly")
	}
	issuer := auth.NewIssuer([]byte("local-integration-secret"), time.Hour)
	router := chi.NewRouter()
	Mount(router, NewHandler(NewService(pool)), middleware.RequireJWT(issuer), nil)

	request := func(userID uuid.UUID, path, orgHeader string) *httptest.ResponseRecorder {
		token, err := issuer.Sign(userID)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		if orgHeader != "" {
			req.Header.Set("X-Organization-ID", orgHeader)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	if rec := request(tenantAdminID, "/platform/organizations", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("tenant admin got %d: %s", rec.Code, rec.Body)
	}
	if rec := request(auditorID, "/platform/audit", ""); rec.Code != http.StatusOK { t.Fatalf("platform auditor audit status=%d: %s", rec.Code, rec.Body) }
	if rec := request(operatorID, "/platform/organizations", orgID.String()); rec.Code != http.StatusBadRequest {
		t.Fatalf("forged tenant header got %d: %s", rec.Code, rec.Body)
	}
	rec := request(operatorID, "/platform/organizations", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("operator got %d: %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "Private project sentinel") || strings.Contains(rec.Body.String(), tenantAdminID.String()+"@example.test") {
		t.Fatal("platform metrics leaked tenant content")
	}
	var envelope struct {
		Data []OrganizationView `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range envelope.Data {
		if item.ID == orgID {
			found = item.ProjectsBand == "1-4"
		}
	}
	if !found {
		t.Fatalf("unexpected metrics: %s", rec.Body)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("platform response is cacheable")
	}
	if _, err := pool.Exec(ctx, `UPDATE platform_operators SET is_active=false WHERE user_id=$1`, operatorID); err != nil {
		t.Fatal(err)
	}
	if rec := request(operatorID, "/platform/summary", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("revoked operator got %d: %s", rec.Code, rec.Body)
	}
}
