//go:build integration

package risks

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/config"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/database"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/evidences"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/middleware"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizations"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/projects"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/server"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/users"
	"golang.org/x/crypto/bcrypt"
)

const (
	testPassword = "Password1"
	testSecret   = "dev-secret"
)

type testDeps struct {
	baseURL string
	pool    *pgxpool.Pool
}

type registeredIdentity struct {
	UserID uuid.UUID
	OrgID  uuid.UUID
	Email  string
	Token  string
}

type responseEnvelope[T any] struct {
	Data T   `json:"data"`
	Meta any `json:"meta,omitempty"`
}

type errorResponse struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Details any    `json:"details,omitempty"`
	} `json:"error"`
}

type registerData struct {
	UserID         string `json:"user_id"`
	OrganizationID string `json:"organization_id"`
}

type loginData struct {
	AccessToken string `json:"access_token"`
}

type projectData struct {
	ID uuid.UUID `json:"id"`
}

type paginationMeta struct {
	Page       int `json:"page"`
	PageSize   int `json:"page_size"`
	Total      int `json:"total"`
	TotalPages int `json:"total_pages"`
}

func newTestServer(t *testing.T) *testDeps {
	t.Helper()

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		databaseURL = "postgres://openrmf:openrmf@localhost:5433/openrmf_ai?sslmode=disable"
	}

	ctx := context.Background()
	migrationsDir := filepath.Clean(filepath.Join("..", "..", "migrations"))
	if err := database.Up(ctx, databaseURL, migrationsDir); err != nil {
		t.Fatalf("run migrations: %v", err)
	}

	pool, err := database.New(ctx, databaseURL, database.WithMaxConns(4))
	if err != nil {
		t.Fatalf("connect database: %v", err)
	}
	cleanupAll(t, pool)

	usersRepo := users.NewRepository(pool)
	usersSvc := users.NewService(usersRepo, bcrypt.MinCost)
	orgRepo := organizations.NewRepository(pool)
	membersRepo := organizations.NewMembersRepository(pool)
	orgSvc := organizations.NewService(orgRepo, membersRepo, pool)
	issuer := auth.NewIssuer([]byte(testSecret), time.Hour)
	authSvc := auth.NewService(usersSvc, orgSvc, orgRepo, membersRepo, nil, pool, issuer)
	projectsRepo := projects.NewRepository(pool)
	evidencesRepo := evidences.NewRepository(pool)
	projectsSvc := projects.NewService(projects.Dependencies{Repo: projectsRepo, Members: membersRepo, Pool: pool, Evidences: evidencesRepo})
	projectsHandler := projects.NewHandler(projectsSvc, projects.NewSupplierService(pool, projectsRepo))
	risksRepo := NewRepository(pool)
	risksSvc := NewService(Dependencies{Repo: risksRepo, ProjectsRepo: projectsRepo, Members: membersRepo, Pool: pool, Evidences: evidencesRepo})
	risksHandler := NewHandler(risksSvc)

	requireJWT := middleware.RequireJWT(issuer)
	requireOrg := middleware.RequireOrganization(membersRepo)
	apiRoutes := func(r chi.Router) {
		auth.Mount(r, authSvc, requireJWT)
		projects.Mount(r, projectsHandler, requireJWT, requireOrg)
		Mount(r, risksHandler, requireJWT, requireOrg, middleware.RequireAction)
		MountProjectScoped(r, risksHandler, requireJWT, requireOrg, middleware.RequireAction)
	}

	cfg := &config.Config{AppPort: 0}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	httpServer := server.New(cfg, pool, "test", logger, apiRoutes)
	ts := httptest.NewServer(httpServer.Handler)

	t.Cleanup(func() {
		cleanupAll(t, pool)
		ts.Close()
		pool.Close()
	})
	return &testDeps{baseURL: ts.URL, pool: pool}
}

func registerAndLogin(t *testing.T, deps *testDeps) registeredIdentity {
	t.Helper()

	email := randomEmail()
	resp, body := requestJSON(t, http.MethodPost, deps.baseURL+"/api/v1/auth/register", nil, map[string]string{
		"name":              "Risks Integration User",
		"email":             email,
		"password":          testPassword,
		"organization_name": "risk-" + uuid.NewString(),
	})
	assertStatus(t, resp, http.StatusCreated, body)

	var registered responseEnvelope[registerData]
	decodeResponseJSON(t, body, &registered)
	identity := registeredIdentity{
		UserID: mustParseUUID(t, registered.Data.UserID),
		OrgID:  mustParseUUID(t, registered.Data.OrganizationID),
		Email:  email,
		Token:  fetchToken(t, deps, email),
	}
	t.Cleanup(func() {
		cleanupIdentity(t, deps, identity)
	})
	return identity
}

