package server

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/config"
)

func TestNewResponds404UnderAPIV1(t *testing.T) {
	cfg := &config.Config{AppPort: 8080}
	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	srv := New(cfg, pingFunc(func(ctx context.Context) error {
		return nil
	}), "test-v1", logger, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/nonexistent", nil)
	rec := httptest.NewRecorder()

	srv.Handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}

	body := decodeBody(t, rec)
	assertKeys(t, body, "error")
	errBody := body["error"].(map[string]any)
	if errBody["code"] != string(CodeNotFound) {
		t.Fatalf("error.code = %v, want %s", errBody["code"], CodeNotFound)
	}
}

func TestLimitRequestBodyBoundsRouterRequests(t *testing.T) {
	const limit = int64(8)
	cfg := &config.Config{AppPort: 8080, MaxRequestBodyBytes: limit}
	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	srv := New(cfg, pingFunc(func(ctx context.Context) error { return nil }), "test-v1", logger, func(r chi.Router) {
		r.Post("/body", func(w http.ResponseWriter, r *http.Request) {
			if _, err := io.ReadAll(r.Body); err != nil {
				http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
	})

	for _, test := range []struct {
		name string
		body string
		want int
	}{
		{name: "normal request", body: "12345678", want: http.StatusNoContent},
		{name: "oversized request", body: "123456789", want: http.StatusRequestEntityTooLarge},
	} {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/body", strings.NewReader(test.body))
			rec := httptest.NewRecorder()
			srv.Handler.ServeHTTP(rec, req)
			if rec.Code != test.want {
				t.Fatalf("status = %d, want %d", rec.Code, test.want)
			}
		})
	}
}

func TestNewResponds405WithErrorEnvelope(t *testing.T) {
	cfg := &config.Config{AppPort: 8080}
	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	srv := New(cfg, pingFunc(func(ctx context.Context) error {
		return nil
	}), "test-v1", logger, func(r chi.Router) {
		r.Get("/items", func(w http.ResponseWriter, r *http.Request) {
			WriteJSON(w, http.StatusOK, map[string]string{"ok": "true"}, nil)
		})
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/items", nil)
	rec := httptest.NewRecorder()

	srv.Handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}

	body := decodeBody(t, rec)
	errBody := body["error"].(map[string]any)
	if errBody["code"] != string(CodeMethodNotAllowed) {
		t.Fatalf("error.code = %v, want %s", errBody["code"], CodeMethodNotAllowed)
	}
}

func TestNewMountsHealthAtRootAndAPIV1(t *testing.T) {
	cfg := &config.Config{AppPort: 8080}
	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	srv := New(cfg, pingFunc(func(ctx context.Context) error {
		return nil
	}), "test-v1", logger, nil)

	rootReq := httptest.NewRequest(http.MethodGet, "/health", nil)
	rootRec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rootRec, rootReq)

	if rootRec.Code != http.StatusOK {
		t.Fatalf("root status = %d, want %d", rootRec.Code, http.StatusOK)
	}

	apiReq := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	apiRec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(apiRec, apiReq)

	if apiRec.Code != http.StatusOK {
		t.Fatalf("api status = %d, want %d", apiRec.Code, http.StatusOK)
	}
}

func TestNewAllowsAPIRoutesToRegisterMiddlewareBeforeRoutes(t *testing.T) {
	cfg := &config.Config{AppPort: 8080}
	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))

	srv := New(cfg, pingFunc(func(ctx context.Context) error {
		return nil
	}), "test-v1", logger, func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-API-Middleware", "applied")
				next.ServeHTTP(w, r)
			})
		})
		r.Get("/middleware-probe", func(w http.ResponseWriter, r *http.Request) {
			WriteJSON(w, http.StatusOK, map[string]string{"ok": "true"}, nil)
		})
	})

	probeReq := httptest.NewRequest(http.MethodGet, "/api/v1/middleware-probe", nil)
	probeRec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(probeRec, probeReq)

	if probeRec.Code != http.StatusOK {
		t.Fatalf("probe status = %d, want %d", probeRec.Code, http.StatusOK)
	}
	if got := probeRec.Header().Get("X-API-Middleware"); got != "applied" {
		t.Fatalf("X-API-Middleware = %q, want applied", got)
	}

	healthReq := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	healthRec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(healthRec, healthReq)

	if healthRec.Code != http.StatusOK {
		t.Fatalf("health status = %d, want %d", healthRec.Code, http.StatusOK)
	}
}

