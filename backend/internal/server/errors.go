package server

import "net/http"

type ErrorCode string

const (
	CodeValidation                    ErrorCode = "VALIDATION_ERROR"
	CodeUnauthorized                  ErrorCode = "UNAUTHORIZED"
	CodeTokenExpired                  ErrorCode = "TOKEN_EXPIRED"
	CodeForbidden                     ErrorCode = "FORBIDDEN"
	CodeNotFound                      ErrorCode = "NOT_FOUND"
	CodeMethodNotAllowed              ErrorCode = "METHOD_NOT_ALLOWED"
	CodeConflict                      ErrorCode = "CONFLICT"
	CodeRateLimited                   ErrorCode = "RATE_LIMITED"
	CodeNotImplemented                ErrorCode = "NOT_IMPLEMENTED"
	CodeUnsupportedMedia              ErrorCode = "UNSUPPORTED_MEDIA_TYPE"
	CodeBadRequest                    ErrorCode = "BAD_REQUEST"
	CodeFileTooLarge                  ErrorCode = "FILE_TOO_LARGE"
	CodeInvalidReviewStatusTransition ErrorCode = "invalid_review_status_transition"
	CodeInvalidStatusTransition       ErrorCode = "invalid_status_transition"
	CodeInternal                      ErrorCode = "INTERNAL_ERROR"
)

func statusForErrorCode(code ErrorCode) int {
	switch code {
	case CodeValidation:
		return http.StatusUnprocessableEntity
	case CodeUnauthorized, CodeTokenExpired:
		return http.StatusUnauthorized
	case CodeForbidden:
		return http.StatusForbidden
	case CodeNotFound:
		return http.StatusNotFound
	case CodeMethodNotAllowed:
		return http.StatusMethodNotAllowed
	case CodeConflict:
		return http.StatusConflict
	case CodeRateLimited:
		return http.StatusTooManyRequests
	case CodeNotImplemented:
		return http.StatusNotImplemented
	case CodeInternal:
		return http.StatusInternalServerError
	default:
		return http.StatusInternalServerError
	}
}
