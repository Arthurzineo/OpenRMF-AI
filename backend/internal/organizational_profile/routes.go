package organizational_profile

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/middleware"
)

func Mount(r chi.Router, h *Handler, jwt func(http.Handler) http.Handler, orgMw func(http.Handler) http.Handler) {
	r.Route("/profile", func(r chi.Router) {
		r.Use(jwt, orgMw)
		r.With(middleware.RequireAction(auth.ActionProfileRead)).Get("/current", h.HandleCurrent)
		r.With(middleware.RequireAction(auth.ActionProfileRead)).Get("/target", h.HandleTarget)
		r.With(middleware.RequireAction(auth.ActionProfileRead)).Get("/gaps", h.HandleGaps)
		r.With(middleware.RequireAction(auth.ActionProfileRead)).Get("/summary", h.HandleSummary)
		r.With(middleware.RequireAction(auth.ActionProfileRead)).Get("/items", h.List)
		r.With(middleware.RequireAction(auth.ActionProfileRead)).Get("/items/{id}", h.Get)
		r.With(middleware.RequireAction(auth.ActionProfileEdit)).Post("/items", h.Create)
		r.With(middleware.RequireAction(auth.ActionProfileEdit)).Put("/items/{id}", h.Update)
		r.With(middleware.RequireAction(auth.ActionProfileEdit)).Post("/items/{id}/clear-plan", h.ClearPlan)
		r.With(middleware.RequireAction(auth.ActionProfileEdit)).Delete("/items/{id}", h.Delete)
	})
}
