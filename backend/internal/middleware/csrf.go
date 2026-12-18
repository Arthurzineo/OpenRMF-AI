package middleware

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/server"
)

func RequireCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !requiresCSRF(r) {
			next.ServeHTTP(w, r)
			return
		}

		authCookie, authErr := r.Cookie(auth.AuthTokenCookieName)
		if authErr != nil || strings.TrimSpace(authCookie.Value) == "" {
			next.ServeHTTP(w, r)
			return
		}

		csrfCookie, err := r.Cookie(auth.CSRFCookieName)
		if err != nil {
			server.WriteForbidden(w, "csrf token required")
			return
		}

		cookieToken := strings.TrimSpace(csrfCookie.Value)
		headerToken := strings.TrimSpace(r.Header.Get(auth.CSRFHeaderName))
		if cookieToken == "" || headerToken == "" || subtle.ConstantTimeCompare([]byte(cookieToken), []byte(headerToken)) != 1 {
			server.WriteForbidden(w, "csrf token invalid")
			return
		}

		next.ServeHTTP(w, r)
	})
}

func requiresCSRF(r *http.Request) bool {
	if r.Method == http.MethodOptions {
		return false
	}

	switch r.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}
