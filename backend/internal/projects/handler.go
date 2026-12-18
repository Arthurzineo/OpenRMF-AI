package projects

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/server"
)

type Handler struct {
	service   *Service
	suppliers *SupplierService
}

func NewHandler(service *Service, suppliers *SupplierService) *Handler {
	return &Handler{service: service, suppliers: suppliers}
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	orgID, ok := auth.OrgIDFrom(r.Context())
	if !ok {
		server.WriteUnauthorized(w, "organization is required")
		return
	}

	query := r.URL.Query()
	filters := ListRequest{
		AIType:      optionalQuery(query.Get("ai_type")),
		Status:      optionalQuery(query.Get("status")),
		Criticality: optionalQuery(query.Get("criticality")),
		OwnerUserID: optionalQuery(query.Get("owner_user_id")),
		Environment: optionalQuery(query.Get("environment")),
		Provider:    optionalQuery(query.Get("provider")),
	}
	pagination, fields := server.ParsePagination(query, server.PaginationOptions{
		AllowedSorts: []string{"created_at", "name", "criticality"},
		DefaultSort:  "created_at",
	})
	if fields != nil {
		server.WriteValidationError(w, "invalid query parameters", fields)
		return
	}
	filters.Sort = optionalQuery(pagination.Sort)
	filters.Order = optionalQuery(pagination.Order)
	if fields, err := filters.Validate(); err != nil {
		server.WriteValidationError(w, "invalid query parameters", fields)
		return
	}

	items, total, err := h.service.List(r.Context(), orgID, filters, pagination.Page, pagination.PageSize)
	if err != nil {
		server.WriteInternal(w)
		return
	}

	responses := make([]Response, 0, len(items))
	for _, item := range items {
		responses = append(responses, ToResponse(item))
	}

	meta := server.NewPaginationMeta(pagination.Page, pagination.PageSize, total)
	server.WriteJSON(w, http.StatusOK, responses, meta)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	orgID, ok := auth.OrgIDFrom(r.Context())
	if !ok {
		server.WriteUnauthorized(w, "organization is required")
		return
	}

	var req CreateRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	item, fields, err := h.service.Create(r.Context(), orgID, req)
	if err != nil {
		if errors.Is(err, ErrInvalid) {
			server.WriteValidationError(w, "invalid request body", fields)
			return
		}
		server.WriteInternal(w)
		return
	}

	server.WriteJSON(w, http.StatusCreated, ToResponse(item), nil)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	orgID, id, ok := routeContext(w, r)
	if !ok {
		return
	}

	item, err := h.service.Get(r.Context(), orgID, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			server.WriteNotFound(w, "project not found")
			return
		}
		server.WriteInternal(w)
		return
	}

	server.WriteJSON(w, http.StatusOK, ToResponse(item), nil)
}

func (h *Handler) HandleSummary(w http.ResponseWriter, r *http.Request) {
	orgID, id, ok := routeContext(w, r)
	if !ok {
		return
	}

	result, err := h.service.Summary(r.Context(), orgID, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			server.WriteNotFound(w, "project not found")
			return
		}
		server.WriteInternal(w)
		return
	}

	server.WriteJSON(w, http.StatusOK, ToSummaryResponse(result), nil)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	orgID, id, ok := routeContext(w, r)
	if !ok {
		return
	}
	role, userID, ok := callerContext(w, r)
	if !ok {
		return
	}

	var req UpdateRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	item, fields, err := h.service.Update(r.Context(), orgID, id, req, role, userID)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalid):
			server.WriteValidationError(w, "invalid request body", fields)
		case errors.Is(err, ErrNotFound):
			server.WriteNotFound(w, "project not found")
		case errors.Is(err, ErrForbiddenOwnership):
			server.WriteForbidden(w, forbiddenOwnershipMessage(err))
		default:
			server.WriteInternal(w)
		}
		return
	}

	server.WriteJSON(w, http.StatusOK, ToResponse(item), nil)
}

func (h *Handler) ApproveRetirement(w http.ResponseWriter, r *http.Request) {
	orgID, id, ok := routeContext(w, r)
	if !ok {
		return
	}
	role, userID, ok := callerContext(w, r)
	if !ok {
		return
	}
	item, err := h.service.ApproveRetirement(r.Context(), orgID, id, role, userID)
	if err != nil {
		writeRetirementTransitionError(w, err)
		return
	}
	server.WriteJSON(w, http.StatusOK, ToResponse(item), nil)
}

func (h *Handler) ExecuteRetirement(w http.ResponseWriter, r *http.Request) {
	orgID, id, ok := routeContext(w, r)
	if !ok {
		return
	}
	role, userID, ok := callerContext(w, r)
	if !ok {
		return
	}
	item, err := h.service.ExecuteRetirement(r.Context(), orgID, id, role, userID)
	if err != nil {
		writeRetirementTransitionError(w, err)
		return
	}
	server.WriteJSON(w, http.StatusOK, ToResponse(item), nil)
}

func writeRetirementTransitionError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		server.WriteNotFound(w, "project not found")
	case errors.Is(err, ErrForbiddenOwnership):
		server.WriteForbidden(w, forbiddenOwnershipMessage(err))
	case errors.Is(err, ErrRetirementNotReady):
		server.WriteConflict(w, "retirement plan or approval is not ready")
	case errors.Is(err, ErrActiveSuppliers):
		server.WriteConflict(w, "end active supplier relationships before retirement")
	default:
		server.WriteInternal(w)
	}
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	orgID, id, ok := routeContext(w, r)
	if !ok {
		return
	}
	role, userID, ok := callerContext(w, r)
	if !ok {
		return
	}

	if err := h.service.Delete(r.Context(), orgID, id, role, userID); err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			server.WriteNotFound(w, "project not found")
		case errors.Is(err, ErrForbiddenOwnership):
			server.WriteForbidden(w, forbiddenOwnershipMessage(err))
		case errors.Is(err, ErrProjectDeletionBlocked):
			server.WriteConflict(w, "active or retired projects cannot be deleted; complete retirement and retention review")
		default:
			server.WriteInternal(w)
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func routeContext(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	orgID, ok := auth.OrgIDFrom(r.Context())
	if !ok {
		server.WriteUnauthorized(w, "organization is required")
		return uuid.Nil, uuid.Nil, false
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		server.WriteNotFound(w, "project not found")
		return uuid.Nil, uuid.Nil, false
	}

	return orgID, id, true
}

func callerContext(w http.ResponseWriter, r *http.Request) (auth.Role, uuid.UUID, bool) {
	role, ok := auth.RoleFrom(r.Context())
	if !ok {
		server.WriteUnauthorized(w, "role is required")
		return "", uuid.Nil, false
	}

	userID, ok := auth.UserIDFrom(r.Context())
	if !ok {
		server.WriteUnauthorized(w, "user is required")
		return "", uuid.Nil, false
	}

	return auth.Role(role), userID, true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dest any) bool {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(dest); err != nil {
		server.WriteBadRequestValidationError(w, "invalid request body", []string{"body"})
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		server.WriteBadRequestValidationError(w, "invalid request body", []string{"body"})
		return false
	}
	return true
}

func optionalQuery(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
