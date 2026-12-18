//go:build integration

package map_assessments

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizations"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/projects"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/risks"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/server"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/users"
	"golang.org/x/crypto/bcrypt"
)

const (
	testPassword = "Password1"
	testSecret   = "dev-secret"
)

type riskMapLookup struct {
	repo *Repository
}

func (l riskMapLookup) GetByID(ctx context.Context, orgID, id uuid.UUID) (risks.MapAssessmentReference, error) {
	item, err := l.repo.GetByID(ctx, orgID, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return risks.MapAssessmentReference{}, risks.ErrRelatedResourceNotFound
		}
		return risks.MapAssessmentReference{}, err
	}
	return risks.MapAssessmentReference{ID: item.ID, ProjectID: item.ProjectID}, nil
}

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
	Data T `json:"data"`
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

type mapData struct {
	ID        uuid.UUID `json:"id"`
	ProjectID uuid.UUID `json:"project_id"`
	Purpose   *string   `json:"purpose"`
	Status    string    `json:"status"`
}

type riskData struct {
	ID              uuid.UUID  `json:"id"`
	ProjectID       *uuid.UUID `json:"project_id"`
	MapAssessmentID *uuid.UUID `json:"map_assessment_id"`
	Title           string     `json:"title"`
	Description     *string    `json:"description"`
	Source          string     `json:"source"`
	Category        string     `json:"category"`
	Cause           *string    `json:"cause"`
	Consequence     *string    `json:"consequence"`
	OwnerUserID     *uuid.UUID `json:"owner_user_id"`
	Status          string     `json:"status"`
}

