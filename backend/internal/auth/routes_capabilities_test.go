package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestRegistrationCanBeDisabledAtRouterBoundary(t *testing.T) {
	r := chi.NewRouter()
	Mount(r, nil, func(next http.Handler) http.Handler { return next }, MountOptions{DisableRegistration: true})
	get := httptest.NewRecorder()
	r.ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/auth/capabilities", nil))
	if get.Code != http.StatusOK || !strings.Contains(get.Body.String(), `"public_registration":false`) {
		t.Fatalf("capabilities: status=%d body=%s", get.Code, get.Body.String())
	}
	post := httptest.NewRecorder()
	r.ServeHTTP(post, httptest.NewRequest(http.MethodPost, "/auth/register", strings.NewReader(`{}`)))
	if post.Code != http.StatusNotFound {
		t.Fatalf("disabled public registration status=%d", post.Code)
	}
}
