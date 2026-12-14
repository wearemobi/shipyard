package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wearemobi/shipyard/internal/core"
)

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()

	var stdout, stderr bytes.Buffer
	code := Execute(context.Background(), args, strings.NewReader(""), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// runCLIWithSSH executes the CLI with an injected ssh runner and stdin so
// remote mode can be exercised without a network.
func runCLIWithSSH(t *testing.T, ssh sshRunner, stdin string, args ...string) (int, string, string) {
	t.Helper()

	var stdout, stderr bytes.Buffer
	code := executeWithSSH(context.Background(), args, strings.NewReader(stdin), &stdout, &stderr, ssh)
	return code, stdout.String(), stderr.String()
}

func decodeResponse[T any](t *testing.T, raw string) Response[T] {
	t.Helper()

	var response Response[T]
	if err := json.Unmarshal([]byte(raw), &response); err != nil {
		t.Fatalf("decode response %q: %v", raw, err)
	}
	return response
}

func requireSuccess[T any](t *testing.T, code int, raw, stderr string) T {
	t.Helper()

	if code != 0 {
		t.Fatalf("expected exit code 0, got %d (stderr: %s)", code, stderr)
	}
	response := decodeResponse[T](t, raw)
	if !response.OK {
		t.Fatalf("expected ok response, got %s", raw)
	}
	if response.Data == nil {
		t.Fatalf("expected data payload, got %s", raw)
	}
	return *response.Data
}

func TestCLIInitAndProjectJSON(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	code, stdout, stderr := runCLI(t, "init", "--user", "alice", "--json")
	init := requireSuccess[initResult](t, code, stdout, stderr)
	if init.User != "alice" {
		t.Fatalf("expected init user %q, got %q", "alice", init.User)
	}
	for _, path := range []string{
		filepath.Join(dir, ".shipyard", "config.yaml"),
		filepath.Join(dir, ".shipyard", "shipyard.db"),
	} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("expected workspace artifact %q: %v", path, err)
		}
	}

	code, stdout, stderr = runCLI(t,
		"project", "create", "shipyard",
		"--name", "ShipYard",
		"--repo", "https://example.com/shipyard.git",
		"--namespace", "core",
		"--json",
	)
	created := requireSuccess[core.Project](t, code, stdout, stderr)
	if created.Key != "PROJ-001" {
		t.Fatalf("expected key PROJ-001, got %q", created.Key)
	}
	if created.Slug != "shipyard" {
		t.Fatalf("expected slug shipyard, got %q", created.Slug)
	}
	if created.Status != "active" {
		t.Fatalf("expected status active, got %q", created.Status)
	}
	if created.Version != 1 {
		t.Fatalf("expected version 1, got %d", created.Version)
	}
	if created.Author != "alice" {
		t.Fatalf("expected author alice, got %q", created.Author)
	}

	code, stdout, stderr = runCLI(t, "project", "list", "--json")
	projects := requireSuccess[[]core.Project](t, code, stdout, stderr)
	if len(projects) != 1 {
		t.Fatalf("expected 1 project, got %d", len(projects))
	}
	if projects[0].Key != created.Key {
		t.Fatalf("expected listed key %q, got %q", created.Key, projects[0].Key)
	}

	code, stdout, stderr = runCLI(t, "project", "show", "shipyard", "--json")
	shown := requireSuccess[core.Project](t, code, stdout, stderr)
	if shown.Key != created.Key {
		t.Fatalf("expected shown key %q, got %q", created.Key, shown.Key)
	}

	code, stdout, stderr = runCLI(t,
		"project", "update", "shipyard",
		"--name", "ShipYard Core",
		"--status", "paused",
		"--if-version", "1",
		"--json",
	)
	updated := requireSuccess[core.Project](t, code, stdout, stderr)
	if updated.Title != "ShipYard Core" {
		t.Fatalf("expected updated title %q, got %q", "ShipYard Core", updated.Title)
	}
	if updated.Status != "paused" {
		t.Fatalf("expected updated status %q, got %q", "paused", updated.Status)
	}
	if updated.Version != 2 {
		t.Fatalf("expected updated version 2, got %d", updated.Version)
	}
	if updated.Slug != created.Slug {
		t.Fatalf("expected slug %q to be preserved, got %q", created.Slug, updated.Slug)
	}
}

func TestCLIErrorExitCodes(t *testing.T) {
	t.Run("no workspace", func(t *testing.T) {
		t.Chdir(t.TempDir())

		code, stdout, _ := runCLI(t, "project", "list", "--json")
		if code != 2 {
			t.Fatalf("expected exit code 2, got %d", code)
		}
		response := decodeResponse[struct{}](t, stdout)
		if response.OK || response.Error == nil {
			t.Fatalf("expected error response, got %s", stdout)
		}
		if response.Error.Code != "NO_WORKSPACE" {
			t.Fatalf("expected NO_WORKSPACE, got %q", response.Error.Code)
		}
	})

	t.Run("not found", func(t *testing.T) {
		t.Chdir(t.TempDir())
		if code, _, stderr := runCLI(t, "init", "--user", "alice"); code != 0 {
			t.Fatalf("expected init exit code 0, got %d (stderr: %s)", code, stderr)
		}

		code, stdout, _ := runCLI(t, "project", "show", "unknown", "--json")
		if code != 3 {
			t.Fatalf("expected exit code 3, got %d", code)
		}
		response := decodeResponse[struct{}](t, stdout)
		if response.OK || response.Error == nil {
			t.Fatalf("expected error response, got %s", stdout)
		}
		if response.Error.Code != "NOT_FOUND" {
			t.Fatalf("expected NOT_FOUND, got %q", response.Error.Code)
		}
	})

	t.Run("invalid input", func(t *testing.T) {
		t.Chdir(t.TempDir())
		if code, _, stderr := runCLI(t, "init", "--user", "alice"); code != 0 {
			t.Fatalf("expected init exit code 0, got %d (stderr: %s)", code, stderr)
		}

		code, stdout, _ := runCLI(t, "project", "create", "shipyard", "--json")
		if code != 2 {
			t.Fatalf("expected exit code 2, got %d", code)
		}
		response := decodeResponse[struct{}](t, stdout)
		if response.OK || response.Error == nil {
			t.Fatalf("expected error response, got %s", stdout)
		}
		if response.Error.Code != "INVALID_INPUT" {
			t.Fatalf("expected INVALID_INPUT, got %q", response.Error.Code)
		}
	})
}
