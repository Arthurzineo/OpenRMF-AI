//go:build integration

package organizations_test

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
	testSecret   = "org-members-secret"
)

type testDeps struct {
	baseURL string
	pool    *pgxpool.Pool
}

type responseEnvelope[T any] struct {
	Data T `json:"data"`
}

type registerResponse struct {
	UserID         string `json:"user_id"`
	OrganizationID string `json:"organization_id"`
}

type loginResponse struct {
	AccessToken string `json:"access_token"`
}

type memberResponse struct {
	UserID string `json:"user_id"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Role   string `json:"role"`
}

type registeredIdentity struct {
	UserID string
	OrgID  string
	Name   string
	Email  string
	Token  string
}

func TestOrganizationMembersEndpoint(t *testing.T) {
	deps := newTestServer(t)

	t.Run("assignees expose only names and ids in the active tenant", func(t *testing.T) {
		identity := registerIdentity(t, deps, "Assigned Member")
		resp, body := memberJSON(t, http.MethodGet, deps, identity.Token, identity.OrgID, "/api/v1/organization/assignees", nil)
		assertStatus(t, resp, http.StatusOK, body)
		var envelope responseEnvelope[[]map[string]any]
		decodeJSON(t, body, &envelope)
		if len(envelope.Data) != 1 || len(envelope.Data[0]) != 2 || envelope.Data[0]["user_id"] != identity.UserID || envelope.Data[0]["name"] != identity.Name {
			t.Fatal("unexpected assignee projection")
		}
	})
	t.Run("lists active organization members", func(t *testing.T) {
		identity := registerIdentity(t, deps, "Owner One")

		resp, body := getMembers(t, deps, identity.Token, identity.OrgID)
		assertStatus(t, resp, http.StatusOK, body)

		var envelope responseEnvelope[[]memberResponse]
		decodeJSON(t, body, &envelope)
		if len(envelope.Data) != 1 {
			t.Fatalf("expected 1 member, got %d in %s", len(envelope.Data), body)
		}

		got := envelope.Data[0]
		if got.UserID != identity.UserID || got.Name != identity.Name || got.Email != identity.Email || got.Role != "admin" {
			t.Fatalf("unexpected member response: %#v, want user=%s name=%q email=%q role=admin", got, identity.UserID, identity.Name, identity.Email)
		}
	})

	t.Run("isolates members by active organization", func(t *testing.T) {
		orgA := registerIdentity(t, deps, "Owner A")
		orgB := registerIdentity(t, deps, "Owner B")

		resp, body := getMembers(t, deps, orgB.Token, orgB.OrgID)
		assertStatus(t, resp, http.StatusOK, body)

		var envelope responseEnvelope[[]memberResponse]
		decodeJSON(t, body, &envelope)
		if len(envelope.Data) != 1 {
			t.Fatalf("expected 1 member for org B, got %d in %s", len(envelope.Data), body)
		}
		got := envelope.Data[0]
		if got.UserID != orgB.UserID || got.Email != orgB.Email {
			t.Fatalf("expected org B member, got %#v", got)
		}
		if got.UserID == orgA.UserID || got.Email == orgA.Email {
			t.Fatalf("org B response leaked org A member: %#v", got)
		}

		resp, body = getMembers(t, deps, orgB.Token, orgA.OrgID)
		assertStatus(t, resp, http.StatusForbidden, body)
	})

	t.Run("admin adds existing member, updates role, and removes member", func(t *testing.T) {
		admin := registerIdentity(t, deps, "Member Admin")
		existing := registerIdentity(t, deps, "Existing Member")

		resp, body := postMember(t, deps, admin.Token, admin.OrgID, map[string]string{
			"email": existing.Email,
			"role":  "risk_analyst",
		})
		assertStatus(t, resp, http.StatusCreated, body)

		var created responseEnvelope[memberResponse]
		decodeJSON(t, body, &created)
		if created.Data.UserID != existing.UserID || created.Data.Role != "risk_analyst" {
			t.Fatalf("unexpected added member: %#v", created.Data)
		}

		resp, body = patchMemberRole(t, deps, admin.Token, admin.OrgID, existing.UserID, "auditor")
		assertStatus(t, resp, http.StatusOK, body)

		var updated responseEnvelope[memberResponse]
		decodeJSON(t, body, &updated)
		if updated.Data.UserID != existing.UserID || updated.Data.Role != "auditor" {
			t.Fatalf("unexpected updated member: %#v", updated.Data)
		}

		resp, body = deleteMember(t, deps, admin.Token, admin.OrgID, existing.UserID)
		assertStatus(t, resp, http.StatusNoContent, body)

		resp, body = getMembers(t, deps, admin.Token, admin.OrgID)
		assertStatus(t, resp, http.StatusOK, body)

		var members responseEnvelope[[]memberResponse]
		decodeJSON(t, body, &members)
		if findMember(members.Data, existing.UserID) != nil {
			t.Fatalf("removed member still present in response: %s", body)
		}
	})

	t.Run("admin provisions a new member", func(t *testing.T) {
		admin := registerIdentity(t, deps, "Provision Admin")
		email := randomEmail()

		resp, body := postMember(t, deps, admin.Token, admin.OrgID, map[string]string{
			"email":    email,
			"name":     "Provisioned Analyst",
			"password": testPassword,
			"role":     "risk_analyst",
		})
		assertStatus(t, resp, http.StatusCreated, body)

		var created responseEnvelope[memberResponse]
		decodeJSON(t, body, &created)
		if created.Data.Email != email || created.Data.Name != "Provisioned Analyst" || created.Data.Role != "risk_analyst" {
			t.Fatalf("unexpected provisioned member: %#v", created.Data)
		}

		resp, body = postJSON(t, deps.baseURL+"/api/v1/auth/login", map[string]string{
			"email":    email,
			"password": testPassword,
		})
		assertStatus(t, resp, http.StatusOK, body)
	})

	t.Run("non-admin cannot mutate members", func(t *testing.T) {
		admin := registerIdentity(t, deps, "RBAC Admin")
		analyst := registerIdentity(t, deps, "RBAC Analyst")

		resp, body := postMember(t, deps, admin.Token, admin.OrgID, map[string]string{
			"email": analyst.Email,
			"role":  "risk_analyst",
		})
		assertStatus(t, resp, http.StatusCreated, body)

		resp, body = postMember(t, deps, analyst.Token, admin.OrgID, map[string]string{
			"email": randomEmail(),
			"role":  "auditor",
		})
		assertStatus(t, resp, http.StatusForbidden, body)

		resp, body = patchMemberRole(t, deps, analyst.Token, admin.OrgID, admin.UserID, "auditor")
		assertStatus(t, resp, http.StatusForbidden, body)

		resp, body = deleteMember(t, deps, analyst.Token, admin.OrgID, admin.UserID)
		assertStatus(t, resp, http.StatusForbidden, body)
	})

	t.Run("last admin cannot be removed or demoted", func(t *testing.T) {
		admin := registerIdentity(t, deps, "Last Admin")

		resp, body := patchMemberRole(t, deps, admin.Token, admin.OrgID, admin.UserID, "auditor")
		assertStatus(t, resp, http.StatusUnprocessableEntity, body)

		resp, body = deleteMember(t, deps, admin.Token, admin.OrgID, admin.UserID)
		assertStatus(t, resp, http.StatusUnprocessableEntity, body)
	})

	t.Run("concurrent admin demotions preserve the last admin", func(t *testing.T) {
		adminA := registerIdentity(t, deps, "Race Admin A")
		adminB := registerIdentity(t, deps, "Race Admin B")

		resp, body := postMember(t, deps, adminA.Token, adminA.OrgID, map[string]string{
			"email": adminB.Email,
			"role":  "admin",
		})
		assertStatus(t, resp, http.StatusCreated, body)

		start := make(chan struct{})
		results := make(chan int, 2)
		for _, userID := range []string{adminA.UserID, adminB.UserID} {
			go func(userID string) {
				<-start
				resp, _ := patchMemberRole(t, deps, adminA.Token, adminA.OrgID, userID, "auditor")
				results <- resp.StatusCode
			}(userID)
		}
		close(start)

		statuses := []int{<-results, <-results}
		successes, rejected := 0, 0
		for _, status := range statuses {
			switch status {
			case http.StatusOK:
				successes++
			case http.StatusUnprocessableEntity:
				rejected++
			default:
				t.Fatalf("concurrent demotion status = %d, want 200 or 422", status)
			}
		}
		if successes != 1 || rejected != 1 {
			t.Fatalf("concurrent demotions successes=%d rejected=%d, want one each", successes, rejected)
		}

		adminCount := 0
		if err := deps.pool.QueryRow(context.Background(), `SELECT count(*) FROM organization_members WHERE organization_id = $1 AND role = 'admin'`, adminA.OrgID).Scan(&adminCount); err != nil {
			t.Fatal(err)
		}
		if adminCount != 1 {
			t.Fatalf("admin count after concurrent demotions = %d, want 1", adminCount)
		}
	})
}

func TestMemberAuditIsAtomicIntegration(t *testing.T) {
	deps := newTestServer(t)
	admin := registerIdentity(t, deps, "Audit Admin")
	target := registerIdentity(t, deps, "Audit Target")

	resp, body := postMember(t, deps, admin.Token, admin.OrgID, map[string]string{
		"email": target.Email, "role": "risk_analyst",
	})
	assertStatus(t, resp, http.StatusCreated, body)
	resp, body = patchMemberRole(t, deps, admin.Token, admin.OrgID, target.UserID, "auditor")
	assertStatus(t, resp, http.StatusOK, body)
	resp, body = deleteMember(t, deps, admin.Token, admin.OrgID, target.UserID)
	assertStatus(t, resp, http.StatusNoContent, body)

	rows, err := deps.pool.Query(context.Background(), `SELECT action,user_id,old_value::text,new_value::text
		FROM audit_logs WHERE organization_id=$1 AND entity_type='organization_member' AND entity_id=$2
		ORDER BY created_at,id`, admin.OrgID, target.UserID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	type event struct {
		action             string
		actor              uuid.UUID
		oldValue, newValue *string
	}
	events := []event{}
	for rows.Next() {
		var got event
		if err := rows.Scan(&got.action, &got.actor, &got.oldValue, &got.newValue); err != nil {
			t.Fatal(err)
		}
		events = append(events, got)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	if len(events) != 3 {
		t.Fatalf("member audit events=%d, want 3", len(events))
	}
	for i, action := range []string{"member_created", "member_role_changed", "member_deleted"} {
		if events[i].action != action || events[i].actor.String() != admin.UserID {
			t.Fatalf("event[%d]=%+v", i, events[i])
		}
	}

	// Hold the ledger table so the business insert can succeed but its audit
	// insert blocks. Once blocked, cancel and require membership rollback.
	lockTx, err := deps.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer lockTx.Rollback(context.Background())
	if _, err := lockTx.Exec(context.Background(), `LOCK TABLE audit_logs IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(organizations.WithActorID(context.Background(), uuid.MustParse(admin.UserID)))
	defer cancel()
	result := make(chan error, 1)
	go func() {
		result <- organizations.NewMembersRepository(deps.pool).AddMember(ctx, uuid.MustParse(admin.OrgID), uuid.MustParse(target.UserID), "risk_analyst")
	}()
	deadline := time.After(3 * time.Second)
	for {
		var waiting bool
		if err := deps.pool.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM pg_locks
			WHERE relation='audit_logs'::regclass AND NOT granted)`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break // The mutation reached the blocked audit INSERT.
		}
		select {
		case err := <-result:
			t.Fatalf("membership returned before audit insert was blocked: %v", err)
		case <-deadline:
			t.Fatal("membership did not reach the blocked audit insert")
		case <-time.After(10 * time.Millisecond):
		}
	}
	cancel()
	err = <-result
	if err == nil {
		t.Fatal("membership committed despite unavailable audit table")
	}
	if err := lockTx.Rollback(context.Background()); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := deps.pool.QueryRow(context.Background(), `SELECT count(*) FROM organization_members WHERE organization_id=$1 AND user_id=$2`, admin.OrgID, target.UserID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("membership persisted without audit: count=%d", count)
	}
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
	organizationsHandler := organizations.NewHandler(membersRepo, usersSvc, pool)

	cfg := &config.Config{AppPort: 0}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	httpServer := server.New(cfg, pool, "test", logger, func(r chi.Router) {
		auth.Mount(r, authSvc, middleware.RequireJWT(issuer))
		organizations.Mount(
			r,
			organizationsHandler,
			middleware.RequireJWT(issuer),
			middleware.RequireOrganization(membersRepo),
			middleware.RequireAction(auth.ActionRiskRead), middleware.RequireAction(auth.ActionOrgMembersRead),
			middleware.RequireAction(auth.ActionOrgMembersManage),
		)
	})
	ts := httptest.NewServer(httpServer.Handler)

	t.Cleanup(func() {
		cleanupAll(t, pool)
		ts.Close()
		pool.Close()
	})

	return &testDeps{baseURL: ts.URL, pool: pool}
}

func registerIdentity(t *testing.T, deps *testDeps, name string) registeredIdentity {
	t.Helper()

	email := randomEmail()
	resp, body := postJSON(t, deps.baseURL+"/api/v1/auth/register", map[string]string{
		"name":              name,
		"email":             email,
		"password":          testPassword,
		"organization_name": "itest-" + uuid.NewString(),
	})
	assertStatus(t, resp, http.StatusCreated, body)

	var registered responseEnvelope[registerResponse]
	decodeJSON(t, body, &registered)

	resp, body = postJSON(t, deps.baseURL+"/api/v1/auth/login", map[string]string{
		"email":    email,
		"password": testPassword,
	})
	assertStatus(t, resp, http.StatusOK, body)

	var loggedIn responseEnvelope[loginResponse]
	decodeJSON(t, body, &loggedIn)
	if loggedIn.Data.AccessToken == "" {
		t.Fatalf("expected access token, got %s", body)
	}

	return registeredIdentity{
		UserID: registered.Data.UserID,
		OrgID:  registered.Data.OrganizationID,
		Name:   name,
		Email:  email,
		Token:  loggedIn.Data.AccessToken,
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
	return resp, readBody(t, resp)
}

func getMembers(t *testing.T, deps *testDeps, token, orgID string) (*http.Response, []byte) {
	t.Helper()

	req, err := http.NewRequest(http.MethodGet, deps.baseURL+"/api/v1/organization/members", nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Organization-ID", orgID)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get organization members: %v", err)
	}
	defer resp.Body.Close()
	return resp, readBody(t, resp)
}

func postMember(t *testing.T, deps *testDeps, token, orgID string, body any) (*http.Response, []byte) {
	t.Helper()
	return memberJSON(t, http.MethodPost, deps, token, orgID, "/api/v1/organization/members", body)
}

func patchMemberRole(t *testing.T, deps *testDeps, token, orgID, userID, role string) (*http.Response, []byte) {
	t.Helper()
	return memberJSON(t, http.MethodPatch, deps, token, orgID, "/api/v1/organization/members/"+userID, map[string]string{
		"role": role,
	})
}

func deleteMember(t *testing.T, deps *testDeps, token, orgID, userID string) (*http.Response, []byte) {
	t.Helper()
	return memberJSON(t, http.MethodDelete, deps, token, orgID, "/api/v1/organization/members/"+userID, nil)
}

func memberJSON(t *testing.T, method string, deps *testDeps, token, orgID, path string, body any) (*http.Response, []byte) {
	t.Helper()

	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}
		reader = bytes.NewReader(payload)
	}

	req, err := http.NewRequest(method, deps.baseURL+path, reader)
	if err != nil {
		t.Fatalf("build member request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Organization-ID", orgID)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	return resp, readBody(t, resp)
}

func readBody(t *testing.T, resp *http.Response) []byte {
	t.Helper()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return body
}

func cleanupAll(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()

	ctx := context.Background()
	if _, err := pool.Exec(ctx, `DELETE FROM users WHERE email LIKE 'itest-%@example.com'`); err != nil {
		t.Fatalf("cleanup users: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM organizations WHERE slug LIKE 'itest-%'`); err != nil {
		t.Fatalf("cleanup organizations: %v", err)
	}
}

func randomEmail() string {
	return fmt.Sprintf("itest-%s@example.com", uuid.NewString())
}

func findMember(members []memberResponse, userID string) *memberResponse {
	for index := range members {
		if members[index].UserID == userID {
			return &members[index]
		}
	}
	return nil
}

func assertStatus(t *testing.T, resp *http.Response, want int, body []byte) {
	t.Helper()
	if resp.StatusCode != want {
		t.Fatalf("expected status %d, got %d: %s", want, resp.StatusCode, body)
	}
}

func decodeJSON(t *testing.T, body []byte, dest any) {
	t.Helper()
	if err := json.Unmarshal(body, dest); err != nil {
		t.Fatalf("decode response %s: %v", body, err)
	}
}
