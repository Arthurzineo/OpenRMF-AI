package audit

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
)

func Mount(
	r chi.Router,
	h *Handler,
	jwt func(http.Handler) http.Handler,
	orgMw func(http.Handler) http.Handler,
	requireAction func(auth.Action) func(http.Handler) http.Handler,
) {
	r.Group(func(r chi.Router) {
		r.Use(jwt, orgMw)
		r.With(requireAction(auth.ActionAuditRead)).Get("/audit/logs", h.List)
	})
}
