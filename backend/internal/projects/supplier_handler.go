package projects

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/server"
)

func (h *Handler) ListSuppliers(w http.ResponseWriter, r *http.Request) {
	orgID, projectID, ok := routeContext(w, r)
	if !ok {
		return
	}
	page, fields := server.ParsePagination(r.URL.Query(), server.PaginationOptions{AllowedSorts: []string{"created_at"}, DefaultSort: "created_at"})
	if fields != nil {
		server.WriteValidationError(w, "invalid query parameters", fields)
		return
	}
	items, total, err := h.suppliers.List(r.Context(), orgID, projectID, page.Page, page.PageSize, page.Order)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			server.WriteNotFound(w, "project not found")
		} else {
			server.WriteInternal(w)
		}
		return
	}
	server.WriteJSON(w, http.StatusOK, items, server.NewPaginationMeta(page.Page, page.PageSize, total))
}

func (h *Handler) CreateSupplier(w http.ResponseWriter, r *http.Request) {
	orgID, projectID, ok := routeContext(w, r)
	if !ok {
		return
	}
	role, userID, ok := callerContext(w, r)
	if !ok {
		return
	}
	var req SupplierCreateRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	item, fields, err := h.suppliers.Create(r.Context(), orgID, projectID, req, role, userID)
	if err != nil {
		writeSupplierError(w, err, fields)
		return
	}
	server.WriteJSON(w, http.StatusCreated, item, nil)
}

func (h *Handler) UpdateSupplier(w http.ResponseWriter, r *http.Request) {
	orgID, projectID, ok := routeContext(w, r)
	if !ok {
		return
	}
	role, userID, ok := callerContext(w, r)
	if !ok {
		return
	}
	supplierID, err := uuid.Parse(chi.URLParam(r, "supplierID"))
	if err != nil {
		server.WriteNotFound(w, "supplier not found")
		return
	}
	var req SupplierUpdateRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	item, fields, err := h.suppliers.Update(r.Context(), orgID, projectID, supplierID, req, role, userID)
	if err != nil {
		writeSupplierError(w, err, fields)
		return
	}
	server.WriteJSON(w, http.StatusOK, item, nil)
}

func writeSupplierError(w http.ResponseWriter, err error, fields []string) {
	switch {
	case errors.Is(err, ErrInvalid):
		details := make(map[string][]string, len(fields))
		for _, field := range fields {
			details[field] = []string{"invalid or missing value"}
		}
		server.WriteValidationError(w, "invalid supplier", details)
	case errors.Is(err, ErrNotFound):
		server.WriteNotFound(w, "project or supplier not found")
	case errors.Is(err, ErrForbiddenOwnership):
		server.WriteForbidden(w, forbiddenOwnershipMessage(err))
	case errors.Is(err, ErrSupplierLocked):
		server.WriteConflict(w, "supplier or project lifecycle is locked")
	default:
		server.WriteInternal(w)
	}
}
