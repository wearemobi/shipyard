// Package wire contains the JSON envelope and error-code mapping shared by
// the CLI and the HTTP API.
package wire

import (
	"errors"
	"net/http"

	"github.com/wearemobi/shipyard/internal/core"
)

// Response is the stable JSON envelope used by the CLI --json output and the
// HTTP API.
type Response[T any] struct {
	OK    bool       `json:"ok"`
	Data  *T         `json:"data,omitempty"`
	Error *ErrorBody `json:"error,omitempty"`
}

// ErrorBody describes a failure with a stable code and readable message.
type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ErrorCode maps domain errors to their stable error code.
func ErrorCode(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, core.ErrInvalidInput):
		return "INVALID_INPUT"
	case errors.Is(err, core.ErrNoWorkspace):
		return "NO_WORKSPACE"
	case errors.Is(err, core.ErrNotFound):
		return "NOT_FOUND"
	case errors.Is(err, core.ErrConflict):
		return "CONFLICT"
	case errors.Is(err, core.ErrLocked):
		return "LOCKED"
	default:
		return "INTERNAL"
	}
}

// HTTPStatus maps domain errors to HTTP status codes for the API.
func HTTPStatus(err error) int {
	switch {
	case err == nil:
		return http.StatusOK
	case errors.Is(err, core.ErrInvalidInput):
		return http.StatusBadRequest
	case errors.Is(err, core.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, core.ErrConflict):
		return http.StatusConflict
	case errors.Is(err, core.ErrLocked):
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}
