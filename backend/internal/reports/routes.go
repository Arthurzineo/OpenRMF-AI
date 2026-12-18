package reports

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
	r.Route("/reports", func(r chi.Router) {
		r.Use(jwt, orgMw)
		r.With(requireAction(auth.ActionReportRead)).Get("/", h.List)
		r.With(requireAction(auth.ActionReportGenerate)).Post("/generate", h.Generate)
		r.With(requireAction(auth.ActionReportRead)).Get("/{id}", h.Get)
		r.With(requireAction(auth.ActionReportExport)).Get("/{id}/export/json", h.ExportJSON)
		r.With(requireAction(auth.ActionReportExport)).Get("/{id}/export/markdown", h.ExportMarkdown)
		// PDF printing uses the authenticated Markdown preview in the browser.
	})
}
