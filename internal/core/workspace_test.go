package core_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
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

func TestParseRemoteTarget(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		raw  string
		want core.RemoteTarget
	}{
		{
			name: "user and port",
			raw:  "ssh://carlos@mac-mini:2222/Users/carlos/shipyard",
			want: core.RemoteTarget{Scheme: "ssh", User: "carlos", Host: "mac-mini", Port: "2222", Path: "/Users/carlos/shipyard"},
		},
		{
			name: "host and path",
			raw:  "ssh://mac-mini/srv/shipyard",
			want: core.RemoteTarget{Scheme: "ssh", Host: "mac-mini", Path: "/srv/shipyard"},
		},
		{
			name: "port only",
			raw:  "ssh://mac-mini:2200/srv/shipyard",
			want: core.RemoteTarget{Scheme: "ssh", Host: "mac-mini", Port: "2200", Path: "/srv/shipyard"},
		},
		{
			name: "user only",
			raw:  "ssh://carlos@mac-mini/srv/shipyard",
			want: core.RemoteTarget{Scheme: "ssh", User: "carlos", Host: "mac-mini", Path: "/srv/shipyard"},
		},
		{
			name: "percent-encoded path",
			raw:  "ssh://mac-mini/srv/my%20workspace",
			want: core.RemoteTarget{Scheme: "ssh", Host: "mac-mini", Path: "/srv/my workspace"},
		},
		{
			name: "root path",
			raw:  "ssh://mac-mini/",
			want: core.RemoteTarget{Scheme: "ssh", Host: "mac-mini", Path: "/"},
		},
		{
			name: "https with prefix",
			raw:  "https://api.example.com:8443/shipyard",
			want: core.RemoteTarget{Scheme: "https", Host: "api.example.com", Port: "8443", Path: "/shipyard"},
		},
		{
			name: "https canonical trailing slash",
			raw:  "https://api.example.com/",
			want: core.RemoteTarget{Scheme: "https", Host: "api.example.com", Path: ""},
		},
		{
			name: "http loopback",
			raw:  "http://localhost:8080",
			want: core.RemoteTarget{Scheme: "http", Host: "localhost", Port: "8080", Path: ""},
		},
		{
			name: "http 127 loopback",
			raw:  "http://127.0.0.1:8080/ws",
			want: core.RemoteTarget{Scheme: "http", Host: "127.0.0.1", Port: "8080", Path: "/ws"},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got, err := core.ParseRemoteTarget(testCase.raw)
			if err != nil {
				t.Fatalf("ParseRemoteTarget(%q) error = %v", testCase.raw, err)
			}
			if got != testCase.want {
				t.Errorf("ParseRemoteTarget(%q) = %+v, want %+v", testCase.raw, got, testCase.want)
			}
		})
	}
}

func TestParseRemoteTargetRejectsUnsafeInput(t *testing.T) {
	t.Parallel()

	tests := []string{
		"",
		"   ",
		"http://mac-mini/srv/shipyard",
		"http://192.168.1.10:8080",
		"https://api.example.com/ws?branch=main",
		"https://api.example.com/ws#frag",
		"https://user:secret@api.example.com",
		"https://",
		"ftp://api.example.com/ws",
		"/srv/shipyard",
		"ssh://",
		"ssh:///srv/shipyard",
		"ssh://mac-mini",
		"ssh://-oProxyCommand=id/srv/shipyard",
		"ssh://-mac-mini/srv/shipyard",
		"ssh://carlos@-mac-mini/srv/shipyard",
		"ssh://mac-mini/-srv/shipyard",
		"ssh://mac-mini:0/srv/shipyard",
		"ssh://mac-mini:70000/srv/shipyard",
		"ssh://mac-mini:22x/srv/shipyard",
		"ssh://mac-mini/srv/ship\nyard",
		"ssh://mac-mini/srv/ship\ryard",
		"ssh://mac-mini/srv/ship\x00yard",
		"ssh://carlos:secret@mac-mini/srv/shipyard",
		"ssh://mac-mini/srv/shipyard?branch=main",
		"ssh://mac-mini/srv/shipyard#release",
	}

	for _, raw := range tests {
		t.Run(raw, func(t *testing.T) {
			t.Parallel()

			if _, err := core.ParseRemoteTarget(raw); !errors.Is(err, core.ErrInvalidInput) {
				t.Errorf("ParseRemoteTarget(%q) error = %v, want ErrInvalidInput", raw, err)
			}
		})
	}
}

