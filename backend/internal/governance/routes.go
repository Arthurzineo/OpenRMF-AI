package governance

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/middleware"
)

func Mount(r chi.Router, h *Handler, jwt func(http.Handler) http.Handler, orgMw func(http.Handler) http.Handler) {
	r.Route("/governance", func(r chi.Router) {
		r.Use(jwt, orgMw)
		r.With(middleware.RequireAction(auth.ActionGovernanceRead)).Get("/items", h.List)
		r.With(middleware.RequireAction(auth.ActionGovernanceRead)).Get("/items/{id}", h.Get)
		r.With(middleware.RequireAction(auth.ActionGovernanceEdit)).Post("/items", h.Create)
		r.With(middleware.RequireAction(auth.ActionGovernanceEdit)).Put("/items/{id}", h.Update)
		r.With(middleware.RequireAction(auth.ActionGovernanceEdit)).Delete("/items/{id}", h.Delete)
	})
}
