package map_assessments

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
	r.Route("/projects/{projectID}/map", func(r chi.Router) {
		r.Use(jwt, orgMw)
		r.With(requireAction(auth.ActionProjectRead)).Get("/", h.GetActiveForProject)
		r.With(requireAction(auth.ActionProjectEditOwn)).Post("/", h.CreateForProject)
	})

	r.Route("/map-assessments/{id}", func(r chi.Router) {
		r.Use(jwt, orgMw)
		r.With(requireAction(auth.ActionProjectRead)).Get("/", h.Get)
		r.With(requireAction(auth.ActionProjectEditOwn)).Put("/", h.Update)
		r.With(requireAction(auth.ActionProjectEditOwn)).Delete("/", h.Delete)
		r.With(requireAction(auth.ActionRiskCreate)).Post("/generate-risk", h.HandleGenerateRisk)
	})
}
