package evidences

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
	r.Route("/evidences", func(r chi.Router) {
		r.Use(jwt, orgMw)
		r.With(requireAction(auth.ActionEvidenceReview)).Post("/expire", h.RunExpiry)
		r.With(requireAction(auth.ActionEvidenceRead)).Get("/", h.List)
		r.With(requireAction(auth.ActionEvidenceRead)).Get("/related/{entity_type}/{entity_id}", h.ListByRelated)
		r.With(requireAction(auth.ActionEvidenceRead)).Get("/{id}", h.Get)
		r.With(requireAction(auth.ActionEvidenceRead)).Get("/{id}/download", h.Download)
		r.With(requireAction(auth.ActionEvidenceUpload)).Post("/", h.Create)
		r.With(requireAction(auth.ActionEvidenceReview)).Put("/{id}", h.Update)
		r.With(requireAction(auth.ActionEvidenceDelete)).Delete("/{id}", h.Delete)
	})
}
