package organizational_profile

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

	query := r.URL.Query()
	filters := ListRequest{
		Function: optionalQuery(query.Get("function")),
		Status:   optionalQuery(query.Get("status")),
		Priority: optionalQuery(query.Get("priority")),
	}
	if fields, err := filters.Validate(); err != nil {
		server.WriteValidationError(w, "invalid query parameters", fields)
		return
	}
	pagination, fields := server.ParsePagination(query, server.PaginationOptions{
		AllowedSorts: []string{"created_at", "updated_at", "function", "title", "priority", "status"},
		DefaultSort:  "created_at",
	})
	if fields != nil {
		server.WriteValidationError(w, "invalid query parameters", fields)
		return
	}

	items, total, err := h.service.List(r.Context(), orgID, filters, pagination.Page, pagination.PageSize, pagination.Sort, pagination.Order)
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

func (h *Handler) HandleCurrent(w http.ResponseWriter, r *http.Request) {
	h.writeGroupedByFunction(w, r)
}

func (h *Handler) HandleTarget(w http.ResponseWriter, r *http.Request) {
	h.writeGroupedByFunction(w, r)
}

func (h *Handler) HandleGaps(w http.ResponseWriter, r *http.Request) {
	orgID, ok := auth.OrgIDFrom(r.Context())
	if !ok {
		server.WriteUnauthorized(w, "organization is required")
		return
	}

	query := r.URL.Query()
	filters := normalizeGapFilters(GapFilters{
		Function: optionalQuery(query.Get("function")),
		GapLabel: optionalQuery(query.Get("gap_label")),
	})
	if fields := validateGapFilters(filters); fields != nil {
		server.WriteValidationError(w, "invalid query parameters", fields)
		return
	}

	items, counts, err := h.service.ComputeGaps(r.Context(), orgID, filters)
	if err != nil {
		server.WriteInternal(w)
		return
	}

	meta := map[string]GapCounts{"counts": counts}
	server.WriteJSON(w, http.StatusOK, items, meta)
}

func (h *Handler) HandleSummary(w http.ResponseWriter, r *http.Request) {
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

	server.WriteJSON(w, http.StatusOK, summary, nil)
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
			server.WriteNotFound(w, "profile item not found")
			return
		}
		server.WriteInternal(w)
		return
	}

	server.WriteJSON(w, http.StatusOK, ToResponse(item), nil)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	orgID, id, ok := routeContext(w, r)
	if !ok {
		return
	}

	var req UpdateRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	item, fields, err := h.service.Update(r.Context(), orgID, id, req)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalid):
			server.WriteValidationError(w, "invalid request body", fields)
		case errors.Is(err, ErrNotFound):
			server.WriteNotFound(w, "profile item not found")
		default:
			server.WriteInternal(w)
		}
		return
	}

	server.WriteJSON(w, http.StatusOK, ToResponse(item), nil)
}

func (h *Handler) ClearPlan(w http.ResponseWriter, r *http.Request) {
	orgID, id, ok := routeContext(w, r)
	if !ok {
		return
	}

	var req ClearPlanRequest
	if !decodeOptionalJSON(w, r, &req) {
		return
	}

	item, err := h.service.ClearPlan(r.Context(), orgID, id, req)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			server.WriteNotFound(w, "profile item not found")
			return
		}
		server.WriteInternal(w)
		return
	}

	server.WriteJSON(w, http.StatusOK, ToResponse(item), nil)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	orgID, id, ok := routeContext(w, r)
	if !ok {
		return
	}

	if err := h.service.Delete(r.Context(), orgID, id); err != nil {
		if errors.Is(err, ErrNotFound) {
			server.WriteNotFound(w, "profile item not found")
			return
		}
		server.WriteInternal(w)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) writeGroupedByFunction(w http.ResponseWriter, r *http.Request) {
	orgID, ok := auth.OrgIDFrom(r.Context())
	if !ok {
		server.WriteUnauthorized(w, "organization is required")
		return
	}

	grouped, err := h.service.ListGroupedByFunction(r.Context(), orgID)
	if err != nil {
		server.WriteInternal(w)
		return
	}

	server.WriteJSON(w, http.StatusOK, grouped, nil)
}

func routeContext(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	orgID, ok := auth.OrgIDFrom(r.Context())
	if !ok {
		server.WriteUnauthorized(w, "organization is required")
		return uuid.Nil, uuid.Nil, false
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		server.WriteNotFound(w, "profile item not found")
		return uuid.Nil, uuid.Nil, false
	}

	return orgID, id, true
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

func decodeOptionalJSON(w http.ResponseWriter, r *http.Request, dest any) bool {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(dest); err != nil {
		if errors.Is(err, io.EOF) {
			return true
		}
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
