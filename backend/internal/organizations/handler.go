package organizations

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/users"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/validate"
)

type memberStore interface {
	AddMember(ctx context.Context, orgID, userID uuid.UUID, role string) error
	AddMemberInTx(ctx context.Context, tx pgx.Tx, orgID, userID uuid.UUID, role string) error
	GetMember(ctx context.Context, orgID, userID uuid.UUID) (*Member, error)
	ListMembers(ctx context.Context, orgID uuid.UUID) ([]Member, error)
	RemoveMemberChecked(ctx context.Context, orgID, userID uuid.UUID) error
	UpdateRoleChecked(ctx context.Context, orgID, userID uuid.UUID, role string) (*Member, error)
}

type Handler struct {
	members memberStore
	users   *users.Service
	pool    *pgxpool.Pool
}

func NewHandler(members memberStore, usersService *users.Service, pool *pgxpool.Pool) *Handler {
	return &Handler{members: members, users: usersService, pool: pool}
}

type createMemberRequest struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

type updateMemberRoleRequest struct {
	Role string `json:"role"`
}

func (h *Handler) ListMembers(w http.ResponseWriter, r *http.Request) {
	h.listMembers(w, r, false)
}

func (h *Handler) ListAssignees(w http.ResponseWriter, r *http.Request) {
	h.listMembers(w, r, true)
}

func (h *Handler) listMembers(w http.ResponseWriter, r *http.Request, minimal bool) {
	orgID, ok := OrgIDFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "organization is required")
		return
	}

	members, err := h.members.ListMembers(r.Context(), orgID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
		return
	}

	if minimal {
		type assignee struct {
			UserID uuid.UUID `json:"user_id"`
			Name   string    `json:"name"`
		}
		out := make([]assignee, 0, len(members))
		for _, m := range members {
			out = append(out, assignee{UserID: m.UserID, Name: m.Name})
		}
		writeJSON(w, http.StatusOK, out, nil)
		return
	}
	writeJSON(w, http.StatusOK, members, nil)
}

func (h *Handler) CreateMember(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.adminContext(w, r)
	if !ok {
		return
	}
	if h.users == nil || h.pool == nil {
		writeInternal(w)
		return
	}

	var req createMemberRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	role := strings.TrimSpace(req.Role)
	if !validRole(role) {
		writeValidationError(w, "invalid request body", map[string][]string{"role": {"role is invalid"}})
		return
	}
	email, ok := normalizeEmail(w, req.Email)
	if !ok {
		return
	}

	existingUser, err := h.users.GetByEmail(r.Context(), email)
	if err != nil && !errors.Is(err, users.ErrNotFound) {
		writeInternal(w)
		return
	}
	if existingUser != nil {
		if err := h.members.AddMember(r.Context(), orgID, existingUser.ID, role); err != nil {
			writeMemberMutationError(w, err)
			return
		}
		member, err := h.members.GetMember(r.Context(), orgID, existingUser.ID)
		if err != nil {
			writeMemberMutationError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, member, nil)
		return
	}

	tx, err := h.pool.BeginTx(r.Context(), pgx.TxOptions{})
	if err != nil {
		writeInternal(w)
		return
	}
	defer tx.Rollback(r.Context())

	createdUser, err := h.users.RegisterInTx(r.Context(), tx, req.Name, email, req.Password)
	if err != nil {
		writeUserProvisionError(w, err)
		return
	}
	if err := h.members.AddMemberInTx(r.Context(), tx, orgID, createdUser.ID, role); err != nil {
		writeMemberMutationError(w, err)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeInternal(w)
		return
	}

	member, err := h.members.GetMember(r.Context(), orgID, createdUser.ID)
	if err != nil {
		writeMemberMutationError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, member, nil)
}

func (h *Handler) UpdateMemberRole(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.adminContext(w, r)
	if !ok {
		return
	}
	userID, ok := memberIDFromRoute(w, r)
	if !ok {
		return
	}

	var req updateMemberRoleRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	role := strings.TrimSpace(req.Role)
	if !validRole(role) {
		writeValidationError(w, "invalid request body", map[string][]string{"role": {"role is invalid"}})
		return
	}

	member, err := h.members.UpdateRoleChecked(r.Context(), orgID, userID, role)
	if err != nil {
		writeMemberMutationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, member, nil)
}

