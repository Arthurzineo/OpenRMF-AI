package server

import (
	"encoding/json"
	"net/http"
)

type Envelope[T any] struct {
	Data T   `json:"data"`
	Meta any `json:"meta,omitempty"`
}

type errorEnvelope struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code    ErrorCode `json:"code"`
	Message string    `json:"message"`
	Details any       `json:"details,omitempty"`
}

func WriteJSON(w http.ResponseWriter, status int, data any, meta any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(Envelope[any]{
		Data: data,
		Meta: meta,
	})
}

func WriteError(w http.ResponseWriter, status int, code ErrorCode, message string, details any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errorEnvelope{
		Error: errorBody{
			Code:    code,
			Message: message,
			Details: details,
		},
	})
}

func WriteValidationError(w http.ResponseWriter, message string, details any) {
	WriteError(w, statusForErrorCode(CodeValidation), CodeValidation, message, details)
}

func WriteBadRequestValidationError(w http.ResponseWriter, message string, details any) {
	WriteError(w, http.StatusBadRequest, CodeValidation, message, details)
}

func WriteNotFound(w http.ResponseWriter, message string) {
	WriteError(w, statusForErrorCode(CodeNotFound), CodeNotFound, message, nil)
}

func WriteMethodNotAllowed(w http.ResponseWriter, message string) {
	WriteError(w, statusForErrorCode(CodeMethodNotAllowed), CodeMethodNotAllowed, message, nil)
}

func WriteUnauthorized(w http.ResponseWriter, message string) {
	WriteError(w, statusForErrorCode(CodeUnauthorized), CodeUnauthorized, message, nil)
}

func WriteForbidden(w http.ResponseWriter, message string) {
	WriteError(w, statusForErrorCode(CodeForbidden), CodeForbidden, message, nil)
}

func WriteConflict(w http.ResponseWriter, message string) {
	WriteError(w, statusForErrorCode(CodeConflict), CodeConflict, message, nil)
}

func WriteNotImplemented(w http.ResponseWriter, message string, details any) {
	WriteError(w, statusForErrorCode(CodeNotImplemented), CodeNotImplemented, message, details)
}

func WriteInternal(w http.ResponseWriter) {
	WriteError(w, statusForErrorCode(CodeInternal), CodeInternal, "internal server error", nil)
}
