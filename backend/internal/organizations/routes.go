package organizations

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func Mount(r chi.Router, h *Handler, jwt func(http.Handler) http.Handler, orgMw func(http.Handler) http.Handler, requireAssigneesRead func(http.Handler) http.Handler, requireMembersRead func(http.Handler) http.Handler, requireMembersManage func(http.Handler) http.Handler) {
	r.Route("/organization", func(r chi.Router) {
		r.Use(jwt, orgMw)
		r.With(requireAssigneesRead).Get("/assignees", h.ListAssignees)
		r.With(requireMembersRead).Get("/members", h.ListMembers)
		r.With(requireMembersManage).Post("/members", h.CreateMember)
		r.With(requireMembersManage).Patch("/members/{user_id}", h.UpdateMemberRole)
		r.With(requireMembersManage).Delete("/members/{user_id}", h.DeleteMember)
	})
}
