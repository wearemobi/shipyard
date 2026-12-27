package remotehttp

import (
	"errors"
	"net/http"
	"testing"

	"github.com/wearemobi/shipyard/internal/core"
	"github.com/wearemobi/shipyard/internal/wire"
)

func TestNewRejectsUnsupportedScheme(t *testing.T) {
	if _, err := New(core.RemoteTarget{Scheme: core.RemoteSchemeSSH, Host: "host", Path: "/ws"}, "alice"); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("New(ssh) error = %v, want ErrInvalidInput", err)
	}
}

func TestNewBaseURL(t *testing.T) {
	client, err := New(core.RemoteTarget{
		Scheme: core.RemoteSchemeHTTPS,
		Host:   "api.example.com",
		Port:   "8443",
		Path:   "/prefix",
	}, " alice ")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if client.baseURL != "https://api.example.com:8443/prefix" {
		t.Fatalf("baseURL = %q", client.baseURL)
	}
	if client.actor != "alice" {
		t.Fatalf("actor = %q", client.actor)
	}
	if got := client.requestURL("/api/v1/projects", nil); got != "https://api.example.com:8443/prefix/api/v1/projects" {
		t.Fatalf("requestURL = %q", got)
	}
}

func TestRemoteStatusErrorMapping(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		body       *wire.ErrorBody
		wantTarget error
	}{
		{name: "invalid input", body: &wire.ErrorBody{Code: "INVALID_INPUT", Message: "bad"}, wantTarget: core.ErrInvalidInput},
		{name: "not found", body: &wire.ErrorBody{Code: "NOT_FOUND", Message: "missing"}, wantTarget: core.ErrNotFound},
		{name: "conflict", body: &wire.ErrorBody{Code: "CONFLICT", Message: "conflict"}, wantTarget: core.ErrConflict},
		{name: "locked", body: &wire.ErrorBody{Code: "LOCKED", Message: "busy"}, wantTarget: core.ErrLocked},
		{name: "no workspace", body: &wire.ErrorBody{Code: "NO_WORKSPACE", Message: "none"}, wantTarget: core.ErrNoWorkspace},
		{name: "status fallback bad request", status: http.StatusBadRequest, wantTarget: core.ErrInvalidInput},
		{name: "status fallback not found", status: http.StatusNotFound, wantTarget: core.ErrNotFound},
		{name: "status fallback conflict", status: http.StatusConflict, wantTarget: core.ErrConflict},
		{name: "status fallback unavailable", status: http.StatusServiceUnavailable, wantTarget: core.ErrLocked},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := remoteStatusError(tc.status, tc.body)
			if !errors.Is(err, tc.wantTarget) {
				t.Fatalf("remoteStatusError(%d, %+v) = %v, want errors.Is(..., %v)", tc.status, tc.body, err, tc.wantTarget)
			}
		})
	}
}
