package middleware

import (
	"net/http"

	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/server"
)

func RequireAction(action auth.Action) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role, ok := auth.RoleFrom(r.Context())
			if !ok {
				server.WriteUnauthorized(w, "role is required")
				return
			}

			if !auth.CanDo(auth.Role(role), action) {
				server.WriteForbidden(w, "action forbidden")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
