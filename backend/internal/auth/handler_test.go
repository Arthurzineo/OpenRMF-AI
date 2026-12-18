package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerBadJSONReturnsValidationEnvelope(t *testing.T) {
	tests := []struct {
		name    string
		handler func(http.ResponseWriter, *http.Request)
		path    string
	}{
		{name: "register", handler: NewHandler(nil).Register, path: "/auth/register"},
		{name: "login", handler: NewHandler(nil).HandleLogin, path: "/auth/login"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, tt.path, strings.NewReader("{"))
			rec := httptest.NewRecorder()

			tt.handler(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusBadRequest, rec.Body.String())
			}

			var payload struct {
				Error struct {
					Code    string   `json:"code"`
					Message string   `json:"message"`
					Details []string `json:"details"`
				} `json:"error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
				t.Fatalf("response is not valid JSON: %v", err)
			}
			if payload.Error.Code != "VALIDATION_ERROR" {
				t.Fatalf("error.code = %q, want VALIDATION_ERROR", payload.Error.Code)
			}
			if payload.Error.Message != "invalid request body" {
				t.Fatalf("error.message = %q, want invalid request body", payload.Error.Message)
			}
			if len(payload.Error.Details) != 1 || payload.Error.Details[0] != "body" {
				t.Fatalf("error.details = %#v, want [body]", payload.Error.Details)
			}
		})
	}
}
