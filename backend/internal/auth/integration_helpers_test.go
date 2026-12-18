//go:build integration

package auth_test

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
	"github.com/openrmf-ai/openrmf-ai-backend/internal/middleware"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizational_profile"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizations"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/server"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/users"
	"golang.org/x/crypto/bcrypt"
)

const (
	testPassword = "Password1"
	testSecret   = "dev-secret"
)

type testDeps struct {
	baseURL     string
	pool        *pgxpool.Pool
	issuer      *auth.Issuer
	orgRepo     *organizations.Repository
	membersRepo *organizations.MembersRepository
}

type insertedIdentity struct {
	UserID uuid.UUID
	OrgID  uuid.UUID
	Email  string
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
	profileRepo := organizational_profile.NewRepository(pool)
	issuer := auth.NewIssuer([]byte(testSecret), time.Hour)
	authSvc := auth.NewService(usersSvc, orgSvc, orgRepo, membersRepo, profileRepo, pool, issuer)
	authMount := func(r chi.Router) {
		auth.Mount(r, authSvc, middleware.RequireSession(issuer, authSvc))
		mountTestProtectedRoutes(r, issuer, membersRepo)
	}

	cfg := &config.Config{AppPort: 0}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	httpServer := server.New(cfg, pool, "test", logger, authMount)
	ts := httptest.NewServer(httpServer.Handler)

	t.Cleanup(func() {
		cleanupAll(t, pool)
		ts.Close()
		pool.Close()
	})

	return &testDeps{
		baseURL:     ts.URL,
		pool:        pool,
		issuer:      issuer,
		orgRepo:     orgRepo,
		membersRepo: membersRepo,
	}
}

func mountTestProtectedRoutes(r chi.Router, issuer *auth.Issuer, membersRepo *organizations.MembersRepository) {
	r.Group(func(r chi.Router) {
		r.Use(middleware.RequireJWT(issuer))
		r.Use(middleware.RequireOrganization(membersRepo))
		r.Get("/test/org-protected", func(w http.ResponseWriter, r *http.Request) {
			server.WriteJSON(w, http.StatusOK, map[string]string{"ok": "true"}, nil)
		})
		r.With(middleware.RequireAction(auth.ActionRiskCreate)).Get("/test/rbac-risk-create", func(w http.ResponseWriter, r *http.Request) {
			server.WriteJSON(w, http.StatusOK, map[string]string{"ok": "true"}, nil)
		})
	})
}

func insertOrgAndUser(t *testing.T, deps *testDeps) insertedIdentity {
	t.Helper()

	email := randomEmail()
	hash, err := bcrypt.GenerateFromPassword([]byte(testPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	var userID uuid.UUID
	err = deps.pool.QueryRow(context.Background(), `
		INSERT INTO users (name, email, password_hash)
		VALUES ($1, $2, $3)
		RETURNING id`, "Integration User", email, string(hash)).Scan(&userID)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}

	orgName := "Integration Org " + uuid.NewString()
	orgSlug := "itest-" + uuid.NewString()
	var orgID uuid.UUID
	err = deps.pool.QueryRow(context.Background(), `
		INSERT INTO organizations (name, slug)
		VALUES ($1, $2)
		RETURNING id`, orgName, orgSlug).Scan(&orgID)
	if err != nil {
		t.Fatalf("insert organization: %v", err)
	}

	_, err = deps.pool.Exec(context.Background(), `
		INSERT INTO organization_members (organization_id, user_id, role)
		VALUES ($1, $2, 'admin')`, orgID, userID)
	if err != nil {
		t.Fatalf("insert membership: %v", err)
	}

	return insertedIdentity{UserID: userID, OrgID: orgID, Email: email}
}

func randomEmail() string {
	return fmt.Sprintf("itest-%s@example.com", uuid.NewString())
}

func deactivateUser(t *testing.T, deps *testDeps, userID uuid.UUID) {
	t.Helper()
	if _, err := deps.pool.Exec(context.Background(), `UPDATE users SET is_active = false WHERE id = $1`, userID); err != nil {
		t.Fatalf("deactivate user: %v", err)
	}
}

func demoteToAuditor(t *testing.T, deps *testDeps, orgID, userID uuid.UUID) {
	t.Helper()
	if _, err := deps.pool.Exec(context.Background(), `
		UPDATE organization_members
		SET role = 'auditor'
		WHERE organization_id = $1 AND user_id = $2`, orgID, userID); err != nil {
		t.Fatalf("demote user: %v", err)
	}
}

func cleanupAll(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `DELETE FROM users WHERE email LIKE 'itest-%@example.com'`); err != nil {
		t.Fatalf("cleanup users: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM organizations WHERE slug LIKE 'itest-%' OR slug IN ('integration-org', 'duplicate-org')`); err != nil {
		t.Fatalf("cleanup organizations: %v", err)
	}
}

func postJSON(t *testing.T, url string, body any) (*http.Response, []byte) {
	t.Helper()

	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}

	resp, err := http.Post(url, "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("post %s: %v", url, err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return resp, respBody
}

func getWithHeaders(t *testing.T, url string, headers map[string]string) (*http.Response, []byte) {
	t.Helper()

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get %s: %v", url, err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return resp, respBody
}
