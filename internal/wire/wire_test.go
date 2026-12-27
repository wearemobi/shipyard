package wire_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/wearemobi/shipyard/internal/core"
	"github.com/wearemobi/shipyard/internal/wire"
)

func TestErrorMapping(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantCode   string
		wantStatus int
	}{
		{name: "nil", err: nil, wantCode: "", wantStatus: http.StatusOK},
		{name: "invalid input", err: core.ErrInvalidInput, wantCode: "INVALID_INPUT", wantStatus: http.StatusBadRequest},
		{name: "not found", err: core.ErrNotFound, wantCode: "NOT_FOUND", wantStatus: http.StatusNotFound},
		{name: "conflict", err: core.ErrConflict, wantCode: "CONFLICT", wantStatus: http.StatusConflict},
		{name: "locked", err: core.ErrLocked, wantCode: "LOCKED", wantStatus: http.StatusServiceUnavailable},
		{name: "no workspace", err: core.ErrNoWorkspace, wantCode: "NO_WORKSPACE", wantStatus: http.StatusInternalServerError},
		{name: "internal", err: errors.New("boom"), wantCode: "INTERNAL", wantStatus: http.StatusInternalServerError},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := wire.ErrorCode(tc.err); got != tc.wantCode {
				t.Fatalf("ErrorCode(%v) = %q, want %q", tc.err, got, tc.wantCode)
			}
			if got := wire.HTTPStatus(tc.err); got != tc.wantStatus {
				t.Fatalf("HTTPStatus(%v) = %d, want %d", tc.err, got, tc.wantStatus)
			}
		})
	}
}
