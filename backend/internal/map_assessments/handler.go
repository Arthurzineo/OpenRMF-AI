package map_assessments

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/risks"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/server"
)

type Handler struct {
	service *Service
}

type GenerateRiskRequest struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Category    string `json:"category"`
	Cause       string `json:"cause"`
	Consequence string `json:"consequence"`
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) GetActiveForProject(w http.ResponseWriter, r *http.Request) {
	orgID, projectID, ok := projectRouteContext(w, r)
	if !ok {
		return
	}

	item, err := h.service.GetActiveForProject(r.Context(), orgID, projectID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			server.WriteNotFound(w, "map assessment not found")
			return
		}
		server.WriteInternal(w)
		return
	}

	server.WriteJSON(w, http.StatusOK, ToResponse(item), nil)
}

func (h *Handler) CreateForProject(w http.ResponseWriter, r *http.Request) {
	orgID, projectID, ok := projectRouteContext(w, r)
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

	item, fields, err := h.service.CreateForProject(r.Context(), orgID, projectID, role, userID, req)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalid):
			server.WriteValidationError(w, "invalid request body", fields)
		case errors.Is(err, ErrNotFound):
			server.WriteNotFound(w, "map assessment not found")
		case errors.Is(err, ErrForbiddenOwnership):
			server.WriteForbidden(w, "only project owner / admin / manager can edit")
		case errors.Is(err, ErrProjectRetired):
			server.WriteConflict(w, "retired project Map is read-only")
		default:
			server.WriteInternal(w)
		}
		return
	}

	server.WriteJSON(w, http.StatusCreated, ToResponse(item), nil)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	orgID, id, ok := mapRouteContext(w, r)
	if !ok {
		return
	}

	item, err := h.service.Get(r.Context(), orgID, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			server.WriteNotFound(w, "map assessment not found")
			return
		}
		server.WriteInternal(w)
		return
	}

	server.WriteJSON(w, http.StatusOK, ToResponse(item), nil)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	orgID, id, ok := mapRouteContext(w, r)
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
			server.WriteNotFound(w, "map assessment not found")
		case errors.Is(err, ErrForbiddenOwnership):
			server.WriteForbidden(w, "only project owner / admin / manager can edit")
		case errors.Is(err, ErrProjectRetired):
			server.WriteConflict(w, "retired project Map is read-only")
		default:
			server.WriteInternal(w)
		}
		return
	}

	server.WriteJSON(w, http.StatusOK, ToResponse(item), nil)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	orgID, id, ok := mapRouteContext(w, r)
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
			server.WriteNotFound(w, "map assessment not found")
		case errors.Is(err, ErrForbiddenOwnership):
			server.WriteForbidden(w, "only project owner / admin / manager can edit")
		case errors.Is(err, ErrProjectRetired):
			server.WriteConflict(w, "retired project Map is read-only")
		default:
			server.WriteInternal(w)
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) HandleGenerateRisk(w http.ResponseWriter, r *http.Request) {
	orgID, id, ok := mapRouteContext(w, r)
	if !ok {
		return
	}

	item, err := h.service.Get(r.Context(), orgID, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			server.WriteNotFound(w, "map assessment not found")
			return
		}
		server.WriteInternal(w)
		return
	}

	var req GenerateRiskRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if fields := validateGenerateRiskRequest(req); len(fields) > 0 {
		server.WriteValidationError(w, "invalid request body", fields)
		return
	}
	role, userID, ok := callerContext(w, r)
	if !ok {
		return
	}

	risk, fields, err := h.service.GenerateRisk(r.Context(), orgID, role, userID, item, req)
	if err != nil {
		switch {
		case errors.Is(err, risks.ErrInvalid):
			server.WriteValidationError(w, "invalid request body", fields)
		case errors.Is(err, ErrProjectRetired):
			server.WriteConflict(w, "retired project Map is read-only")
		default:
			server.WriteInternal(w)
		}
		return
	}

	server.WriteJSON(w, http.StatusCreated, risks.ToResponse(risk), nil)
}

func projectRouteContext(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	orgID, ok := auth.OrgIDFrom(r.Context())
	if !ok {
		server.WriteUnauthorized(w, "organization is required")
		return uuid.Nil, uuid.Nil, false
	}

	projectID, err := uuid.Parse(chi.URLParam(r, "projectID"))
	if err != nil {
		server.WriteNotFound(w, "map assessment not found")
		return uuid.Nil, uuid.Nil, false
	}

	return orgID, projectID, true
}

func mapRouteContext(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	orgID, ok := auth.OrgIDFrom(r.Context())
	if !ok {
		server.WriteUnauthorized(w, "organization is required")
		return uuid.Nil, uuid.Nil, false
	}

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		server.WriteNotFound(w, "map assessment not found")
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

func validateGenerateRiskRequest(req GenerateRiskRequest) map[string][]string {
	errs := make(map[string][]string)
	if strings.TrimSpace(req.Title) == "" {
		addValidationError(errs, "title", "title is required")
	}
	if strings.TrimSpace(req.Description) == "" {
		addValidationError(errs, "description", "description is required")
	}
	if strings.TrimSpace(req.Category) == "" {
		addValidationError(errs, "category", "category is required")
	}
	if strings.TrimSpace(req.Cause) == "" {
		addValidationError(errs, "cause", "cause is required")
	}
	if strings.TrimSpace(req.Consequence) == "" {
		addValidationError(errs, "consequence", "consequence is required")
	}
	return errs
}
