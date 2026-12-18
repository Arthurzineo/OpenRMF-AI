package auth

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/server"
)

type MountOptions struct {
	LoginRateLimit      func(http.Handler) http.Handler
	RegisterRateLimit   func(http.Handler) http.Handler
	DisableRegistration bool
}

func Mount(r chi.Router, service *Service, requireJWT func(http.Handler) http.Handler, options ...MountOptions) {
	handler := NewHandler(service)
	opts := MountOptions{}
	if len(options) > 0 {
		opts = options[0]
	}

	if service != nil && service.enterprise != nil {
		opts.DisableRegistration = true
		login := r.With()
		if opts.LoginRateLimit != nil {
			login = r.With(opts.LoginRateLimit)
		}
		login.Get("/auth/oidc/start", handler.startOIDC)
		login.Get("/auth/oidc/callback", handler.finishOIDC)
	}
	r.Get("/auth/capabilities", func(w http.ResponseWriter, _ *http.Request) {
		server.WriteJSON(w, http.StatusOK, map[string]bool{"public_registration": !opts.DisableRegistration, "enterprise_login": service != nil && service.enterprise != nil}, nil)
	})
	if !opts.DisableRegistration {
		if opts.RegisterRateLimit != nil {
			r.With(opts.RegisterRateLimit).Post("/auth/register", handler.Register)
		} else {
			r.Post("/auth/register", handler.Register)
		}
	}
	if service == nil || service.enterprise == nil {
		if opts.LoginRateLimit != nil {
			r.With(opts.LoginRateLimit).Post("/auth/login", handler.HandleLogin)
		} else {
			r.Post("/auth/login", handler.HandleLogin)
		}
	}
	r.Get("/auth/csrf", handler.HandleCSRF)
	r.Post("/auth/logout", handler.HandleLogout)

	r.Group(func(r chi.Router) {
		r.Use(requireJWT)
		r.Get("/auth/me", handler.HandleMe)
		r.Post("/auth/logout-all", handler.LogoutAll)
		r.Post("/auth/verification/send", handler.SendVerification)
		r.Post("/auth/verification/confirm", handler.ConfirmVerification)
	})
}
