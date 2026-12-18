package middleware

import (
	"errors"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/server"
)

const invalidOrMissingToken = "invalid or missing token"

func RequireJWT(issuer *auth.Issuer) func(http.Handler) http.Handler {
	return RequireSession(issuer, nil)
}
func RequireSession(issuer *auth.Issuer, sessions *auth.Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := tokenFromCookieOrHeader(r)
			if token == "" || issuer == nil {
				server.WriteUnauthorized(w, invalidOrMissingToken)
				return
			}

			userID, version, err := issuer.ParseSession(token)
			if err != nil {
				if errors.Is(err, jwt.ErrTokenExpired) {
					server.WriteError(w, http.StatusUnauthorized, server.CodeTokenExpired, "token expired", nil)
					return
				}
				server.WriteUnauthorized(w, invalidOrMissingToken)
				return
			}

			if sessions != nil {
				active, err := sessions.SessionActive(r.Context(), userID, version)
				if err != nil {
					server.WriteInternal(w)
					return
				}
				if !active {
					server.WriteError(w, http.StatusUnauthorized, server.CodeTokenExpired, "session revoked", nil)
					return
				}
			}
			ctx := auth.WithUserID(r.Context(), userID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func tokenFromCookieOrHeader(r *http.Request) string {
	if cookie, err := r.Cookie(auth.AuthTokenCookieName); err == nil {
		if token := strings.TrimSpace(cookie.Value); token != "" {
			return token
		}
	}

	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, "Bearer ") {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
}