func (h *Handler) DeleteMember(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.adminContext(w, r)
	if !ok {
		return
	}
	userID, ok := memberIDFromRoute(w, r)
	if !ok {
		return
	}

	if err := h.members.RemoveMemberChecked(r.Context(), orgID, userID); err != nil {
		writeMemberMutationError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) adminContext(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	orgID, ok := OrgIDFrom(r.Context())
	if !ok {
		writeUnauthorized(w, "organization is required")
		return uuid.Nil, false
	}
	role, ok := RoleFrom(r.Context())
	if !ok {
		writeUnauthorized(w, "role is required")
		return uuid.Nil, false
	}
	if role != roleAdmin {
		writeForbidden(w, "admin role required")
		return uuid.Nil, false
	}
	return orgID, true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dest any) bool {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(dest); err != nil {
		writeBadRequestValidationError(w, "invalid request body", []string{"body"})
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeBadRequestValidationError(w, "invalid request body", []string{"body"})
		return false
	}
	return true
}

func memberIDFromRoute(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	userID, err := uuid.Parse(chi.URLParam(r, "user_id"))
	if err != nil {
		writeNotFound(w, "member not found")
		return uuid.Nil, false
	}
	return userID, true
}

func normalizeEmail(w http.ResponseWriter, email string) (string, bool) {
	email = strings.TrimSpace(email)
	if email == "" {
		writeValidationError(w, "invalid request body", map[string][]string{"email": {"email is required"}})
		return "", false
	}
	if err := validate.Email(email); err != nil {
		writeValidationError(w, "invalid request body", map[string][]string{"email": {"email is invalid"}})
		return "", false
	}
	return strings.ToLower(email), true
}

func validRole(role string) bool {
	switch role {
	case roleAdmin, roleAIGovernanceManager, roleRiskAnalyst, roleProjectOwner, roleAuditor:
		return true
	default:
		return false
	}
}

func writeUserProvisionError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, users.ErrEmptyName):
		writeValidationError(w, "invalid request body", map[string][]string{"name": {"name is required"}})
	case errors.Is(err, users.ErrInvalidEmail):
		writeValidationError(w, "invalid request body", map[string][]string{"email": {"email is invalid"}})
	case errors.Is(err, users.ErrInvalidPassword):
		writeValidationError(w, "invalid request body", map[string][]string{"password": {"password must be at least 8 characters and contain letters and digits"}})
	case errors.Is(err, users.ErrEmailTaken):
		writeConflict(w, "email already in use")
	default:
		writeInternal(w)
	}
}

func writeMemberMutationError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrMemberExists):
		writeConflict(w, "user is already a member of this organization")
	case errors.Is(err, ErrLastAdmin):
		writeValidationError(w, "organization must keep at least one admin", map[string][]string{"role": {"cannot remove or demote the last admin"}})
	case errors.Is(err, ErrNotFound):
		writeNotFound(w, "member not found")
	default:
		writeInternal(w)
	}
}

type envelope struct {
	Data any `json:"data"`
	Meta any `json:"meta,omitempty"`
}

type errorEnvelope struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, data any, meta any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(envelope{Data: data, Meta: meta})
}

func writeError(w http.ResponseWriter, status int, code string, message string) {
	writeErrorWithDetails(w, status, code, message, nil)
}

func writeErrorWithDetails(w http.ResponseWriter, status int, code string, message string, details any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errorEnvelope{Error: errorBody{Code: code, Message: message, Details: details}})
}

func writeValidationError(w http.ResponseWriter, message string, details any) {
	writeErrorWithDetails(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", message, details)
}

func writeBadRequestValidationError(w http.ResponseWriter, message string, details any) {
	writeErrorWithDetails(w, http.StatusBadRequest, "VALIDATION_ERROR", message, details)
}

func writeUnauthorized(w http.ResponseWriter, message string) {
	writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", message)
}

func writeForbidden(w http.ResponseWriter, message string) {
	writeError(w, http.StatusForbidden, "FORBIDDEN", message)
}

func writeNotFound(w http.ResponseWriter, message string) {
	writeError(w, http.StatusNotFound, "NOT_FOUND", message)
}

func writeConflict(w http.ResponseWriter, message string) {
	writeError(w, http.StatusConflict, "CONFLICT", message)
}

func writeInternal(w http.ResponseWriter) {
	writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
}
