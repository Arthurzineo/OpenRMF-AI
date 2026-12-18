package measurements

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

func (h *Handler) ListByRisk(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgContext(w, r)
	if !ok {
		return
	}
	riskID, ok := riskIDFromRoute(w, r)
	if !ok {
		return
	}

	pagination, fields := server.ParsePagination(r.URL.Query(), server.PaginationOptions{
		AllowedSorts: []string{"created_at", "updated_at", "inherent_score", "residual_score", "confidence_level"},
		DefaultSort:  "created_at",
	})
	if fields != nil {
		server.WriteValidationError(w, "invalid query parameters", fields)
		return
	}

	items, total, err := h.service.ListForRisk(r.Context(), orgID, riskID, pagination.Page, pagination.PageSize, pagination.Sort, pagination.Order)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			server.WriteNotFound(w, "risk not found")
			return
		}
		server.WriteInternal(w)
		return
	}

	response := make([]Response, 0, len(items))
	for _, item := range items {
		response = append(response, ToResponse(item))
	}
	server.WriteJSON(w, http.StatusOK, response, server.NewPaginationMeta(pagination.Page, pagination.PageSize, total))
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgContext(w, r)
	if !ok {
		return
	}
	riskID, ok := riskIDFromRoute(w, r)
	if !ok {
		return
	}
	userID, ok := userContext(w, r)
	if !ok {
		return
	}

	var req CreateRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	item, fields, err := h.service.CreateForRisk(r.Context(), orgID, riskID, userID, req)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalid):
			server.WriteValidationError(w, "invalid request body", fields)
		case errors.Is(err, ErrNotFound):
			server.WriteNotFound(w, "risk not found")
		default:
			server.WriteInternal(w)
		}
		return
	}

	server.WriteJSON(w, http.StatusCreated, ToResponse(item), nil)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	orgID, id, ok := measurementRouteContext(w, r)
	if !ok {
		return
	}

	item, err := h.service.Get(r.Context(), orgID, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			server.WriteNotFound(w, "measurement not found")
			return
		}
		server.WriteInternal(w)
		return
	}

	server.WriteJSON(w, http.StatusOK, ToResponse(item), nil)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	orgID, id, ok := measurementRouteContext(w, r)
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
		case errors.Is(err, ErrNotFound):
			server.WriteNotFound(w, "measurement not found")
		default:
			server.WriteInternal(w)
		}
		return
	}

	server.WriteJSON(w, http.StatusOK, ToResponse(item), nil)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	orgID, id, ok := measurementRouteContext(w, r)
	if !ok {
		return
	}

	if err := h.service.Delete(r.Context(), orgID, id); err != nil {
		if errors.Is(err, ErrNotFound) {
			server.WriteNotFound(w, "measurement not found")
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

func riskIDFromRoute(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	riskID, err := uuid.Parse(chi.URLParam(r, "risk_id"))
	if err != nil {
		server.WriteNotFound(w, "risk not found")
		return uuid.Nil, false
	}
	return riskID, true
}

func measurementRouteContext(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	orgID, ok := orgContext(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		server.WriteNotFound(w, "measurement not found")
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

func userContext(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	userID, ok := auth.UserIDFrom(r.Context())
	if !ok {
		server.WriteUnauthorized(w, "user is required")
		return uuid.Nil, false
	}
	return userID, true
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
