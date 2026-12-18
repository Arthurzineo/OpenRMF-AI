package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/server"
)

func TestRequireActionRejectsMissingRole(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/probe", nil)

	testRBACHandler(auth.ActionProjectRead).ServeHTTP(rec, req)

	assertRBACError(t, rec, http.StatusUnauthorized, server.CodeUnauthorized)
}

func TestRequireActionRejectsForbiddenAction(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/probe", nil)
	req = req.WithContext(auth.WithRole(req.Context(), string(auth.RoleAuditor)))

	testRBACHandler(auth.ActionEvidenceUpload).ServeHTTP(rec, req)

	assertRBACError(t, rec, http.StatusForbidden, server.CodeForbidden)
}

func TestRequireActionAllowsPermittedAction(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/probe", nil)
	req = req.WithContext(auth.WithRole(req.Context(), string(auth.RoleAuditor)))

	testRBACHandler(auth.ActionAuditRead).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
}

func testRBACHandler(action auth.Action) http.Handler {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	return RequireAction(action)(next)
}

func assertRBACError(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode server.ErrorCode) {
	t.Helper()

	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, wantStatus, rec.Body.String())
	}

	var body struct {
		Error struct {
			Code server.ErrorCode `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("response is not valid JSON: %v", err)
	}
	if body.Error.Code != wantCode {
		t.Fatalf("error.code = %v, want %v", body.Error.Code, wantCode)
	}
}
