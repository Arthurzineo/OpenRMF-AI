package audit

import (
	"net/http"

	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/server"
)

const (
	defaultPage     = 1
	defaultPageSize = 20
	maxPageSize     = 100
	dateLayout      = "2006-01-02"

	defaultAuditSort = "created_at"
	defaultListOrder = "desc"
)

var auditSortColumns = map[string]string{
	"created_at":  "created_at",
	"action":      "action",
	"entity_type": "entity_type",
}

var listOrders = map[string]string{
	"asc":  "ASC",
	"desc": "DESC",
}

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	orgID, ok := auth.OrgIDFrom(r.Context())
	if !ok {
		server.WriteUnauthorized(w, "organization is required")
		return
	}

	items, total, filters, fields, err := h.service.List(r.Context(), orgID, r.URL.Query())
	if err != nil {
		if fields != nil {
			server.WriteValidationError(w, "invalid query parameters", fields)
			return
		}
		server.WriteInternal(w)
		return
	}

	response := make([]Response, 0, len(items))
	for i := range items {
		response = append(response, ToResponse(&items[i]))
	}

	meta := server.NewPaginationMeta(filters.Page, filters.PageSize, total)
	server.WriteJSON(w, http.StatusOK, response, meta)
}
