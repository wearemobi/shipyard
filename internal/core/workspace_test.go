package core_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/wearemobi/shipyard/internal/core"
)

func TestWorkspaceDiscoveryAndUser(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "project", "internal", "pkg")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}

	workspace, err := core.InitWorkspace(root, "alice")
	if err != nil {
		t.Fatalf("InitWorkspace() error = %v", err)
	}
	if workspace.RootDir != root {
		t.Errorf("RootDir = %q, want %q", workspace.RootDir, root)
	}
	if workspace.User != "alice" {
		t.Errorf("User = %q, want %q", workspace.User, "alice")
	}
	for _, path := range []string{workspace.ConfigPath, workspace.DBPath} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("Stat(%q) error = %v", path, err)
		}
	}

	discovered, err := core.DiscoverWorkspace(nested)
	if err != nil {
		t.Fatalf("DiscoverWorkspace() error = %v", err)
	}
	if discovered.RootDir != root {
		t.Errorf("discovered RootDir = %q, want %q", discovered.RootDir, root)
	}
	if discovered.User != "alice" {
		t.Errorf("discovered User = %q, want %q", discovered.User, "alice")
	}
	if discovered.DBPath != workspace.DBPath {
		t.Errorf("discovered DBPath = %q, want %q", discovered.DBPath, workspace.DBPath)
	}
	if discovered.ConfigPath != workspace.ConfigPath {
		t.Errorf("discovered ConfigPath = %q, want %q", discovered.ConfigPath, workspace.ConfigPath)
	}

	outside := t.TempDir()
	_, err = core.DiscoverWorkspace(outside)
	if !errors.Is(err, core.ErrNoWorkspace) {
		t.Errorf("DiscoverWorkspace(outside) error = %v, want ErrNoWorkspace", err)
	}

	t.Setenv("SY_USER", "carol")
	userTests := []struct {
		name string
		flag string
		env  string
		ws   *core.Workspace
		want string
	}{
		{name: "flag wins", flag: "bob", env: "carol", ws: discovered, want: "bob"},
		{name: "env beats config", flag: "", env: "carol", ws: discovered, want: "carol"},
		{name: "config fallback", flag: "", env: "", ws: discovered, want: "alice"},
		{name: "nil workspace", flag: "", env: "", ws: nil, want: ""},
	}

	for _, testCase := range userTests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Setenv("SY_USER", testCase.env)
			if got := core.ResolveUser(testCase.flag, testCase.ws); got != testCase.want {
				t.Errorf("ResolveUser() = %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestInitWorkspaceRejectsEmptyDirectory(t *testing.T) {
	t.Parallel()

	_, err := core.InitWorkspace("", "alice")
	if !errors.Is(err, core.ErrInvalidInput) {
		t.Errorf("InitWorkspace(empty) error = %v, want ErrInvalidInput", err)
	}

	_, err = core.DiscoverWorkspace("")
	if !errors.Is(err, core.ErrInvalidInput) {
		t.Errorf("DiscoverWorkspace(empty) error = %v, want ErrInvalidInput", err)
	}
}

func TestDiscoverWorkspaceSYDirOverride(t *testing.T) {
	root := t.TempDir()
	if _, err := core.InitWorkspace(root, "alice"); err != nil {
		t.Fatalf("InitWorkspace() error = %v", err)
	}

	outside := t.TempDir()

	t.Run("valid SY_DIR discovers workspace from unrelated directory", func(t *testing.T) {
		t.Setenv("SY_DIR", root)

		discovered, err := core.DiscoverWorkspace(outside)
		if err != nil {
			t.Fatalf("DiscoverWorkspace() error = %v", err)
		}
		if discovered.RootDir != root {
			t.Errorf("RootDir = %q, want %q", discovered.RootDir, root)
		}
		if discovered.User != "alice" {
			t.Errorf("User = %q, want %q", discovered.User, "alice")
		}
		if discovered.DBPath != filepath.Join(root, ".shipyard", "shipyard.db") {
			t.Errorf("DBPath = %q, want %q", discovered.DBPath, filepath.Join(root, ".shipyard", "shipyard.db"))
		}
	})

	t.Run("invalid SY_DIR returns ErrNoWorkspace without fallback", func(t *testing.T) {
		t.Setenv("SY_DIR", outside)

		_, err := core.DiscoverWorkspace(root)
		if !errors.Is(err, core.ErrNoWorkspace) {
			t.Errorf("DiscoverWorkspace() error = %v, want ErrNoWorkspace", err)
		}
	})

	t.Run("empty SY_DIR falls back to directory walk", func(t *testing.T) {
		t.Setenv("SY_DIR", "   ")

		nested := filepath.Join(root, "nested")
		if err := os.MkdirAll(nested, 0o755); err != nil {
			t.Fatalf("MkdirAll() error = %v", err)
		}

		discovered, err := core.DiscoverWorkspace(nested)
		if err != nil {
			t.Fatalf("DiscoverWorkspace() error = %v", err)
		}
		if discovered.RootDir != root {
			t.Errorf("RootDir = %q, want %q", discovered.RootDir, root)
		}
	})
}
