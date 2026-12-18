package platform

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/server"
)

type roleContextKey struct{}

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func Mount(r chi.Router, h *Handler, jwt func(http.Handler) http.Handler, invitationLimiter func(http.Handler) http.Handler) {
	if invitationLimiter != nil {
		r.With(invitationLimiter, limitPlatformBody).Post("/invitations/accept", h.AcceptInvitation)
	} else {
		r.With(limitPlatformBody).Post("/invitations/accept", h.AcceptInvitation)
	}
	r.Route("/platform", func(r chi.Router) {
		r.Use(jwt)
		r.Use(limitPlatformBody)
		r.With(h.require(ActionRead)).Get("/me", h.Me)
		r.With(h.require(ActionMetrics)).Get("/summary", h.HandleSummary)
		r.With(h.require(ActionRead)).Get("/organizations", h.ListOrganizations)
		r.With(h.require(ActionRead)).Get("/organizations/{id}", h.GetOrganization)
		r.With(h.require(ActionAudit)).Get("/audit", h.ListAudit)
		r.With(h.require(ActionCreate)).Post("/organizations", h.CreateOrganization)
		r.With(h.require(ActionManage)).Post("/organizations/{id}/invitations/resend", h.ResendInvitation)
		r.With(h.require(ActionManage)).Post("/organizations/{id}/suspend", h.Suspend)
		r.With(h.require(ActionManage)).Post("/organizations/{id}/resume", h.Resume)
	})
}

func limitPlatformBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
		next.ServeHTTP(w, r)
	})
}

func decodeStrict(w http.ResponseWriter, r *http.Request, dest any) bool {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dest); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			server.WriteError(w, http.StatusRequestEntityTooLarge, server.CodeValidation, "request body too large", nil)
			return false
		}
		server.WriteBadRequestValidationError(w, "invalid request body", map[string][]string{"body": {"invalid JSON"}})
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		server.WriteBadRequestValidationError(w, "invalid request body", map[string][]string{"body": {"trailing content"}})
		return false
	}
	return true
}

func writePlatformMutationError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		server.WriteValidationError(w, "invalid request", nil)
	case errors.Is(err, ErrInviteInvalid):
		server.WriteValidationError(w, "invitation could not be accepted", nil)
	case errors.Is(err, ErrConflict):
		server.WriteConflict(w, "operation conflicts with current state")
	case errors.Is(err, ErrNotFound):
		server.WriteNotFound(w, "organization not found")
	case errors.Is(err, ErrUnavailable):
		server.WriteError(w, http.StatusServiceUnavailable, server.CodeInternal, "provisioning is unavailable", nil)
	default:
		server.WriteInternal(w)
	}
}

func (h *Handler) CreateOrganization(w http.ResponseWriter, r *http.Request) {
	var req CreateOrganizationRequest
	if !decodeStrict(w, r, &req) {
		return
	}
	userID, _ := auth.UserIDFrom(r.Context())
	item, replay, err := h.service.CreateOrganization(r.Context(), userID, req, strings.TrimSpace(r.Header.Get("Idempotency-Key")), chimiddleware.GetReqID(r.Context()))
	if err != nil {
		writePlatformMutationError(w, err)
		return
	}
	status := http.StatusCreated
	if replay {
		status = http.StatusOK
	}
	server.WriteJSON(w, status, item, nil)
}

func (h *Handler) AcceptInvitation(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var req AcceptInvitationRequest
	if !decodeStrict(w, r, &req) {
		return
	}
	orgID, err := h.service.AcceptInvitation(r.Context(), req, chimiddleware.GetReqID(r.Context()))
	if err != nil {
		writePlatformMutationError(w, err)
		return
	}
	server.WriteJSON(w, http.StatusOK, map[string]uuid.UUID{"organization_id": orgID}, nil)
}

func platformOrgID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		server.WriteNotFound(w, "organization not found")
		return uuid.Nil, false
	}
	return id, true
}

func (h *Handler) ResendInvitation(w http.ResponseWriter, r *http.Request) {
	id, ok := platformOrgID(w, r)
	if !ok {
		return
	}
	userID, _ := auth.UserIDFrom(r.Context())
	if err := h.service.ResendInvitation(r.Context(), userID, id, chimiddleware.GetReqID(r.Context())); err != nil {
		writePlatformMutationError(w, err)
		return
	}
	server.WriteJSON(w, http.StatusAccepted, map[string]string{"status": "pending_delivery"}, nil)
}

