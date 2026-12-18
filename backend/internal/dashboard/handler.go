package dashboard

import (
	"encoding/json"
	"net/http"

	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/server"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Summary(w http.ResponseWriter, r *http.Request) {
	orgID, ok := auth.OrgIDFrom(r.Context())
	if !ok {
		server.WriteUnauthorized(w, "organization is required")
		return
	}

	summary, err := h.service.Summary(r.Context(), orgID)
	if err != nil {
		server.WriteInternal(w)
		return
	}

	role, _ := auth.RoleFrom(r.Context())
	if !auth.CanDo(auth.Role(role), auth.ActionAuditRead) {
		summary.RecentActivity = []RecentActivity{}
	}
	writeRawJSON(w, http.StatusOK, summary)
}

func writeRawJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
