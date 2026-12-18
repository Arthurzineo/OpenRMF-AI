package management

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
		r.With(requireAction(auth.ActionManagementRead)).Get("/management/kanban", h.Kanban)
	})

	r.Route("/management/actions", func(r chi.Router) {
		r.Use(jwt, orgMw)
		r.With(requireAction(auth.ActionManagementRead)).Get("/", h.List)
		r.With(requireAction(auth.ActionManagementEdit)).Post("/", h.Create)
		r.With(requireAction(auth.ActionManagementRead)).Get("/{id}", h.Get)
		r.With(requireAction(auth.ActionManagementEdit)).Put("/{id}", h.Update)
		r.With(requireAction(auth.ActionManagementEdit)).Delete("/{id}", h.Delete)
	})
}

func MountRiskScoped(
	r chi.Router,
	h *Handler,
	jwt func(http.Handler) http.Handler,
	orgMw func(http.Handler) http.Handler,
	requireAction func(auth.Action) func(http.Handler) http.Handler,
) {
	r.Route("/risks/{risk_id}/actions", func(r chi.Router) {
		r.Use(jwt, orgMw)
		r.With(requireAction(auth.ActionManagementRead)).Get("/", h.ListByRisk)
	})
}

func MountProfileItemScoped(
	r chi.Router,
	h *Handler,
	jwt func(http.Handler) http.Handler,
	orgMw func(http.Handler) http.Handler,
	requireAction func(auth.Action) func(http.Handler) http.Handler,
) {
	r.Route("/profile/items/{profile_item_id}/actions", func(r chi.Router) {
		r.Use(jwt, orgMw)
		r.With(requireAction(auth.ActionManagementRead)).Get("/", h.ListByProfileItem)
	})
}
