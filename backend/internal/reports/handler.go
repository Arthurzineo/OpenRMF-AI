package reports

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
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Generate(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgContext(w, r)
	if !ok {
		return
	}
	userID, ok := userContext(w, r)
	if !ok {
		return
	}

	var req GenerateRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	report, fields, err := h.service.Generate(r.Context(), orgID, userID, req)
	if err != nil {
		if errors.Is(err, ErrInvalid) {
			server.WriteValidationError(w, "invalid request body", fields)
			return
		}
		if errors.Is(err, ErrNotFound) {
			server.WriteNotFound(w, "report source not found")
			return
		}
		if errors.Is(err, ErrIncompleteReport) {
			server.WriteConflict(w, "report completeness could not be guaranteed; reduce the source dataset or retry")
			return
		}
		server.WriteInternal(w)
		return
	}

	server.WriteJSON(w, http.StatusCreated, ToGenerateResponse(report), nil)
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

	items, total, err := h.service.List(r.Context(), orgID, filters)
	if err != nil {
		if errors.Is(err, ErrInvalid) {
			server.WriteValidationError(w, "invalid query parameters", fieldsFromError(err))
			return
		}
		server.WriteInternal(w)
		return
	}

	response := make([]SummaryResponse, 0, len(items))
	for _, item := range items {
		response = append(response, ToSummaryResponse(item))
	}

	meta := server.NewPaginationMeta(filters.Page, filters.PageSize, total)
	server.WriteJSON(w, http.StatusOK, response, meta)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	orgID, id, ok := reportRouteContext(w, r)
	if !ok {
		return
	}

	report, err := h.service.Get(r.Context(), orgID, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			server.WriteNotFound(w, "report not found")
			return
		}
		server.WriteInternal(w)
		return
	}

	server.WriteJSON(w, http.StatusOK, ToDetailResponse(report), nil)
}

func (h *Handler) ExportJSON(w http.ResponseWriter, r *http.Request) {
	orgID, id, ok := reportRouteContext(w, r)
	if !ok {
		return
	}

	report, err := h.service.Get(r.Context(), orgID, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			server.WriteNotFound(w, "report not found")
			return
		}
		server.WriteInternal(w)
		return
	}

	if !h.auditExport(w, r, orgID, id, "json") {
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="report-`+id.String()+`.json"`)
	if err := json.NewEncoder(w).Encode(ToExportResponse(report)); err != nil {
		server.WriteInternal(w)
		return
	}
}

func (h *Handler) ExportMarkdown(w http.ResponseWriter, r *http.Request) {
	orgID, id, ok := reportRouteContext(w, r)
	if !ok {
		return
	}

	report, err := h.service.Get(r.Context(), orgID, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			server.WriteNotFound(w, "report not found")
			return
		}
		server.WriteInternal(w)
		return
	}

	body, err := RenderMarkdown(report)
	if err != nil {
		server.WriteInternal(w)
		return
	}

	if !h.auditExport(w, r, orgID, id, "markdown") {
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="report-`+id.String()+`.md"`)
	_, _ = io.WriteString(w, body)
}

func orgContext(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	orgID, ok := auth.OrgIDFrom(r.Context())
	if !ok {
		server.WriteUnauthorized(w, "organization is required")
		return uuid.Nil, false
	}
	return orgID, true
}

func userContext(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	userID, ok := auth.UserIDFrom(r.Context())
	if !ok {
		server.WriteUnauthorized(w, "user is required")
		return uuid.Nil, false
	}
	return userID, true
}

func reportRouteContext(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	orgID, ok := orgContext(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		server.WriteNotFound(w, "report not found")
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

func listFiltersFromQuery(r *http.Request) (ListFilters, map[string][]string, bool) {
	query := r.URL.Query()
	errs := make(map[string][]string)

	filters := ListFilters{
		Type: optionalQuery(query.Get("type")),
	}

	pagination, paginationFields := server.ParsePagination(query, server.PaginationOptions{
		AllowedSorts: []string{"generated_at", "created_at", "name", "type"},
		DefaultSort:  "generated_at",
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

func optionalQuery(value string) *string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func (h *Handler) auditExport(w http.ResponseWriter, r *http.Request, org, id uuid.UUID, format string) bool {
	user, ok := userContext(w, r)
	if !ok {
		return false
	}
	if err := h.service.RecordExport(r.Context(), org, id, user, format); err != nil {
		if errors.Is(err, ErrNotFound) {
			server.WriteNotFound(w, "report not found")
		} else {
			server.WriteInternal(w)
		}
		return false
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	return true
}
