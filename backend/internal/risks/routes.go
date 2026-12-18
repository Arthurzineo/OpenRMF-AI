package risks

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
	r.Route("/risks", func(r chi.Router) {
		r.Use(jwt, orgMw)
		r.With(requireAction(auth.ActionRiskRead)).Get("/", h.List)
		r.With(requireAction(auth.ActionRiskCreate)).Post("/", h.Create)
	})

	r.Route("/risks/{id}", func(r chi.Router) {
		r.Use(jwt, orgMw)
		r.With(requireAction(auth.ActionRiskRead)).Get("/", h.Get)
		r.With(requireAction(auth.ActionRiskEdit)).Put("/", h.Update)
		r.With(requireAction(auth.ActionRiskEdit)).Delete("/", h.Delete)
	})
}

func MountProjectScoped(
	r chi.Router,
	h *Handler,
	jwt func(http.Handler) http.Handler,
	orgMw func(http.Handler) http.Handler,
	requireAction func(auth.Action) func(http.Handler) http.Handler,
) {
	r.Route("/projects/{project_id}/risks", func(r chi.Router) {
		r.Use(jwt, orgMw)
		r.With(requireAction(auth.ActionRiskRead)).Get("/", h.ListByProject)
	})
}
