package management

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/server"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/validate"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgContext(w, r)
	if !ok {
		return
	}

	filters, fields, ok := listFiltersFromQuery(r)
	if !ok {
		server.WriteValidationError(w, "invalid query parameters", fields)
		return
	}
	if fields, err := ValidateListFilters(&filters); err != nil {
		server.WriteValidationError(w, "invalid query parameters", fields)
		return
	}

	items, total, err := h.service.List(r.Context(), orgID, filters)
	if err != nil {
		if errors.Is(err, ErrInvalid) {
			fields, _ := ValidateListFilters(&filters)
			server.WriteValidationError(w, "invalid query parameters", fields)
			return
		}
		server.WriteInternal(w)
		return
	}

	response := make([]Response, 0, len(items))
	for _, item := range items {
		response = append(response, ToResponse(item))
	}

	meta := server.NewPaginationMeta(filters.Page, filters.PageSize, total)
	server.WriteJSON(w, http.StatusOK, response, meta)
}

func (h *Handler) ListByRisk(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgContext(w, r)
	if !ok {
		return
	}

	riskID, err := uuid.Parse(chi.URLParam(r, "risk_id"))
	if err != nil {
		server.WriteNotFound(w, "risk not found")
		return
	}
	if r.URL.Query().Has("risk_id") {
		server.WriteValidationError(w, "invalid query parameters", map[string][]string{
			"risk_id": {"cannot override path risk_id"},
		})
		return
	}
	if r.URL.Query().Has("profile_item_id") {
		server.WriteValidationError(w, "invalid query parameters", map[string][]string{
			"profile_item_id": {"cannot filter risk-scoped actions by profile_item_id"},
		})
		return
	}

	filters, fields, ok := listFiltersFromQuery(r)
	if !ok {
		server.WriteValidationError(w, "invalid query parameters", fields)
		return
	}
	if fields, err := ValidateListFilters(&filters); err != nil {
		server.WriteValidationError(w, "invalid query parameters", fields)
		return
	}

	items, total, err := h.service.ListForRisk(r.Context(), orgID, riskID, filters)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalid):
			server.WriteValidationError(w, "invalid query parameters", riskScopedFilterErrors())
		case errors.Is(err, ErrNotFound):
			server.WriteNotFound(w, "risk not found")
		default:
			server.WriteInternal(w)
		}
		return
	}

	response := make([]Response, 0, len(items))
	for _, item := range items {
		response = append(response, ToResponse(item))
	}

	meta := server.NewPaginationMeta(filters.Page, filters.PageSize, total)
	server.WriteJSON(w, http.StatusOK, response, meta)
}

func (h *Handler) ListByProfileItem(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgContext(w, r)
	if !ok {
		return
	}

	profileItemID, err := uuid.Parse(chi.URLParam(r, "profile_item_id"))
	if err != nil {
		server.WriteNotFound(w, "profile item not found")
		return
	}
	if r.URL.Query().Has("risk_id") {
		server.WriteValidationError(w, "invalid query parameters", map[string][]string{
			"risk_id": {"cannot filter profile-item-scoped actions by risk_id"},
		})
		return
	}
	if r.URL.Query().Has("profile_item_id") {
		server.WriteValidationError(w, "invalid query parameters", map[string][]string{
			"profile_item_id": {"cannot override path profile_item_id"},
		})
		return
	}

	filters, fields, ok := listFiltersFromQuery(r)
	if !ok {
		server.WriteValidationError(w, "invalid query parameters", fields)
		return
	}
	if fields, err := ValidateListFilters(&filters); err != nil {
		server.WriteValidationError(w, "invalid query parameters", fields)
		return
	}

	items, total, err := h.service.ListForProfileItem(r.Context(), orgID, profileItemID, filters)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalid):
			server.WriteValidationError(w, "invalid query parameters", profileItemScopedFilterErrors())
		case errors.Is(err, ErrNotFound):
			server.WriteNotFound(w, "profile item not found")
		default:
			server.WriteInternal(w)
		}
		return
	}

	response := make([]Response, 0, len(items))
	for _, item := range items {
		response = append(response, ToResponse(item))
	}

	meta := server.NewPaginationMeta(filters.Page, filters.PageSize, total)
	server.WriteJSON(w, http.StatusOK, response, meta)
}

func (h *Handler) Kanban(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgContext(w, r)
	if !ok {
		return
	}

	filters, fields, ok := kanbanFiltersFromQuery(r)
	if !ok {
		server.WriteValidationError(w, "invalid query parameters", fields)
		return
	}
	if fields, err := ValidateKanbanFilters(&filters); err != nil {
		server.WriteValidationError(w, "invalid query parameters", fields)
		return
	}

	board, err := h.service.Kanban(r.Context(), orgID, filters)
	if err != nil {
		if errors.Is(err, ErrInvalid) {
			fields, _ := ValidateKanbanFilters(&filters)
			server.WriteValidationError(w, "invalid query parameters", fields)
			return
		}
		server.WriteInternal(w)
		return
	}

	server.WriteJSON(w, http.StatusOK, board, nil)
}

