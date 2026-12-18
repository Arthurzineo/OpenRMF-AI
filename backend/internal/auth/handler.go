package auth

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/openrmf-ai/openrmf-ai-backend/internal/users"
)

const registrationCouldNotBeCompletedMessage = "registration could not be completed"

type Handler struct {
	service *Service
}

type RegisterRequest struct {
	Name             string `json:"name"`
	Email            string `json:"email"`
	Password         string `json:"password"`
	OrganizationName string `json:"organization_name"`
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type registerResponse struct {
	UserID         string `json:"user_id"`
	OrganizationID string `json:"organization_id"`
}

type loginResponse struct {
	AccessToken   string                      `json:"access_token"`
	TokenType     string                      `json:"token_type"`
	ExpiresIn     int                         `json:"expires_in"`
	User          loginUserResponse           `json:"user"`
	Organizations []loginOrganizationResponse `json:"organizations"`
}

type loginUserResponse struct {
	Verified  bool   `json:"email_verified,omitempty"`
	CanVerify bool   `json:"can_verify,omitempty"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	Email     string `json:"email"`
}

type loginOrganizationResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

type meResponse struct {
	User          loginUserResponse           `json:"user"`
	Organizations []loginOrganizationResponse `json:"organizations"`
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req RegisterRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&req); err != nil {
		writeBadRequestValidationError(w, "invalid request body", []string{"body"})
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeBadRequestValidationError(w, "invalid request body", []string{"body"})
		return
	}

	if fields := validateRegisterRequest(req); len(fields) > 0 {
		writeValidationError(w, "invalid request body", fields)
		return
	}

	result, err := h.service.Register(r.Context(), req.Name, req.Email, req.Password, req.OrganizationName)
	if err != nil {
		switch {
		case errors.Is(err, ErrEmailTaken):
			writeConflict(w, registrationCouldNotBeCompletedMessage)
		case errors.Is(err, users.ErrEmptyName):
			writeValidationError(w, "invalid request body", []string{"name"})
		case errors.Is(err, users.ErrInvalidEmail):
			writeValidationError(w, "invalid request body", []string{"email"})
		case errors.Is(err, users.ErrInvalidPassword):
			writeValidationError(w, "invalid request body", []string{"password"})
		case errors.Is(err, ErrOrganizationNameRequired):
			writeValidationError(w, "invalid request body", []string{"organization_name"})
		default:
			writeInternal(w)
		}
		return
	}

	if !h.setSessionCookies(w, result.Token, result.ExpiresIn) {
		writeInternal(w)
		return
	}

	writeJSON(w, http.StatusCreated, registerResponse{
		UserID:         result.User.ID.String(),
		OrganizationID: result.Organization.ID.String(),
	}, nil)
}

func (h *Handler) HandleLogin(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&req); err != nil {
		writeBadRequestValidationError(w, "invalid request body", []string{"body"})
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeBadRequestValidationError(w, "invalid request body", []string{"body"})
		return
	}

	if fields := validateLoginRequest(req); len(fields) > 0 {
		writeValidationError(w, "invalid request body", fields)
		return
	}

	result, err := h.service.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		if errors.Is(err, users.ErrInvalidCredentials) || errors.Is(err, users.ErrInactive) {
			writeUnauthorized(w, "invalid credentials")
			return
		}
		writeInternal(w)
		return
	}

	if !h.setSessionCookies(w, result.Token, result.ExpiresIn) {
		writeInternal(w)
		return
	}

	orgs := make([]loginOrganizationResponse, 0, len(result.Organizations))
	for _, org := range result.Organizations {
		orgs = append(orgs, loginOrganizationResponse{
			ID:   org.ID.String(),
			Name: org.Name,
			Role: org.Role,
		})
	}

	writeJSON(w, http.StatusOK, loginResponse{
		AccessToken: result.Token,
		TokenType:   "Bearer",
		ExpiresIn:   result.ExpiresIn,
		User: loginUserResponse{
			ID:        result.User.ID.String(),
			Name:      result.User.Name,
			Email:     result.User.Email,
			Verified:  result.User.EmailVerified,
			CanVerify: h.service.mailer != nil,
		},
		Organizations: orgs,
	}, nil)
}

func (h *Handler) HandleLogout(w http.ResponseWriter, r *http.Request) {
	h.clearSessionCookies(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) HandleCSRF(w http.ResponseWriter, r *http.Request) {
	if !h.setCSRFCookie(w, h.service.TokenTTLSeconds()) {
		writeInternal(w)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) HandleMe(w http.ResponseWriter, r *http.Request) {
	userID, ok := UserIDFrom(r.Context())
	if !ok {
		writeUnauthorized(w, "invalid or missing token")
		return
	}

	result, err := h.service.Me(r.Context(), userID)
	if err != nil {
		if errors.Is(err, users.ErrInactive) || errors.Is(err, users.ErrNotFound) {
			writeUnauthorized(w, "invalid or inactive user")
			return
		}
		writeInternal(w)
		return
	}

	orgs := make([]loginOrganizationResponse, 0, len(result.Organizations))
	for _, org := range result.Organizations {
		orgs = append(orgs, loginOrganizationResponse{
			ID:   org.ID.String(),
			Name: org.Name,
			Role: org.Role,
		})
	}

	writeJSON(w, http.StatusOK, meResponse{
		User: loginUserResponse{
			ID:        result.User.ID.String(),
			Name:      result.User.Name,
			Email:     result.User.Email,
			Verified:  result.User.EmailVerified,
			CanVerify: h.service.mailer != nil,
		},
		Organizations: orgs,
	}, nil)
}

func (h *Handler) setSessionCookies(w http.ResponseWriter, token string, expiresIn int) bool {
	secure := h.service.CookieSecure()
	expires := time.Now().Add(time.Duration(expiresIn) * time.Second)
	http.SetCookie(w, &http.Cookie{
		Name:     AuthTokenCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   expiresIn,
		Expires:  expires,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
	})

	return h.setCSRFCookie(w, expiresIn)
}

func (h *Handler) setCSRFCookie(w http.ResponseWriter, expiresIn int) bool {
	csrfToken, err := newCSRFToken()
	if err != nil {
		return false
	}

	secure := h.service.CookieSecure()
	expires := time.Now().Add(time.Duration(expiresIn) * time.Second)
	http.SetCookie(w, &http.Cookie{
		Name:     CSRFCookieName,
		Value:    csrfToken,
		Path:     "/",
		MaxAge:   expiresIn,
		Expires:  expires,
		HttpOnly: false,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
	})
	return true
}

func (h *Handler) clearSessionCookies(w http.ResponseWriter) {
	secure := h.service.CookieSecure()
	for _, name := range []string{AuthTokenCookieName, CSRFCookieName} {
		http.SetCookie(w, &http.Cookie{
			Name:     name,
			Value:    "",
			Path:     "/",
			MaxAge:   -1,
			Expires:  time.Unix(0, 0),
			HttpOnly: name == AuthTokenCookieName,
			Secure:   secure,
			SameSite: http.SameSiteStrictMode,
		})
	}
}

func newCSRFToken() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw[:]), nil
}

func validateRegisterRequest(req RegisterRequest) []string {
	var fields []string
	if strings.TrimSpace(req.Name) == "" {
		fields = append(fields, "name")
	}
	if strings.TrimSpace(req.Email) == "" {
		fields = append(fields, "email")
	}
	if req.Password == "" {
		fields = append(fields, "password")
	}
	if strings.TrimSpace(req.OrganizationName) == "" {
		fields = append(fields, "organization_name")
	}
	return fields
}

func validateLoginRequest(req LoginRequest) []string {
	var fields []string
	if strings.TrimSpace(req.Email) == "" {
		fields = append(fields, "email")
	}
	if req.Password == "" {
		fields = append(fields, "password")
	}
	return fields
}

func (h *Handler) LogoutAll(w http.ResponseWriter, r *http.Request) {
	id, ok := UserIDFrom(r.Context())
	if !ok {
		writeUnauthorized(w, "login required")
		return
	}
	if err := h.service.revokeSessions(r.Context(), id); err != nil {
		writeInternal(w)
		return
	}
	h.HandleLogout(w, r)
}