type statusRequest struct {
	ReasonCode string `json:"reason_code"`
}

func (h *Handler) Suspend(w http.ResponseWriter, r *http.Request) { h.changeStatus(w, r, "suspended") }
func (h *Handler) Resume(w http.ResponseWriter, r *http.Request)  { h.changeStatus(w, r, "active") }

func (h *Handler) changeStatus(w http.ResponseWriter, r *http.Request, target string) {
	id, ok := platformOrgID(w, r)
	if !ok {
		return
	}
	var req statusRequest
	if !decodeStrict(w, r, &req) {
		return
	}
	userID, _ := auth.UserIDFrom(r.Context())
	item, err := h.service.ChangeStatus(r.Context(), userID, id, target, req.ReasonCode, chimiddleware.GetReqID(r.Context()))
	if err != nil {
		writePlatformMutationError(w, err)
		return
	}
	server.WriteJSON(w, http.StatusOK, item, nil)
}

func (h *Handler) require(action Action) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			if strings.TrimSpace(r.Header.Get("X-Organization-ID")) != "" {
				server.WriteBadRequestValidationError(w, "organization header is not allowed on platform routes", map[string][]string{"X-Organization-ID": {"remove tenant header"}})
				return
			}
			userID, ok := auth.UserIDFrom(r.Context())
			if !ok {
				server.WriteUnauthorized(w, "authentication is required")
				return
			}
			role, allowed, err := h.service.Authorize(r.Context(), userID, action)
			if err != nil {
				server.WriteInternal(w)
				return
			}
			if !allowed {
				server.WriteForbidden(w, "platform access denied")
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), roleContextKey{}, role)))
		})
	}
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	role, _ := r.Context().Value(roleContextKey{}).(string)
	server.WriteJSON(w, http.StatusOK, map[string]string{"role": role}, nil)
}

func (h *Handler) HandleSummary(w http.ResponseWriter, r *http.Request) {
	if len(r.URL.Query()) > 0 {
		server.WriteValidationError(w, "query parameters are not supported", map[string][]string{"query": {"remove filters"}})
		return
	}
	item, err := h.service.Summary(r.Context())
	if err != nil {
		server.WriteInternal(w)
		return
	}
	server.WriteJSON(w, http.StatusOK, item, nil)
}

func platformPagination(w http.ResponseWriter, r *http.Request) (server.Pagination, bool) {
	for key := range r.URL.Query() {
		if key != "page" && key != "page_size" {
			server.WriteValidationError(w, "unsupported query parameter", map[string][]string{key: {"not allowed"}})
			return server.Pagination{}, false
		}
	}
	p, fields := server.ParsePagination(r.URL.Query(), server.PaginationOptions{})
	if fields != nil {
		server.WriteValidationError(w, "invalid query parameters", fields)
		return server.Pagination{}, false
	}
	if p.Page-1 > math.MaxInt/p.PageSize {
		server.WriteValidationError(w, "invalid query parameters", map[string][]string{"page": {"page offset is too large"}})
		return server.Pagination{}, false
	}
	return p, true
}

func (h *Handler) ListOrganizations(w http.ResponseWriter, r *http.Request) {
	p, ok := platformPagination(w, r)
	if !ok {
		return
	}
	items, total, err := h.service.List(r.Context(), p.Page, p.PageSize)
	if err != nil {
		server.WriteInternal(w)
		return
	}
	server.WriteJSON(w, http.StatusOK, items, server.NewPaginationMeta(p.Page, p.PageSize, total))
}

func (h *Handler) GetOrganization(w http.ResponseWriter, r *http.Request) {
	orgID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		server.WriteNotFound(w, "organization not found")
		return
	}
	item, err := h.service.Get(r.Context(), orgID)
	if errors.Is(err, ErrNotFound) {
		server.WriteNotFound(w, "organization not found")
		return
	}
	if err != nil {
		server.WriteInternal(w)
		return
	}
	server.WriteJSON(w, http.StatusOK, item, nil)
}

func (h *Handler) ListAudit(w http.ResponseWriter, r *http.Request) {
	p, ok := platformPagination(w, r)
	if !ok {
		return
	}
	items, total, err := h.service.AuditEvents(r.Context(), p.Page, p.PageSize)
	if err != nil {
		server.WriteInternal(w)
		return
	}
	server.WriteJSON(w, http.StatusOK, items, server.NewPaginationMeta(p.Page, p.PageSize, total))
}