func riskScopedFilterErrors() map[string][]string {
	return map[string][]string{
		"risk_id":         {"cannot override path risk_id"},
		"profile_item_id": {"cannot filter risk-scoped actions by profile_item_id"},
	}
}

func profileItemScopedFilterErrors() map[string][]string {
	return map[string][]string{
		"risk_id":         {"cannot filter profile-item-scoped actions by risk_id"},
		"profile_item_id": {"cannot override path profile_item_id"},
	}
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgContext(w, r)
	if !ok {
		return
	}
	role, userID, ok := callerContext(w, r)
	if !ok {
		return
	}

	var req CreateRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	item, fields, err := h.service.Create(r.Context(), orgID, role, userID, req)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalid):
			server.WriteValidationError(w, "invalid request body", fields)
		case errors.Is(err, ErrNotFound):
			server.WriteNotFound(w, "management action target not found")
		default:
			server.WriteInternal(w)
		}
		return
	}

	server.WriteJSON(w, http.StatusCreated, ToResponse(item), nil)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	orgID, id, ok := actionRouteContext(w, r)
	if !ok {
		return
	}

	item, err := h.service.Get(r.Context(), orgID, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			server.WriteNotFound(w, "management action not found")
			return
		}
		server.WriteInternal(w)
		return
	}

	server.WriteJSON(w, http.StatusOK, ToResponse(item), nil)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	orgID, id, ok := actionRouteContext(w, r)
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

	item, fields, err := h.service.Update(r.Context(), orgID, id, role, userID, req)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalid):
			server.WriteValidationError(w, "invalid request body", fields)
		case errors.Is(err, ErrInvalidStatusTransition):
			server.WriteError(w, http.StatusUnprocessableEntity, server.CodeInvalidStatusTransition, "invalid status transition", nil)
		case errors.Is(err, ErrForbiddenCloseAction):
			server.WriteError(w, http.StatusForbidden, server.CodeForbidden, "closing management action requires admin role or action owner", nil)
		case errors.Is(err, ErrNotFound):
			server.WriteNotFound(w, "management action not found")
		default:
			server.WriteInternal(w)
		}
		return
	}

	server.WriteJSON(w, http.StatusOK, ToResponse(item), nil)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	orgID, id, ok := actionRouteContext(w, r)
	if !ok {
		return
	}
	role, userID, ok := callerContext(w, r)
	if !ok {
		return
	}

	if err := h.service.Delete(r.Context(), orgID, id, role, userID); err != nil {
		if errors.Is(err, ErrNotFound) {
			server.WriteNotFound(w, "management action not found")
			return
		}
		server.WriteInternal(w)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func orgContext(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	orgID, ok := auth.OrgIDFrom(r.Context())
	if !ok {
		server.WriteUnauthorized(w, "organization is required")
		return uuid.Nil, false
	}
	return orgID, true
}

func actionRouteContext(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	orgID, ok := orgContext(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		server.WriteNotFound(w, "management action not found")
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

func listFiltersFromQuery(r *http.Request) (ListFilters, map[string][]string, bool) {
	query := r.URL.Query()
	errs := make(map[string][]string)

	filters := ListFilters{
		Status:        optionalQuery(query.Get("status")),
		OwnerUserID:   optionalUUIDQuery(errs, "owner_user_id", query.Get("owner_user_id")),
		Priority:      optionalQuery(query.Get("priority")),
		RiskID:        optionalUUIDQuery(errs, "risk_id", query.Get("risk_id")),
		ProfileItemID: optionalUUIDQuery(errs, "profile_item_id", query.Get("profile_item_id")),
	}

	pagination, paginationFields := server.ParsePagination(query, server.PaginationOptions{
		AllowedSorts: []string{"created_at", "updated_at", "due_date", "priority", "status", "title"},
		DefaultSort:  "created_at",
	})
	for field, messages := range paginationFields {
		errs[field] = append(errs[field], messages...)
	}
	filters.Page = pagination.Page
	filters.PageSize = pagination.PageSize
	filters.Sort = pagination.Sort
	filters.Order = pagination.Order

	if len(errs) > 0 {
		return filters, errs, false
	}
	return filters, nil, true
}

func kanbanFiltersFromQuery(r *http.Request) (KanbanFilters, map[string][]string, bool) {
	query := r.URL.Query()
	errs := make(map[string][]string)

	filters := KanbanFilters{
		OwnerUserID: optionalUUIDQuery(errs, "owner_user_id", query.Get("owner_user_id")),
		RiskID:      optionalUUIDQuery(errs, "risk_id", query.Get("risk_id")),
		Priority:    optionalQuery(query.Get("priority")),
	}

	if len(errs) > 0 {
		return filters, errs, false
	}
	return filters, nil, true
}

func optionalQuery(value string) *string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func optionalUUIDQuery(errs map[string][]string, field, value string) *uuid.UUID {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	if err := validate.UUID(trimmed); err != nil {
		addValidationError(errs, field, field+" must be a valid uuid")
		return nil
	}
	parsed, _ := uuid.Parse(trimmed)
	return &parsed
}
