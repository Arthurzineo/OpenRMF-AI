package server

import (
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/config"
)

func New(cfg *config.Config, pinger Pinger, version string, logger *slog.Logger, apiRoutes func(chi.Router)) *http.Server {
	r := chi.NewRouter()
	if cfg.MaxRequestBodyBytes > 0 {
		r.Use(LimitRequestBody(cfg.MaxRequestBodyBytes))
	}
	r.Use(middleware.RequestID)
	r.Use(requestLogger(logger))
	r.Use(recoverer(logger))
	r.Use(securityHeadersMiddleware(cfg.AppEnv))
	r.Use(corsMiddleware(cfg.CorsAllowedOrigins))
	r.Use(middleware.Timeout(30 * time.Second))

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		WriteNotFound(w, "not found")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		WriteMethodNotAllowed(w, "method not allowed")
	})
	health := healthHandler(pinger, version)
	r.Get("/health", health)
	r.Route("/api/v1", func(r chi.Router) {
		if apiRoutes != nil {
			apiRoutes(r)
		}
		r.Get("/health", health)
	})

	return &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.AppPort),
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

func recoverer(logger *slog.Logger) func(http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if recovered := recover(); recovered != nil {
					logger.Error(
						"panic recovered",
						"request_id", middleware.GetReqID(r.Context()),
						"method", r.Method,
						"route", safeRoutePattern(r.Context()),
						"panic_type", fmt.Sprintf("%T", recovered),
					)
					WriteInternal(w)
				}
			}()

			next.ServeHTTP(w, r)
		})
	}
}
