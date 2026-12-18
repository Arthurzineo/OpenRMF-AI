package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizations"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/server"
)

type fakeMembershipLookup struct {
	role string
	err  error
}

func (f fakeMembershipLookup) LookupRole(ctx context.Context, orgID, userID uuid.UUID) (string, error) {
	return f.role, f.err
}

func TestRequireOrganizationRejectsMissingJWTContext(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/probe", nil)
	req.Header.Set(organizationHeader, uuid.NewString())

	testOrganizationHandler(fakeMembershipLookup{role: "admin"}).ServeHTTP(rec, req)

	assertOrganizationError(t, rec, http.StatusInternalServerError, server.CodeInternal, "internal server error")
}

func TestRequireOrganizationRejectsMissingHeader(t *testing.T) {
	rec := httptest.NewRecorder()
	req := requestWithUserID(uuid.New(), "")

	testOrganizationHandler(fakeMembershipLookup{role: "admin"}).ServeHTTP(rec, req)

	assertOrganizationError(t, rec, http.StatusBadRequest, server.CodeValidation, "organization id is required")
}

func TestRequireOrganizationRejectsBadUUID(t *testing.T) {
	rec := httptest.NewRecorder()
	req := requestWithUserID(uuid.New(), "not-a-uuid")

	testOrganizationHandler(fakeMembershipLookup{role: "admin"}).ServeHTTP(rec, req)

	assertOrganizationError(t, rec, http.StatusBadRequest, server.CodeValidation, "organization id must be a valid UUID")
}

func TestRequireOrganizationRejectsNonMember(t *testing.T) {
	rec := httptest.NewRecorder()
	req := requestWithUserID(uuid.New(), uuid.NewString())

	testOrganizationHandler(fakeMembershipLookup{err: organizations.ErrNotFound}).ServeHTTP(rec, req)

	assertOrganizationError(t, rec, http.StatusForbidden, server.CodeForbidden, "organization access denied")
}

func TestRequireOrganizationPassesOrganizationAndRoleInContext(t *testing.T) {
	rec := httptest.NewRecorder()
	userID := uuid.New()
	orgID := uuid.New()
	req := requestWithUserID(userID, orgID.String())

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotOrgID, ok := auth.OrgIDFrom(r.Context())
		if !ok {
			t.Fatal("organization_id missing from context")
		}
		if gotOrgID != orgID {
			t.Fatalf("organization_id = %v, want %v", gotOrgID, orgID)
		}
		gotRole, ok := auth.RoleFrom(r.Context())
		if !ok {
			t.Fatal("role missing from context")
		}
		if gotRole != "admin" {
			t.Fatalf("role = %q, want admin", gotRole)
		}
		w.WriteHeader(http.StatusOK)
	})

	RequireOrganization(fakeMembershipLookup{role: "admin"})(next).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
}

func requestWithUserID(userID uuid.UUID, orgHeader string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/probe", nil)
	if orgHeader != "" {
		req.Header.Set(organizationHeader, orgHeader)
	}
	return req.WithContext(auth.WithUserID(req.Context(), userID))
}

func testOrganizationHandler(lookup MembershipLookup) http.Handler {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	return RequireOrganization(lookup)(next)
}

func assertOrganizationError(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode server.ErrorCode, wantMessage string) {
	t.Helper()

	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, wantStatus, rec.Body.String())
	}

	var body struct {
		Error struct {
			Code    server.ErrorCode `json:"code"`
			Message string           `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("response is not valid JSON: %v", err)
	}
	if body.Error.Code != wantCode {
		t.Fatalf("error.code = %v, want %v", body.Error.Code, wantCode)
	}
	if body.Error.Message != wantMessage {
		t.Fatalf("error.message = %q, want %q", body.Error.Message, wantMessage)
	}
}