func TestRemoteTargetString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		target core.RemoteTarget
		want   string
	}{
		{
			target: core.RemoteTarget{User: "carlos", Host: "mac-mini", Port: "2222", Path: "/Users/carlos/shipyard"},
			want:   "ssh://carlos@mac-mini:2222/Users/carlos/shipyard",
		},
		{
			target: core.RemoteTarget{Host: "mac-mini", Path: "/srv/shipyard"},
			want:   "ssh://mac-mini/srv/shipyard",
		},
		{
			target: core.RemoteTarget{User: "carlos", Host: "mac-mini", Path: "/srv/my workspace"},
			want:   "ssh://carlos@mac-mini/srv/my%20workspace",
		},
	}

	for _, testCase := range tests {
		if got := testCase.target.String(); got != testCase.want {
			t.Errorf("RemoteTarget.String() = %q, want %q", got, testCase.want)
		}
	}
}

func TestInitRemoteWorkspaceWritesConfigOnly(t *testing.T) {
	root := t.TempDir()

	workspace, err := core.InitRemoteWorkspace(root, "alice", "ssh://carlos@mac-mini:2222/Users/carlos/shipyard")
	if err != nil {
		t.Fatalf("InitRemoteWorkspace() error = %v", err)
	}
	want := "ssh://carlos@mac-mini:2222/Users/carlos/shipyard"
	if workspace.Remote != want {
		t.Errorf("Remote = %q, want %q", workspace.Remote, want)
	}
	if workspace.User != "alice" {
		t.Errorf("User = %q, want %q", workspace.User, "alice")
	}
	if workspace.DBPath != "" {
		t.Errorf("DBPath = %q, want empty for a client workspace", workspace.DBPath)
	}
	if workspace.ConfigPath != filepath.Join(root, ".shipyard", "config.yaml") {
		t.Errorf("ConfigPath = %q, want %q", workspace.ConfigPath, filepath.Join(root, ".shipyard", "config.yaml"))
	}

	configBody, err := os.ReadFile(workspace.ConfigPath)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	for _, wantLine := range []string{"user: alice", "remote: " + want} {
		if !strings.Contains(string(configBody), wantLine) {
			t.Errorf("config is missing %q:\n%s", wantLine, configBody)
		}
	}

	if _, err := os.Stat(filepath.Join(root, ".shipyard", "shipyard.db")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Stat(shipyard.db) error = %v, want os.ErrNotExist", err)
	}

	discovered, err := core.DiscoverWorkspace(root)
	if err != nil {
		t.Fatalf("DiscoverWorkspace() error = %v", err)
	}
	if discovered.User != "alice" {
		t.Errorf("discovered User = %q, want %q", discovered.User, "alice")
	}
	if discovered.Remote != want {
		t.Errorf("discovered Remote = %q, want %q", discovered.Remote, want)
	}

	other := t.TempDir()
	if _, err := core.InitRemoteWorkspace(other, "alice", "http://example.com/ws"); !errors.Is(err, core.ErrInvalidInput) {
		t.Errorf("InitRemoteWorkspace(invalid target) error = %v, want ErrInvalidInput", err)
	}
	if _, err := os.Stat(filepath.Join(other, ".shipyard")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Stat(.shipyard) error = %v, want os.ErrNotExist after an invalid target", err)
	}

	httpsRoot := t.TempDir()
	httpsWorkspace, err := core.InitRemoteWorkspace(httpsRoot, "alice", "https://api.example.com/api")
	if err != nil {
		t.Fatalf("InitRemoteWorkspace(https) error = %v", err)
	}
	if httpsWorkspace.Remote != "https://api.example.com/api" {
		t.Errorf("Remote = %q, want https canonical URL", httpsWorkspace.Remote)
	}
	if _, err := os.Stat(filepath.Join(httpsRoot, ".shipyard", "shipyard.db")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Stat(shipyard.db) error = %v, want os.ErrNotExist", err)
	}
}

func TestResolveRemotePrecedence(t *testing.T) {
	ws := &core.Workspace{Remote: "ssh://config-host/config/path"}

	t.Setenv("SY_REMOTE", "ssh://env-host/env/path")
	if got := core.ResolveRemote("ssh://flag-host/flag/path", ws); got != "ssh://flag-host/flag/path" {
		t.Errorf("ResolveRemote(flag) = %q, want the flag value", got)
	}
	if got := core.ResolveRemote("", ws); got != "ssh://env-host/env/path" {
		t.Errorf("ResolveRemote(env) = %q, want the env value", got)
	}
	if got := core.ResolveRemote("   ", ws); got != "ssh://env-host/env/path" {
		t.Errorf("ResolveRemote(blank flag) = %q, want the env value", got)
	}

	t.Setenv("SY_REMOTE", "")
	if got := core.ResolveRemote("", ws); got != "ssh://config-host/config/path" {
		t.Errorf("ResolveRemote(config) = %q, want the config value", got)
	}
	if got := core.ResolveRemote("", nil); got != "" {
		t.Errorf("ResolveRemote(nil workspace) = %q, want empty", got)
	}
}
