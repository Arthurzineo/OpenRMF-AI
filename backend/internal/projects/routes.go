package projects

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/middleware"
)

func Mount(r chi.Router, h *Handler, jwt func(http.Handler) http.Handler, orgMw func(http.Handler) http.Handler) {
	if h == nil || h.suppliers == nil {
		panic("projects supplier service is required when mounting routes")
	}
	r.Route("/projects", func(r chi.Router) {
		r.Use(jwt, orgMw)
		r.With(middleware.RequireAction(auth.ActionProjectRead)).Get("/", h.List)
		r.With(middleware.RequireAction(auth.ActionProjectRead)).Get("/{id}/summary", h.HandleSummary)
		r.With(middleware.RequireAction(auth.ActionProjectRead)).Get("/{id}", h.Get)
		r.With(middleware.RequireAction(auth.ActionProjectCreate)).Post("/", h.Create)
		r.With(middleware.RequireAction(auth.ActionProjectEditOwn)).Put("/{id}", h.Update)
		r.With(middleware.RequireAction(auth.ActionGovernanceEdit)).Post("/{id}/retirement/approve", h.ApproveRetirement)
		r.With(middleware.RequireAction(auth.ActionGovernanceEdit)).Post("/{id}/retirement/execute", h.ExecuteRetirement)
		r.With(middleware.RequireAction(auth.ActionProjectEditOwn)).Delete("/{id}", h.Delete)
		r.With(middleware.RequireAction(auth.ActionProjectRead)).Get("/{id}/suppliers", h.ListSuppliers)
		r.With(middleware.RequireAction(auth.ActionProjectEditOwn)).Post("/{id}/suppliers", h.CreateSupplier)
		r.With(middleware.RequireAction(auth.ActionProjectEditOwn)).Put("/{id}/suppliers/{supplierID}", h.UpdateSupplier)
	})
}