func TestNewAddsCorsHeadersForAllowedOrigin(t *testing.T) {
	cfg := &config.Config{
		AppPort: 8080,
		CorsAllowedOrigins: []string{
			"http://localhost:5173",
		},
	}
	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	srv := New(cfg, pingFunc(func(ctx context.Context) error {
		return nil
	}), "test-v1", logger, nil)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	rec := httptest.NewRecorder()

	srv.Handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want http://localhost:5173", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Headers"); !strings.Contains(got, "Authorization") {
		t.Fatalf("Access-Control-Allow-Headers = %q, want Authorization", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Headers"); !strings.Contains(got, "X-CSRF-Token") {
		t.Fatalf("Access-Control-Allow-Headers = %q, want X-CSRF-Token", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Headers"); !strings.Contains(got, "Idempotency-Key") {
		t.Fatalf("Access-Control-Allow-Headers = %q, want Idempotency-Key", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Fatalf("Access-Control-Allow-Credentials = %q, want true", got)
	}
	if got := rec.Header().Get("Access-Control-Expose-Headers"); !strings.Contains(got, "X-CSRF-Token") {
		t.Fatalf("Access-Control-Expose-Headers = %q, want X-CSRF-Token", got)
	}
}

func TestNewAddsSecurityHeaders(t *testing.T) {
	cfg := &config.Config{AppPort: 8080, AppEnv: "production"}
	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	srv := New(cfg, pingFunc(func(ctx context.Context) error {
		return nil
	}), "test-v1", logger, nil)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()

	srv.Handler.ServeHTTP(rec, req)

	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if got := rec.Header().Get("Referrer-Policy"); got != "strict-origin-when-cross-origin" {
		t.Fatalf("Referrer-Policy = %q, want strict-origin-when-cross-origin", got)
	}
	if got := rec.Header().Get("Content-Security-Policy"); !strings.Contains(got, "default-src 'none'") {
		t.Fatalf("Content-Security-Policy = %q, want restrictive default-src", got)
	}
	if got := rec.Header().Get("Strict-Transport-Security"); !strings.Contains(got, "max-age=31536000") {
		t.Fatalf("Strict-Transport-Security = %q, want max-age=31536000", got)
	}
}

func TestNewHandlesCorsPreflightForAllowedOrigin(t *testing.T) {
	cfg := &config.Config{
		AppPort: 8080,
		CorsAllowedOrigins: []string{
			"http://localhost:5173",
		},
	}
	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	srv := New(cfg, pingFunc(func(ctx context.Context) error {
		return nil
	}), "test-v1", logger, nil)

	req := httptest.NewRequest(http.MethodOptions, "/api/v1/auth/login", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	req.Header.Set("Access-Control-Request-Method", http.MethodPost)
	rec := httptest.NewRecorder()

	srv.Handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want http://localhost:5173", got)
	}
}

func TestRequestLoggerWritesInfoLine(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		WriteNotFound(w, "not found")
	})
	handler := middleware.RequestID(requestLogger(logger)(next))

	req := httptest.NewRequest(http.MethodGet, "/missing", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	got := buf.String()
	if id := rec.Header().Get("X-Request-ID"); id == "" || !strings.Contains(got, id) {
		t.Fatal("missing request correlation")
	}
	if !strings.Contains(got, "method=GET") {
		t.Fatalf("log line = %q, want method=GET", got)
	}
	if !strings.Contains(got, "status=404") {
		t.Fatalf("log line = %q, want status=404", got)
	}
}

func TestRequestLoggerDoesNotLogAuthBodyOrAuthorization(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	handler := middleware.RequestID(requestLogger(logger)(next))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"ada@example.com","password":"Sup3rSecret!"}`))
	req.Header.Set("Authorization", "Bearer secret-token")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	got := buf.String()
	for _, forbidden := range []string{"Sup3rSecret!", "password", "secret-token", "Authorization", "authorization"} {
		if strings.Contains(got, forbidden) {
			t.Fatalf("request log leaked %q: %s", forbidden, got)
		}
	}
}

func TestRequestLoggerUsesRouteTemplateInsteadOfResourceIdentifier(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	r := chi.NewRouter()
	r.Use(requestLogger(logger))
	r.Get("/organizations/{id}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	id := "11111111-1111-4111-8111-111111111111"
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/organizations/"+id, nil))
	if strings.Contains(buf.String(), id) || !strings.Contains(buf.String(), "/organizations/{id}") {
		t.Fatalf("unsafe request log: %s", buf.String())
	}
}

func TestRecovererTurnsPanicInto500(t *testing.T) {
	r := chi.NewRouter()
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	r.Use(middleware.RequestID)
	r.Use(recoverer(logger))
	r.Get("/panic", func(w http.ResponseWriter, r *http.Request) {
		panic("boom password=secret-token")
	})

	req := httptest.NewRequest(http.MethodGet, "/panic", nil)
	rec := httptest.NewRecorder()

	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}

	body := decodeBody(t, rec)
	assertKeys(t, body, "error")
	errBody := body["error"].(map[string]any)
	if errBody["code"] != string(CodeInternal) {
		t.Fatalf("error.code = %v, want %s", errBody["code"], CodeInternal)
	}
	if errBody["message"] != "internal server error" {
		t.Fatalf("error.message = %v, want internal server error", errBody["message"])
	}
	if strings.Contains(rec.Body.String(), "boom") || strings.Contains(rec.Body.String(), "secret-token") {
		t.Fatalf("response body leaked panic value: %q", rec.Body.String())
	}
	got := buf.String()
	for _, forbidden := range []string{"boom", "password", "secret-token"} {
		if strings.Contains(got, forbidden) {
			t.Fatalf("panic log leaked %q: %s", forbidden, got)
		}
	}
}