func TestMapAssessmentsIntegration(t *testing.T) {
	deps := newTestServer(t)

	t.Run("G04/PersistsBenefitsAndNonAIAlternative", func(t *testing.T) {
		admin := registerAndLogin(t, deps)
		project := createProject(t, deps, admin, admin.UserID)
		resp, body := postJSON(t, deps.baseURL+"/api/v1/projects/"+project.ID.String()+"/map", authHeaders(admin), map[string]any{
			"purpose":             "Triage support requests",
			"expected_benefits":   "Shorter response time, not yet measured",
			"non_ai_alternatives": "Rule-based routing by trained staff",
		})
		assertStatus(t, resp, http.StatusCreated, body)
		var created responseEnvelope[struct {
			ID                uuid.UUID `json:"id"`
			ExpectedBenefits  *string   `json:"expected_benefits"`
			NonAIAlternatives *string   `json:"non_ai_alternatives"`
		}]
		decodeResponseJSON(t, body, &created)
		if created.Data.ExpectedBenefits == nil || *created.Data.ExpectedBenefits != "Shorter response time, not yet measured" {
			t.Fatalf("created benefits = %v", created.Data.ExpectedBenefits)
		}
		updated := updateMap(t, deps, admin, created.Data.ID, map[string]any{"non_ai_alternatives": "Manual triage with escalation"}, http.StatusOK)
		_ = updated
		resp, body = requestJSON(t, http.MethodGet, deps.baseURL+"/api/v1/map-assessments/"+created.Data.ID.String(), authHeaders(admin), nil)
		assertStatus(t, resp, http.StatusOK, body)
		decodeResponseJSON(t, body, &created)
		if created.Data.NonAIAlternatives == nil || *created.Data.NonAIAlternatives != "Manual triage with escalation" {
			t.Fatalf("persisted alternative = %v", created.Data.NonAIAlternatives)
		}
	})

	t.Run("CRUD/HappyPath", func(t *testing.T) {
		admin := registerAndLogin(t, deps)
		project := createProject(t, deps, admin, admin.UserID)

		created := createMap(t, deps, admin, project.ID, http.StatusCreated)
		assertStatusValue(t, created.Status, "draft")

		active := getMap(t, deps, admin, "/api/v1/projects/"+project.ID.String()+"/map", http.StatusOK)
		assertUUIDValue(t, active.ID, created.ID)

		fetched := getMap(t, deps, admin, "/api/v1/map-assessments/"+created.ID.String(), http.StatusOK)
		assertUUIDValue(t, fetched.ID, created.ID)

		updated := updateMap(t, deps, admin, created.ID, map[string]any{"purpose": "updated", "status": "in_progress"}, http.StatusOK)
		assertStatusValue(t, updated.Status, "in_progress")
		if updated.Purpose == nil || *updated.Purpose != "updated" {
			t.Fatalf("expected updated purpose, got %#v", updated.Purpose)
		}

		deleteMap(t, deps, admin, created.ID, http.StatusNoContent)
		getMap(t, deps, admin, "/api/v1/map-assessments/"+created.ID.String(), http.StatusNotFound)
	})

	t.Run("RetiredProject/MapIsReadOnly", func(t *testing.T) {
		admin := registerAndLogin(t, deps)
		project := createProject(t, deps, admin, admin.UserID)
		item := createMap(t, deps, admin, project.ID, http.StatusCreated)
		if _, err := deps.pool.Exec(context.Background(), `UPDATE ai_projects
			SET status = 'retired', retirement_communication_plan = 'Notify users',
				retirement_rollback_plan = 'Restore service', retirement_retention_plan = 'Retain records',
				retirement_approved_by = $1, retirement_approved_at = now(),
				retirement_executed_by = $1, retirement_executed_at = now()
			WHERE id = $2 AND organization_id = $3`, admin.UserID, project.ID, admin.OrgID); err != nil {
			t.Fatal(err)
		}
		base := deps.baseURL + "/api/v1"
		for _, attempt := range []struct {
			method string
			url    string
			body   any
		}{
			{http.MethodPost, base + "/projects/" + project.ID.String() + "/map", map[string]any{"status": "draft"}},
			{http.MethodPut, base + "/map-assessments/" + item.ID.String(), map[string]any{"purpose": "change"}},
			{http.MethodDelete, base + "/map-assessments/" + item.ID.String(), nil},
			{http.MethodPost, base + "/map-assessments/" + item.ID.String() + "/generate-risk", validGenerateRiskPayload()},
		} {
			resp, body := requestJSON(t, attempt.method, attempt.url, authHeaders(admin), attempt.body)
			assertStatus(t, resp, http.StatusConflict, body)
		}
		getMap(t, deps, admin, "/api/v1/map-assessments/"+item.ID.String(), http.StatusOK)
	})

	t.Run("SingleActive/AutoReplaceOnCreate", func(t *testing.T) {
		admin := registerAndLogin(t, deps)
		project := createProject(t, deps, admin, admin.UserID)

		first := createMap(t, deps, admin, project.ID, http.StatusCreated)
		second := createMap(t, deps, admin, project.ID, http.StatusCreated)

		replaced := getMap(t, deps, admin, "/api/v1/map-assessments/"+first.ID.String(), http.StatusOK)
		assertStatusValue(t, replaced.Status, "replaced")

		active := getMap(t, deps, admin, "/api/v1/projects/"+project.ID.String()+"/map", http.StatusOK)
		assertUUIDValue(t, active.ID, second.ID)
		assertStatusValue(t, active.Status, "draft")
	})

	t.Run("GenerateRisk/NotFoundForOtherOrg", func(t *testing.T) {
		orgA := registerAndLogin(t, deps)
		project := createProject(t, deps, orgA, orgA.UserID)
		created := createMap(t, deps, orgA, project.ID, http.StatusCreated)
		orgB := registerAndLogin(t, deps)

		resp, body := generateRisk(t, deps, orgB, created.ID, validGenerateRiskPayload())
		assertStatus(t, resp, http.StatusNotFound, body)
		assertError(t, body, "NOT_FOUND", "map assessment not found")
	})

	t.Run("GenerateRisk/Validation422OnMissingFields", func(t *testing.T) {
		admin := registerAndLogin(t, deps)
		project := createProject(t, deps, admin, admin.UserID)
		created := createMap(t, deps, admin, project.ID, http.StatusCreated)

		resp, body := generateRisk(t, deps, admin, created.ID, map[string]any{"title": "missing remaining fields"})
		assertStatus(t, resp, http.StatusUnprocessableEntity, body)
		assertValidationDetails(t, body, "description", "category", "cause", "consequence")
	})

	t.Run("GenerateRisk/Validation400OnUnknownField", func(t *testing.T) {
		admin := registerAndLogin(t, deps)
		project := createProject(t, deps, admin, admin.UserID)
		created := createMap(t, deps, admin, project.ID, http.StatusCreated)

		payload := validGenerateRiskPayload()
		payload["extra"] = "blocked"
		resp, body := generateRisk(t, deps, admin, created.ID, payload)
		assertStatus(t, resp, http.StatusBadRequest, body)
		assertValidationDetails(t, body, "body")
	})

	t.Run("GenerateRisk/CreatesRiskOnValidPayload", func(t *testing.T) {
		admin := registerAndLogin(t, deps)
		project := createProject(t, deps, admin, admin.UserID)
		created := createMap(t, deps, admin, project.ID, http.StatusCreated)

		payload := validGenerateRiskPayload()
		resp, body := generateRisk(t, deps, admin, created.ID, payload)
		assertStatus(t, resp, http.StatusCreated, body)

		var got responseEnvelope[riskData]
		decodeResponseJSON(t, body, &got)
		assertGeneratedRisk(t, got.Data, payload, project.ID, created.ID, admin.UserID)
	})

	t.Run("CrossTenant/CreateUnderForeignProject403or404", func(t *testing.T) {
		orgA := registerAndLogin(t, deps)
		project := createProject(t, deps, orgA, orgA.UserID)
		orgB := registerAndLogin(t, deps)

		createMap(t, deps, orgB, project.ID, http.StatusNotFound)
	})

	t.Run("CrossTenant/UpdateForeignMap404", func(t *testing.T) {
		orgA := registerAndLogin(t, deps)
		project := createProject(t, deps, orgA, orgA.UserID)
		created := createMap(t, deps, orgA, project.ID, http.StatusCreated)
		orgB := registerAndLogin(t, deps)

		updateMap(t, deps, orgB, created.ID, map[string]any{"purpose": "blocked"}, http.StatusNotFound)
	})

	t.Run("CrossTenant/GenerateRiskOnForeignMap404", func(t *testing.T) {
		orgA := registerAndLogin(t, deps)
		project := createProject(t, deps, orgA, orgA.UserID)
		created := createMap(t, deps, orgA, project.ID, http.StatusCreated)
		orgB := registerAndLogin(t, deps)

		resp, body := generateRisk(t, deps, orgB, created.ID, validGenerateRiskPayload())
		assertStatus(t, resp, http.StatusNotFound, body)
		assertError(t, body, "NOT_FOUND", "map assessment not found")
	})

	t.Run("Ownership/ExistingMatrixSmoke", func(t *testing.T) {
		admin := registerAndLogin(t, deps)
		project := createProject(t, deps, admin, admin.UserID)
		setMemberRole(t, deps, admin.OrgID, admin.UserID, auth.RoleProjectOwner)
		ownerMap := createMap(t, deps, admin, project.ID, http.StatusCreated)

		otherOwner := registerAndLogin(t, deps)
		addUserToOrg(t, deps, otherOwner, admin.OrgID, auth.RoleProjectOwner)
		otherOwner.OrgID = admin.OrgID
		createMap(t, deps, otherOwner, project.ID, http.StatusForbidden)
		updateMap(t, deps, otherOwner, ownerMap.ID, map[string]any{"purpose": "blocked"}, http.StatusForbidden)

		orgB := registerAndLogin(t, deps)
		getMap(t, deps, orgB, "/api/v1/projects/"+project.ID.String()+"/map", http.StatusNotFound)
		getMap(t, deps, orgB, "/api/v1/map-assessments/"+ownerMap.ID.String(), http.StatusNotFound)
	})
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
	projectsSvc := projects.NewService(projects.Dependencies{Repo: projectsRepo, Members: membersRepo})
	projectsHandler := projects.NewHandler(projectsSvc, projects.NewSupplierService(pool, projectsRepo))
	risksRepo := risks.NewRepository(pool)
	mapRepo := NewRepository(pool)
	risksSvc := risks.NewService(risks.Dependencies{Repo: risksRepo, ProjectsRepo: projectsRepo, MapRepo: riskMapLookup{repo: mapRepo}, Members: membersRepo})
	mapSvc := NewService(mapRepo, projectsRepo, risksSvc)
	mapHandler := NewHandler(mapSvc)

	apiRoutes := func(r chi.Router) {
		auth.Mount(r, authSvc, middleware.RequireJWT(issuer))
		projects.Mount(r, projectsHandler, middleware.RequireJWT(issuer), middleware.RequireOrganization(membersRepo))
		Mount(r, mapHandler, middleware.RequireJWT(issuer), middleware.RequireOrganization(membersRepo), middleware.RequireAction)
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
	resp, body := postJSON(t, deps.baseURL+"/api/v1/auth/register", nil, map[string]string{
		"name":              "Map Integration User",
		"email":             email,
		"password":          testPassword,
		"organization_name": "map-" + uuid.NewString(),
	})
	assertStatus(t, resp, http.StatusCreated, body)

	var registered responseEnvelope[registerData]
	decodeResponseJSON(t, body, &registered)
	userID := mustParseUUID(t, registered.Data.UserID)
	orgID := mustParseUUID(t, registered.Data.OrganizationID)
	token := fetchToken(t, deps, email)

	identity := registeredIdentity{UserID: userID, OrgID: orgID, Email: email, Token: token}
	t.Cleanup(func() {
		cleanupIdentity(t, deps, identity)
	})
	return identity
}

func fetchToken(t *testing.T, deps *testDeps, email string) string {
	t.Helper()

	resp, body := postJSON(t, deps.baseURL+"/api/v1/auth/login", nil, map[string]string{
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

func createProject(t *testing.T, deps *testDeps, identity registeredIdentity, ownerUserID uuid.UUID) projectData {
	t.Helper()

	resp, body := postJSON(t, deps.baseURL+"/api/v1/projects/", authHeaders(identity), map[string]any{
		"name":          "Map Smoke Project",
		"owner_user_id": ownerUserID.String(),
		"ai_type":       "llm_chatbot",
		"status":        "draft",
	})
	assertStatus(t, resp, http.StatusCreated, body)

	var project responseEnvelope[projectData]
	decodeResponseJSON(t, body, &project)
	return project.Data
}

func createMap(t *testing.T, deps *testDeps, identity registeredIdentity, projectID uuid.UUID, want int) mapData {
	t.Helper()

	resp, body := postJSON(t, deps.baseURL+"/api/v1/projects/"+projectID.String()+"/map", authHeaders(identity), map[string]any{
		"purpose":       "initial",
		"personal_data": true,
	})
	assertStatus(t, resp, want, body)
	if want != http.StatusCreated {
		return mapData{}
	}

	var created responseEnvelope[mapData]
	decodeResponseJSON(t, body, &created)
	return created.Data
}

func getMap(t *testing.T, deps *testDeps, identity registeredIdentity, path string, want int) mapData {
	t.Helper()

	resp, body := requestJSON(t, http.MethodGet, deps.baseURL+path, authHeaders(identity), nil)
	assertStatus(t, resp, want, body)
	if want != http.StatusOK {
		return mapData{}
	}

	var got responseEnvelope[mapData]
	decodeResponseJSON(t, body, &got)
	return got.Data
}

func updateMap(t *testing.T, deps *testDeps, identity registeredIdentity, id uuid.UUID, payload map[string]any, want int) mapData {
	t.Helper()

	resp, body := requestJSON(t, http.MethodPut, deps.baseURL+"/api/v1/map-assessments/"+id.String(), authHeaders(identity), payload)
	assertStatus(t, resp, want, body)
	if want != http.StatusOK {
		return mapData{}
	}

	var updated responseEnvelope[mapData]
	decodeResponseJSON(t, body, &updated)
	return updated.Data
}

func deleteMap(t *testing.T, deps *testDeps, identity registeredIdentity, id uuid.UUID, want int) {
	t.Helper()

	resp, body := requestJSON(t, http.MethodDelete, deps.baseURL+"/api/v1/map-assessments/"+id.String(), authHeaders(identity), nil)
	assertStatus(t, resp, want, body)
}

func generateRisk(t *testing.T, deps *testDeps, identity registeredIdentity, id uuid.UUID, payload map[string]any) (*http.Response, []byte) {
	t.Helper()
	return postJSON(t, deps.baseURL+"/api/v1/map-assessments/"+id.String()+"/generate-risk", authHeaders(identity), payload)
}

func validGenerateRiskPayload() map[string]any {
	return map[string]any{
		"title":       "Model drift risk",
		"description": "Model output quality can degrade as input distributions change.",
		"category":    "robustness",
		"cause":       "Unmonitored data drift",
		"consequence": "Incorrect recommendations reach users",
	}
}

func postJSON(t *testing.T, url string, headers map[string]string, body any) (*http.Response, []byte) {
	t.Helper()
	return requestJSON(t, http.MethodPost, url, headers, body)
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

func addUserToOrg(t *testing.T, deps *testDeps, identity registeredIdentity, orgID uuid.UUID, role auth.Role) {
	t.Helper()

	if _, err := deps.pool.Exec(context.Background(), `
		INSERT INTO organization_members (organization_id, user_id, role)
		VALUES ($1, $2, $3)
		ON CONFLICT (organization_id, user_id)
		DO UPDATE SET role = EXCLUDED.role, updated_at = now()`, orgID, identity.UserID, string(role)); err != nil {
		t.Fatalf("add user to org: %v", err)
	}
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

func cleanupIdentity(t *testing.T, deps *testDeps, identity registeredIdentity) {
	t.Helper()

	ctx := context.Background()
	if _, err := deps.pool.Exec(ctx, `DELETE FROM map_assessments WHERE organization_id = $1`, identity.OrgID); err != nil {
		t.Fatalf("cleanup map assessments: %v", err)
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
	if _, err := pool.Exec(ctx, `DELETE FROM map_assessments WHERE organization_id IN (SELECT id FROM organizations WHERE slug LIKE 'map-%')`); err != nil {
		t.Fatalf("cleanup map assessments: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM ai_projects WHERE organization_id IN (SELECT id FROM organizations WHERE slug LIKE 'map-%')`); err != nil {
		t.Fatalf("cleanup ai projects: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM users WHERE email LIKE 'map-%@example.com'`); err != nil {
		t.Fatalf("cleanup users: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM organizations WHERE slug LIKE 'map-%'`); err != nil {
		t.Fatalf("cleanup organizations: %v", err)
	}
}

func randomEmail() string {
	return fmt.Sprintf("map-%s@example.com", uuid.NewString())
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

func assertValidationDetails(t *testing.T, body []byte, fields ...string) {
	t.Helper()

	var got errorResponse
	decodeResponseJSON(t, body, &got)
	if got.Error.Code != "VALIDATION_ERROR" {
		t.Fatalf("error code = %q, want VALIDATION_ERROR in %s", got.Error.Code, body)
	}

	payload, err := json.Marshal(got.Error.Details)
	if err != nil {
		t.Fatalf("marshal details %#v: %v", got.Error.Details, err)
	}

	var details map[string][]string
	if err := json.Unmarshal(payload, &details); err == nil {
		for _, field := range fields {
			if len(details[field]) == 0 {
				t.Fatalf("details[%q] is empty; details=%#v", field, details)
			}
		}
		return
	}

	var bodyDetails []string
	if err := json.Unmarshal(payload, &bodyDetails); err != nil {
		t.Fatalf("details has unexpected shape %s: %v", payload, err)
	}
	for _, field := range fields {
		found := false
		for _, detail := range bodyDetails {
			if detail == field {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("details does not include %q; details=%#v", field, bodyDetails)
		}
	}
}

func assertGeneratedRisk(t *testing.T, got riskData, payload map[string]any, projectID, mapID, ownerUserID uuid.UUID) {
	t.Helper()

	if got.ID == uuid.Nil {
		t.Fatal("generated risk id is nil")
	}
	if got.ProjectID == nil || *got.ProjectID != projectID {
		t.Fatalf("project_id = %#v, want %s", got.ProjectID, projectID)
	}
	if got.MapAssessmentID == nil || *got.MapAssessmentID != mapID {
		t.Fatalf("map_assessment_id = %#v, want %s", got.MapAssessmentID, mapID)
	}
	if got.OwnerUserID == nil || *got.OwnerUserID != ownerUserID {
		t.Fatalf("owner_user_id = %#v, want %s", got.OwnerUserID, ownerUserID)
	}
	if got.Source != "map" {
		t.Fatalf("source = %q, want map", got.Source)
	}
	if got.Status != "new" {
		t.Fatalf("status = %q, want new", got.Status)
	}
	assertStringValue(t, got.Title, payload["title"])
	assertStringValue(t, got.Category, payload["category"])
	assertStringPointerValue(t, got.Description, payload["description"])
	assertStringPointerValue(t, got.Cause, payload["cause"])
	assertStringPointerValue(t, got.Consequence, payload["consequence"])
}

func assertStringValue(t *testing.T, got string, want any) {
	t.Helper()
	if got != want {
		t.Fatalf("value = %q, want %q", got, want)
	}
}

func assertStringPointerValue(t *testing.T, got *string, want any) {
	t.Helper()
	if got == nil {
		t.Fatalf("value = nil, want %q", want)
	}
	if *got != want {
		t.Fatalf("value = %q, want %q", *got, want)
	}
}

func assertUUIDValue(t *testing.T, got, want uuid.UUID) {
	t.Helper()
	if got != want {
		t.Fatalf("expected uuid %s, got %s", want, got)
	}
}

func assertStatusValue(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("expected status %q, got %q", want, got)
	}
}

func decodeResponseJSON(t *testing.T, body []byte, dest any) {
	t.Helper()
	if err := json.Unmarshal(body, dest); err != nil {
		t.Fatalf("decode response %s: %v", body, err)
	}
}
