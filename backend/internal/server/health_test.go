package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type pingFunc func(ctx context.Context) error

func (f pingFunc) Ping(ctx context.Context) error {
	return f(ctx)
}

func TestHealthHandlerHappyPath(t *testing.T) {
	handler := healthHandler(pingFunc(func(ctx context.Context) error {
		return nil
	}), "test-v1")

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	body := decodeBody(t, rec)
	assertKeys(t, body, "data")
	data := body["data"].(map[string]any)
	if data["status"] != "ok" {
		t.Fatalf("body status = %q, want ok", data["status"])
	}
	if data["db"] != "ok" {
		t.Fatalf("body db = %q, want ok", data["db"])
	}
	if data["version"] != "test-v1" {
		t.Fatalf("body version = %q, want test-v1", data["version"])
	}
	if data["time"] == "" {
		t.Fatal("body time is empty")
	}
}

func TestHealthHandlerFailure(t *testing.T) {
	handler := healthHandler(pingFunc(func(ctx context.Context) error {
		return errors.New("boom")
	}), "test-v1")

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}

	body := decodeBody(t, rec)
	assertKeys(t, body, "error")
	errBody := body["error"].(map[string]any)
	if errBody["code"] != string(CodeInternal) {
		t.Fatalf("error.code = %v, want %s", errBody["code"], CodeInternal)
	}
	if errBody["message"] != "service degraded" {
		t.Fatalf("error.message = %v, want service degraded", errBody["message"])
	}
	details := errBody["details"].(map[string]any)
	if details["status"] != "degraded" {
		t.Fatalf("details.status = %q, want degraded", details["status"])
	}
	if details["db"] != "down" {
		t.Fatalf("details.db = %q, want down", details["db"])
	}
}