func fetchToken(t *testing.T, deps *testDeps, email string) string {
	t.Helper()

	resp, body := requestJSON(t, http.MethodPost, deps.baseURL+"/api/v1/auth/login", nil, map[string]string{
		"email":    email,
		"password": testPassword,
	})
	assertStatus(t, resp, http.StatusOK, body)

	var loggedIn responseEnvelope[loginData]
	decodeResponseJSON(t, body, &loggedIn)
	if loggedIn.Data.AccessToken == "" {
		t.Fatalf("expected access token, got %s", body)
	}
	return loggedIn.Data.AccessToken
}

func createProject(t *testing.T, deps *testDeps, identity registeredIdentity, name string) projectData {
	t.Helper()

	resp, body := requestJSON(t, http.MethodPost, deps.baseURL+"/api/v1/projects/", authHeaders(identity), map[string]any{
		"name":          name,
		"owner_user_id": identity.UserID.String(),
		"ai_type":       "llm_chatbot",
		"status":        "draft",
	})
	assertStatus(t, resp, http.StatusCreated, body)

	var got responseEnvelope[projectData]
	decodeResponseJSON(t, body, &got)
	return got.Data
}

func setMemberRole(t *testing.T, deps *testDeps, orgID, userID uuid.UUID, role auth.Role) {
	t.Helper()

	if _, err := deps.pool.Exec(context.Background(), `
		UPDATE organization_members
		SET role = $1, updated_at = now()
		WHERE organization_id = $2 AND user_id = $3`, string(role), orgID, userID); err != nil {
		t.Fatalf("set member role: %v", err)
	}
}

func requestJSON(t *testing.T, method, url string, headers map[string]string, body any) (*http.Response, []byte) {
	t.Helper()

	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}
		reader = bytes.NewReader(payload)
	}

	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return resp, respBody
}

func authHeaders(identity registeredIdentity) map[string]string {
	return map[string]string{
		"Authorization":     "Bearer " + identity.Token,
		"X-Organization-ID": identity.OrgID.String(),
	}
}

func cleanupIdentity(t *testing.T, deps *testDeps, identity registeredIdentity) {
	t.Helper()

	ctx := context.Background()
	if _, err := deps.pool.Exec(ctx, `DELETE FROM risks WHERE organization_id = $1`, identity.OrgID); err != nil {
		t.Fatalf("cleanup risks: %v", err)
	}
	if _, err := deps.pool.Exec(ctx, `DELETE FROM ai_projects WHERE organization_id = $1 OR owner_user_id = $2`, identity.OrgID, identity.UserID); err != nil {
		t.Fatalf("cleanup ai projects: %v", err)
	}
	if _, err := deps.pool.Exec(ctx, `DELETE FROM organization_members WHERE organization_id = $1 OR user_id = $2`, identity.OrgID, identity.UserID); err != nil {
		t.Fatalf("cleanup organization members: %v", err)
	}
	if _, err := deps.pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, identity.OrgID); err != nil {
		t.Fatalf("cleanup organization: %v", err)
	}
	if _, err := deps.pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, identity.UserID); err != nil {
		t.Fatalf("cleanup user: %v", err)
	}
}

func cleanupAll(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()

	ctx := context.Background()
	if _, err := pool.Exec(ctx, `DELETE FROM risks WHERE organization_id IN (SELECT id FROM organizations WHERE slug LIKE 'risk-%')`); err != nil {
		t.Fatalf("cleanup risks: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM ai_projects WHERE organization_id IN (SELECT id FROM organizations WHERE slug LIKE 'risk-%')`); err != nil {
		t.Fatalf("cleanup ai projects: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM users WHERE email LIKE 'risk-%@example.com'`); err != nil {
		t.Fatalf("cleanup users: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM organizations WHERE slug LIKE 'risk-%'`); err != nil {
		t.Fatalf("cleanup organizations: %v", err)
	}
}

func randomEmail() string {
	return fmt.Sprintf("risk-%s@example.com", uuid.NewString())
}

func mustParseUUID(t *testing.T, value string) uuid.UUID {
	t.Helper()
	parsed, err := uuid.Parse(value)
	if err != nil {
		t.Fatalf("parse uuid %q: %v", value, err)
	}
	return parsed
}

func assertStatus(t *testing.T, resp *http.Response, want int, body []byte) {
	t.Helper()
	if resp.StatusCode != want {
		t.Fatalf("expected status %d, got %d: %s", want, resp.StatusCode, body)
	}
}

func assertError(t *testing.T, body []byte, code, message string) {
	t.Helper()

	var got errorResponse
	decodeResponseJSON(t, body, &got)
	if got.Error.Code != code || got.Error.Message != message {
		t.Fatalf("expected error %s %q, got %s %q in %s", code, message, got.Error.Code, got.Error.Message, body)
	}
}

func decodeMeta(t *testing.T, meta any, dest any) {
	t.Helper()

	payload, err := json.Marshal(meta)
	if err != nil {
		t.Fatalf("marshal meta %#v: %v", meta, err)
	}
	decodeResponseJSON(t, payload, dest)
}

func decodeResponseJSON(t *testing.T, body []byte, dest any) {
	t.Helper()
	if err := json.Unmarshal(body, dest); err != nil {
		t.Fatalf("decode response %s: %v", body, err)
	}
}
