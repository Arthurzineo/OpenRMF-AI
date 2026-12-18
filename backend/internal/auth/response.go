package auth

import (
	"net/http"

	"github.com/openrmf-ai/openrmf-ai-backend/internal/server"
)

func writeJSON(w http.ResponseWriter, status int, data any, meta any) {
	server.WriteJSON(w, status, data, meta)
}

func writeError(w http.ResponseWriter, status int, code server.ErrorCode, message string, details any) {
	server.WriteError(w, status, code, message, details)
}

func writeValidationError(w http.ResponseWriter, message string, details any) {
	server.WriteValidationError(w, message, details)
}

func writeBadRequestValidationError(w http.ResponseWriter, message string, details any) {
	server.WriteBadRequestValidationError(w, message, details)
}

func writeUnauthorized(w http.ResponseWriter, message string) {
	server.WriteUnauthorized(w, message)
}

func writeConflict(w http.ResponseWriter, message string) {
	server.WriteConflict(w, message)
}

func writeInternal(w http.ResponseWriter) {
	server.WriteInternal(w)
}

func WriteJSON(w http.ResponseWriter, status int, data any, meta any) {
	writeJSON(w, status, data, meta)
}

func WriteError(w http.ResponseWriter, status int, code server.ErrorCode, message string, details any) {
	writeError(w, status, code, message, details)
}

func WriteValidationError(w http.ResponseWriter, message string, details any) {
	writeValidationError(w, message, details)
}

func WriteBadRequestValidationError(w http.ResponseWriter, message string, details any) {
	writeBadRequestValidationError(w, message, details)
}

func WriteNotFound(w http.ResponseWriter, message string) {
	server.WriteNotFound(w, message)
}

func WriteUnauthorized(w http.ResponseWriter, message string) {
	writeUnauthorized(w, message)
}

func WriteConflict(w http.ResponseWriter, message string) {
	writeConflict(w, message)
}

func WriteNotImplemented(w http.ResponseWriter, message string, details any) {
	server.WriteNotImplemented(w, message, details)
}

func WriteInternal(w http.ResponseWriter) {
	writeInternal(w)
}
