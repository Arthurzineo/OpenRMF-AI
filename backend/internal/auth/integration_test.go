//go:build integration

package auth_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/config"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/middleware"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizations"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/server"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/users"
)

type registerData struct {
	UserID         string `json:"user_id"`
	OrganizationID string `json:"organization_id"`
}

type loginData struct {
	AccessToken   string `json:"access_token"`
	Organizations []struct {
		Role string `json:"role"`
	} `json:"organizations"`
}

type responseEnvelope[T any] struct {
	Data T `json:"data"`
}

type errorResponse struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func TestAuthIntegration(t *testing.T) {
	deps := newTestServer(t)

	t.Run("Register", func(t *testing.T) {
		t.Run("happy path: 201, body has user_id + organization_id; admin membership exists in DB", func(t *testing.T) {
			email := randomEmail()
			resp, body := register(t, deps, email, "itest-register-happy")
			assertStatus(t, resp, http.StatusCreated, body)

			var envelope responseEnvelope[registerData]
			decodeJSON(t, body, &envelope)
			if envelope.Data.UserID == "" || envelope.Data.OrganizationID == "" {
				t.Fatalf("expected user_id and organization_id in response, got %s", body)
			}

			var role string
			err := deps.pool.QueryRow(context.Background(), `
				SELECT role
				FROM organization_members
				WHERE user_id = $1 AND organization_id = $2`,
				envelope.Data.UserID,
				envelope.Data.OrganizationID,
			).Scan(&role)
			if err != nil {
				t.Fatalf("query membership: %v", err)
			}
			if role != "admin" {
				t.Fatalf("expected admin membership, got %q", role)
			}

			gotCounts := countProfileItemsByFunction(t, deps, envelope.Data.OrganizationID)
			wantCounts := map[string]int{"govern": 19, "map": 18, "measure": 22, "manage": 13}
			for function, want := range wantCounts {
				if gotCounts[function] != want {
					t.Fatalf("profile item count for %s = %d, want %d (all counts: %#v)", function, gotCounts[function], want, gotCounts)
				}
			}
		})

		t.Run("duplicate email: 409 CONFLICT", func(t *testing.T) {
			email := randomEmail()
			resp, body := register(t, deps, email, "itest-register-duplicate")
			assertStatus(t, resp, http.StatusCreated, body)

			resp, body = register(t, deps, email, "itest-register-duplicate-2")
			assertStatus(t, resp, http.StatusConflict, body)
			assertError(t, body, "CONFLICT", "registration could not be completed")
		})

		t.Run("short password: 422 VALIDATION_ERROR", func(t *testing.T) {
			resp, body := postJSON(t, deps.baseURL+"/api/v1/auth/register", map[string]string{
				"name":              "Integration User",
				"email":             randomEmail(),
				"password":          "short1",
				"organization_name": "itest-short-password",
			})
			assertStatus(t, resp, http.StatusUnprocessableEntity, body)
			assertError(t, body, "VALIDATION_ERROR", "invalid request body")
		})

		t.Run("empty name: 422", func(t *testing.T) {
			resp, body := postJSON(t, deps.baseURL+"/api/v1/auth/register", map[string]string{
				"name":              "",
				"email":             randomEmail(),
				"password":          testPassword,
				"organization_name": "itest-empty-name",
			})
			assertStatus(t, resp, http.StatusUnprocessableEntity, body)
			assertError(t, body, "VALIDATION_ERROR", "invalid request body")
		})

		t.Run("empty organization_name: 422", func(t *testing.T) {
			resp, body := postJSON(t, deps.baseURL+"/api/v1/auth/register", map[string]string{
				"name":              "Integration User",
				"email":             randomEmail(),
				"password":          testPassword,
				"organization_name": "",
			})
			assertStatus(t, resp, http.StatusUnprocessableEntity, body)
			assertError(t, body, "VALIDATION_ERROR", "invalid request body")
		})

		t.Run("unknown JSON field: 400", func(t *testing.T) {
			resp, body := postJSON(t, deps.baseURL+"/api/v1/auth/register", map[string]any{
				"name":              "Integration User",
				"email":             randomEmail(),
				"password":          testPassword,
				"organization_name": "itest-unknown-field",
				"unexpected":        true,
			})
			assertStatus(t, resp, http.StatusBadRequest, body)
			assertError(t, body, "VALIDATION_ERROR", "invalid request body")
		})
	})

	t.Run("Login", func(t *testing.T) {
		t.Run("happy: 200, token non-empty, organizations[0].role='admin'", func(t *testing.T) {
			identity := insertOrgAndUser(t, deps)

			resp, body := login(t, deps, identity.Email, testPassword)
			assertStatus(t, resp, http.StatusOK, body)

			var envelope responseEnvelope[loginData]
			decodeJSON(t, body, &envelope)
			if envelope.Data.AccessToken == "" {
				t.Fatalf("expected access token, got %s", body)
			}
			if len(envelope.Data.Organizations) == 0 || envelope.Data.Organizations[0].Role != "admin" {
				t.Fatalf("expected first organization role admin, got %s", body)
			}
		})

		t.Run("wrong password: 401 with message 'invalid credentials'", func(t *testing.T) {
			identity := insertOrgAndUser(t, deps)

			resp, body := login(t, deps, identity.Email, "wrong-password")
			assertStatus(t, resp, http.StatusUnauthorized, body)
			assertError(t, body, "UNAUTHORIZED", "invalid credentials")
		})

		t.Run("unknown email: 401 with SAME body shape and message as wrong password", func(t *testing.T) {
			identity := insertOrgAndUser(t, deps)
			_, wrongBody := login(t, deps, identity.Email, "wrong-password")

			resp, unknownBody := login(t, deps, randomEmail(), testPassword)
			assertStatus(t, resp, http.StatusUnauthorized, unknownBody)
			if string(unknownBody) != string(wrongBody) {
				t.Fatalf("expected unknown email response to match wrong password response\nwrong:   %s\nunknown: %s", wrongBody, unknownBody)
			}
		})

		t.Run("inactive user: deactivate via direct UPDATE, then login -> 401 same message", func(t *testing.T) {
			identity := insertOrgAndUser(t, deps)
			_, wrongBody := login(t, deps, identity.Email, "wrong-password")

			deactivateUser(t, deps, identity.UserID)
			resp, inactiveBody := login(t, deps, identity.Email, testPassword)
			assertStatus(t, resp, http.StatusUnauthorized, inactiveBody)
			if string(inactiveBody) != string(wrongBody) {
				t.Fatalf("expected inactive response to match wrong password response\nwrong:   %s\ninactive:%s", wrongBody, inactiveBody)
			}
		})
	})

	t.Run("JWT middleware", func(t *testing.T) {
		t.Run("valid token: 200", func(t *testing.T) {
			identity := insertOrgAndUser(t, deps)
			token := loginToken(t, deps, identity.Email)

			resp, body := getWithHeaders(t, deps.baseURL+"/api/v1/auth/me", map[string]string{
				"Authorization": "Bearer " + token,
			})
			assertStatus(t, resp, http.StatusOK, body)
		})

		t.Run("missing Authorization: 401 UNAUTHORIZED", func(t *testing.T) {
			resp, body := getWithHeaders(t, deps.baseURL+"/api/v1/auth/me", nil)
			assertStatus(t, resp, http.StatusUnauthorized, body)
			assertError(t, body, "UNAUTHORIZED", "invalid or missing token")
		})

		t.Run("malformed token: 401 UNAUTHORIZED", func(t *testing.T) {
			resp, body := getWithHeaders(t, deps.baseURL+"/api/v1/auth/me", map[string]string{
				"Authorization": "Bearer not-a-token",
			})
			assertStatus(t, resp, http.StatusUnauthorized, body)
			assertError(t, body, "UNAUTHORIZED", "invalid or missing token")
		})

		t.Run("expired token: 401 TOKEN_EXPIRED", func(t *testing.T) {
			identity := insertOrgAndUser(t, deps)
			expiredIssuer := auth.NewIssuer([]byte(testSecret), -time.Minute)
			token, err := expiredIssuer.Sign(identity.UserID)
			if err != nil {
				t.Fatalf("sign expired token: %v", err)
			}

			resp, body := getWithHeaders(t, deps.baseURL+"/api/v1/auth/me", map[string]string{
				"Authorization": "Bearer " + token,
			})
			assertStatus(t, resp, http.StatusUnauthorized, body)
			assertError(t, body, "TOKEN_EXPIRED", "token expired")
		})
	})

	t.Run("Organization middleware", func(t *testing.T) {
		t.Run("org A user, header = org A id: 200", func(t *testing.T) {
			identity := insertOrgAndUser(t, deps)
			token := loginToken(t, deps, identity.Email)

			resp, body := getWithHeaders(t, deps.baseURL+"/api/v1/test/org-protected", map[string]string{
				"Authorization":     "Bearer " + token,
				"X-Organization-ID": identity.OrgID.String(),
			})
			assertStatus(t, resp, http.StatusOK, body)
		})

		t.Run("missing X-Organization-ID header: 400 VALIDATION_ERROR", func(t *testing.T) {
			identity := insertOrgAndUser(t, deps)
			token := loginToken(t, deps, identity.Email)

			resp, body := getWithHeaders(t, deps.baseURL+"/api/v1/test/org-protected", map[string]string{
				"Authorization": "Bearer " + token,
			})
			assertStatus(t, resp, http.StatusBadRequest, body)
			assertError(t, body, "VALIDATION_ERROR", "organization id is required")
		})

		t.Run("bad UUID: 400 VALIDATION_ERROR", func(t *testing.T) {
			identity := insertOrgAndUser(t, deps)
			token := loginToken(t, deps, identity.Email)

			resp, body := getWithHeaders(t, deps.baseURL+"/api/v1/test/org-protected", map[string]string{
				"Authorization":     "Bearer " + token,
				"X-Organization-ID": "not-a-uuid",
			})
			assertStatus(t, resp, http.StatusBadRequest, body)
			assertError(t, body, "VALIDATION_ERROR", "organization id must be a valid UUID")
		})

		t.Run("org A user, header = org B id (different org from a SECOND register): 403 FORBIDDEN", func(t *testing.T) {
			orgA := insertOrgAndUser(t, deps)
			orgB := insertOrgAndUser(t, deps)
			token := loginToken(t, deps, orgA.Email)

			resp, body := getWithHeaders(t, deps.baseURL+"/api/v1/test/org-protected", map[string]string{
				"Authorization":     "Bearer " + token,
				"X-Organization-ID": orgB.OrgID.String(),
			})
			assertStatus(t, resp, http.StatusForbidden, body)
			assertError(t, body, "FORBIDDEN", "organization access denied")
		})
	})

	t.Run("RBAC", func(t *testing.T) {
		t.Run("admin user tries action that admin has: 200", func(t *testing.T) {
			identity := insertOrgAndUser(t, deps)
			token := loginToken(t, deps, identity.Email)

			resp, body := getWithHeaders(t, deps.baseURL+"/api/v1/test/rbac-risk-create", map[string]string{
				"Authorization":     "Bearer " + token,
				"X-Organization-ID": identity.OrgID.String(),
			})
			assertStatus(t, resp, http.StatusOK, body)
		})

		t.Run("admin demoted to auditor tries a W action like 'risk.create': 403 FORBIDDEN", func(t *testing.T) {
			identity := insertOrgAndUser(t, deps)
			demoteToAuditor(t, deps, identity.OrgID, identity.UserID)
			token := loginToken(t, deps, identity.Email)

			resp, body := getWithHeaders(t, deps.baseURL+"/api/v1/test/rbac-risk-create", map[string]string{
				"Authorization":     "Bearer " + token,
				"X-Organization-ID": identity.OrgID.String(),
			})
			assertStatus(t, resp, http.StatusForbidden, body)
			assertError(t, body, "FORBIDDEN", "action forbidden")
		})
	})

	t.Run("Atomicity", func(t *testing.T) {
		t.Run("failed organization create rolls back inserted user", func(t *testing.T) {
			baseURL := newAtomicityServer(t, deps)
			email := randomEmail()

			resp, body := postJSON(t, baseURL+"/api/v1/auth/register", map[string]string{
				"name":              "Integration User",
				"email":             email,
				"password":          testPassword,
				"organization_name": "itest-atomicity",
			})
			assertStatus(t, resp, http.StatusInternalServerError, body)
			assertError(t, body, "INTERNAL_ERROR", "internal server error")

			var count int
			if err := deps.pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM users WHERE email = $1`, email).Scan(&count); err != nil {
				t.Fatalf("count users: %v", err)
			}
			if count != 0 {
				t.Fatalf("expected no user row after rolled back register, found %d", count)
			}
		})
	})
}

type failingCreateOrgRepo struct {
	*organizations.Repository
}

func (r failingCreateOrgRepo) CreateInTx(context.Context, pgx.Tx, *string, *string, *string) (*organizations.Organization, error) {
	return nil, errors.New("forced organization create failure")
}

func newAtomicityServer(t *testing.T, deps *testDeps) string {
	t.Helper()

	usersRepo := users.NewRepository(deps.pool)
	usersSvc := users.NewService(usersRepo, bcryptMinCost)
	orgSvc := organizations.NewService(deps.orgRepo, deps.membersRepo, deps.pool)
	issuer := auth.NewIssuer([]byte(testSecret), time.Hour)
	authSvc := auth.NewService(usersSvc, orgSvc, failingCreateOrgRepo{Repository: deps.orgRepo}, deps.membersRepo, nil, deps.pool, issuer)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	httpServer := server.New(&config.Config{AppPort: 0}, deps.pool, "test", logger, func(r chi.Router) {
		auth.Mount(r, authSvc, middleware.RequireJWT(issuer))
	})
	ts := httptest.NewServer(httpServer.Handler)
	t.Cleanup(ts.Close)
	return ts.URL
}

const bcryptMinCost = 4

func register(t *testing.T, deps *testDeps, email, organizationName string) (*http.Response, []byte) {
	t.Helper()
	return postJSON(t, deps.baseURL+"/api/v1/auth/register", map[string]string{
		"name":              "Integration User",
		"email":             email,
		"password":          testPassword,
		"organization_name": organizationName,
	})
}

func login(t *testing.T, deps *testDeps, email, password string) (*http.Response, []byte) {
	t.Helper()
	return postJSON(t, deps.baseURL+"/api/v1/auth/login", map[string]string{
		"email":    email,
		"password": password,
	})
}

func loginToken(t *testing.T, deps *testDeps, email string) string {
	t.Helper()

	resp, body := login(t, deps, email, testPassword)
	assertStatus(t, resp, http.StatusOK, body)

	var envelope responseEnvelope[loginData]
	decodeJSON(t, body, &envelope)
	if envelope.Data.AccessToken == "" {
		t.Fatalf("expected access token, got %s", body)
	}
	return envelope.Data.AccessToken
}

func countProfileItemsByFunction(t *testing.T, deps *testDeps, organizationID string) map[string]int {
	t.Helper()

	rows, err := deps.pool.Query(context.Background(), `
		SELECT function, COUNT(*)
		FROM profile_items
		WHERE organization_id = $1
		GROUP BY function`, organizationID)
	if err != nil {
		t.Fatalf("query profile item counts: %v", err)
	}
	defer rows.Close()

	counts := map[string]int{"govern": 0, "map": 0, "measure": 0, "manage": 0}
	for rows.Next() {
		var function string
		var count int
		if err := rows.Scan(&function, &count); err != nil {
			t.Fatalf("scan profile item count: %v", err)
		}
		counts[function] = count
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate profile item counts: %v", err)
	}

	return counts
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
	decodeJSON(t, body, &got)
	if got.Error.Code != code || got.Error.Message != message {
		t.Fatalf("expected error %s %q, got %s %q in %s", code, message, got.Error.Code, got.Error.Message, body)
	}
}

func decodeJSON(t *testing.T, body []byte, dest any) {
	t.Helper()
	if err := json.Unmarshal(body, dest); err != nil {
		t.Fatalf("decode response %s: %v", body, err)
	}
}
