package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
)

func TestRequireCSRFAllowsSafeMethods(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/projects", nil)

	testCSRFHandler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestRequireCSRFRejectsCookieMutationWithoutHeader(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/projects", nil)
	req.AddCookie(&http.Cookie{Name: auth.AuthTokenCookieName, Value: "jwt"})
	req.AddCookie(&http.Cookie{Name: auth.CSRFCookieName, Value: "csrf"})

	testCSRFHandler().ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
}

func TestRequireCSRFAllowsCookieMutationWithMatchingHeader(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/projects/project-1", nil)
	req.AddCookie(&http.Cookie{Name: auth.AuthTokenCookieName, Value: "jwt"})
	req.AddCookie(&http.Cookie{Name: auth.CSRFCookieName, Value: "csrf"})
	req.Header.Set(auth.CSRFHeaderName, "csrf")

	testCSRFHandler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestRequireCSRFAllowsBearerMutationWithoutCookie(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/projects/project-1", nil)
	req.Header.Set("Authorization", "Bearer api-token")

	testCSRFHandler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestRequireCSRFAllowsMutationWithoutSessionCookie(t *testing.T) {
	for _, path := range []string{"/api/v1/auth/login", "/api/v1/auth/register"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, nil)

		testCSRFHandler().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want %d", path, rec.Code, http.StatusOK)
		}
	}
}

func TestRequireCSRFRejectsSessionCookieMutationWithMissingOrInvalidToken(t *testing.T) {
	tests := []struct {
		name         string
		csrfCookie   string
		csrfHeader   string
		wantBodyText string
	}{
		{
			name:         "missing CSRF cookie and header",
			wantBodyText: "csrf token required",
		},
		{
			name:         "missing CSRF header",
			csrfCookie:   "csrf",
			wantBodyText: "csrf token invalid",
		},
		{
			name:         "mismatched CSRF header",
			csrfCookie:   "csrf",
			csrfHeader:   "other",
			wantBodyText: "csrf token invalid",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/projects", nil)
			req.AddCookie(&http.Cookie{Name: auth.AuthTokenCookieName, Value: "jwt"})
			if tt.csrfCookie != "" {
				req.AddCookie(&http.Cookie{Name: auth.CSRFCookieName, Value: tt.csrfCookie})
			}
			if tt.csrfHeader != "" {
				req.Header.Set(auth.CSRFHeaderName, tt.csrfHeader)
			}

			testCSRFHandler().ServeHTTP(rec, req)

			if rec.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
			}
			if !strings.Contains(rec.Body.String(), tt.wantBodyText) {
				t.Fatalf("body = %q, want to contain %q", rec.Body.String(), tt.wantBodyText)
			}
		})
	}
}

func TestRequireCSRFAllowsSessionCookieMutationWithMatchingHeader(t *testing.T) {
	for _, path := range []string{"/api/v1/projects", "/api/v1/auth/logout"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.AddCookie(&http.Cookie{Name: auth.AuthTokenCookieName, Value: "jwt"})
		req.AddCookie(&http.Cookie{Name: auth.CSRFCookieName, Value: "csrf"})
		req.Header.Set(auth.CSRFHeaderName, "csrf")

		testCSRFHandler().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want %d", path, rec.Code, http.StatusOK)
		}
	}
}

func testCSRFHandler() http.Handler {
	return RequireCSRF(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
}
