package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWriteJSONDataOnly(t *testing.T) {
	rec := httptest.NewRecorder()

	WriteJSON(rec, http.StatusOK, map[string]string{"status": "ok"}, nil)

	assertStatus(t, rec, http.StatusOK)
	assertContentType(t, rec)
	body := decodeBody(t, rec)
	assertKeys(t, body, "data")
	data := body["data"].(map[string]any)
	if data["status"] != "ok" {
		t.Fatalf("data.status = %v, want ok", data["status"])
	}
}

func TestWriteJSONWithMeta(t *testing.T) {
	rec := httptest.NewRecorder()

	WriteJSON(rec, http.StatusOK, []string{"item"}, map[string]int{"page": 1})

	assertStatus(t, rec, http.StatusOK)
	body := decodeBody(t, rec)
	assertKeys(t, body, "data", "meta")
	data := body["data"].([]any)
	if data[0] != "item" {
		t.Fatalf("data[0] = %v, want item", data[0])
	}
	meta := body["meta"].(map[string]any)
	if meta["page"] != float64(1) {
		t.Fatalf("meta.page = %v, want 1", meta["page"])
	}
}

func TestWriteErrorWithDetails(t *testing.T) {
	rec := httptest.NewRecorder()

	WriteError(rec, http.StatusUnprocessableEntity, CodeValidation, "invalid input", []string{"name required"})

	assertStatus(t, rec, http.StatusUnprocessableEntity)
	assertContentType(t, rec)
	body := decodeBody(t, rec)
	assertKeys(t, body, "error")
	errBody := body["error"].(map[string]any)
	assertKeys(t, errBody, "code", "message", "details")
	if errBody["code"] != string(CodeValidation) {
		t.Fatalf("error.code = %v, want %s", errBody["code"], CodeValidation)
	}
	if errBody["message"] != "invalid input" {
		t.Fatalf("error.message = %v, want invalid input", errBody["message"])
	}
	details := errBody["details"].([]any)
	if details[0] != "name required" {
		t.Fatalf("error.details[0] = %v, want name required", details[0])
	}
}

func TestWriteErrorWithoutDetails(t *testing.T) {
	rec := httptest.NewRecorder()

	WriteError(rec, http.StatusNotFound, CodeNotFound, "not found", nil)

	assertStatus(t, rec, http.StatusNotFound)
	body := decodeBody(t, rec)
	assertKeys(t, body, "error")
	errBody := body["error"].(map[string]any)
	assertKeys(t, errBody, "code", "message")
	if errBody["code"] != string(CodeNotFound) {
		t.Fatalf("error.code = %v, want %s", errBody["code"], CodeNotFound)
	}
	if errBody["message"] != "not found" {
		t.Fatalf("error.message = %v, want not found", errBody["message"])
	}
}

func TestErrorConvenienceWriters(t *testing.T) {
	tests := []struct {
		name string
		fn   func(http.ResponseWriter)
		want int
		code ErrorCode
	}{
		{"validation", func(w http.ResponseWriter) { WriteValidationError(w, "invalid", nil) }, http.StatusUnprocessableEntity, CodeValidation},
		{"bad request validation", func(w http.ResponseWriter) { WriteBadRequestValidationError(w, "invalid json", nil) }, http.StatusBadRequest, CodeValidation},
		{"not found", func(w http.ResponseWriter) { WriteNotFound(w, "missing") }, http.StatusNotFound, CodeNotFound},
		{"method not allowed", func(w http.ResponseWriter) { WriteMethodNotAllowed(w, "method not allowed") }, http.StatusMethodNotAllowed, CodeMethodNotAllowed},
		{"unauthorized", func(w http.ResponseWriter) { WriteUnauthorized(w, "login required") }, http.StatusUnauthorized, CodeUnauthorized},
		{"forbidden", func(w http.ResponseWriter) { WriteForbidden(w, "denied") }, http.StatusForbidden, CodeForbidden},
		{"conflict", func(w http.ResponseWriter) { WriteConflict(w, "exists") }, http.StatusConflict, CodeConflict},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			tt.fn(rec)

			assertStatus(t, rec, tt.want)
			body := decodeBody(t, rec)
			errBody := body["error"].(map[string]any)
			if errBody["code"] != string(tt.code) {
				t.Fatalf("error.code = %v, want %s", errBody["code"], tt.code)
			}
		})
	}
}

func assertStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d", rec.Code, want)
	}
}

func assertContentType(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want application/json; charset=utf-8", got)
	}
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()

	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("response is not valid JSON: %v", err)
	}
	return body
}

func assertKeys(t *testing.T, got map[string]any, want ...string) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("keys = %v, want %v", got, want)
	}
	for _, key := range want {
		if _, ok := got[key]; !ok {
			t.Fatalf("missing key %q in %v", key, got)
		}
	}
}
