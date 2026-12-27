package core

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	workspaceDirName = ".shipyard"
	configFileName   = "config.yaml"
	databaseFileName = "shipyard.db"

	// RemoteSchemeSSH is the ssh:// transport for remote workspaces.
	RemoteSchemeSSH = "ssh"
	// RemoteSchemeHTTP is allowed only for loopback development servers.
	RemoteSchemeHTTP = "http"
	// RemoteSchemeHTTPS is the default HTTP API transport for remote hosts.
	RemoteSchemeHTTPS = "https"
	// RemoteScheme is kept for ssh:// backwards compatibility.
	RemoteScheme = RemoteSchemeSSH

	remoteMaxPort = 65535
)

// Workspace describe el estado local de un proyecto ShipYard.
type Workspace struct {
	RootDir    string
	DBPath     string
	ConfigPath string
	User       string
	Remote     string
}

type workspaceConfig struct {
	User   string `yaml:"user"`
	Remote string `yaml:"remote,omitempty"`
}

// RemoteTarget is a validated ssh://, http:// or https:// destination for a
// remote workspace.
type RemoteTarget struct {
	Scheme string
	User   string
	Host   string
	Port   string
	Path   string
}

// ParseRemoteTarget parses and validates ssh://[user@]host[:port]/path and
// http(s)://host[:port][/prefix] destinations. Values that could break or
// inject into an ssh command line or HTTP URL (control characters, NUL bytes,
// leading dashes, credentials, query/fragment) are rejected with ErrInvalidInput.
func ParseRemoteTarget(raw string) (RemoteTarget, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return RemoteTarget{}, fmt.Errorf("parse remote: empty remote URL: %w", ErrInvalidInput)
	}

	parsed, err := url.Parse(trimmed)
	if err != nil {
		return RemoteTarget{}, fmt.Errorf("parse remote %q: malformed URL: %w: %v", trimmed, ErrInvalidInput, err)
	}
	scheme := strings.ToLower(parsed.Scheme)
	switch scheme {
	case RemoteSchemeSSH:
		return parseSSHRemoteTarget(trimmed, parsed)
	case RemoteSchemeHTTP, RemoteSchemeHTTPS:
		return parseHTTPRemoteTarget(trimmed, parsed, scheme)
	default:
		return RemoteTarget{}, fmt.Errorf("parse remote %q: unsupported scheme %q (want ssh:// or http(s)://): %w", trimmed, parsed.Scheme, ErrInvalidInput)
	}
}

func parseSSHRemoteTarget(trimmed string, parsed *url.URL) (RemoteTarget, error) {
	if parsed.Opaque != "" || parsed.Host == "" {
		return RemoteTarget{}, fmt.Errorf("parse remote %q: expected ssh://[user@]host[:port]/path: %w", trimmed, ErrInvalidInput)
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return RemoteTarget{}, fmt.Errorf("parse remote %q: query and fragment are not supported: %w", trimmed, ErrInvalidInput)
	}

	target := RemoteTarget{
		Scheme: RemoteSchemeSSH,
		Host:   parsed.Hostname(),
		Port:   parsed.Port(),
		Path:   parsed.Path,
	}
	if parsed.User != nil {
		if _, hasPassword := parsed.User.Password(); hasPassword {
			return RemoteTarget{}, fmt.Errorf("parse remote %q: credentials in the URL are not supported: %w", trimmed, ErrInvalidInput)
		}
		target.User = parsed.User.Username()
	}

	if target.Host == "" {
		return RemoteTarget{}, fmt.Errorf("parse remote %q: missing host: %w", trimmed, ErrInvalidInput)
	}
	if strings.ContainsAny(target.Host, ":[]") {
		return RemoteTarget{}, fmt.Errorf("parse remote %q: IPv6 literal hosts are not supported: %w", trimmed, ErrInvalidInput)
	}
	if strings.TrimSpace(target.Path) == "" {
		return RemoteTarget{}, fmt.Errorf("parse remote %q: missing workspace path: %w", trimmed, ErrInvalidInput)
	}

	for _, part := range []struct{ label, value string }{
		{"host", target.Host},
		{"user", target.User},
		{"path", target.Path},
	} {
		if err := validateRemotePart(part.label, part.value); err != nil {
			return RemoteTarget{}, fmt.Errorf("parse remote %q: %w", trimmed, err)
		}
	}
	if err := validateRemotePort(target.Port); err != nil {
		return RemoteTarget{}, fmt.Errorf("parse remote %q: %w", trimmed, err)
	}
	return target, nil
}

func parseHTTPRemoteTarget(trimmed string, parsed *url.URL, scheme string) (RemoteTarget, error) {
	if parsed.Opaque != "" || parsed.Host == "" {
		return RemoteTarget{}, fmt.Errorf("parse remote %q: expected %s://host[:port][/prefix]: %w", trimmed, scheme, ErrInvalidInput)
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return RemoteTarget{}, fmt.Errorf("parse remote %q: query and fragment are not supported: %w", trimmed, ErrInvalidInput)
	}
	if parsed.User != nil {
		return RemoteTarget{}, fmt.Errorf("parse remote %q: credentials in the URL are not supported: %w", trimmed, ErrInvalidInput)
	}
	host := parsed.Hostname()
	if host == "" {
		return RemoteTarget{}, fmt.Errorf("parse remote %q: missing host: %w", trimmed, ErrInvalidInput)
	}
	if strings.ContainsAny(host, ":[]") {
		return RemoteTarget{}, fmt.Errorf("parse remote %q: IPv6 literal hosts are not supported: %w", trimmed, ErrInvalidInput)
	}
	if scheme == RemoteSchemeHTTP && !isLoopbackHost(host) {
		return RemoteTarget{}, fmt.Errorf("parse remote %q: http:// is only allowed for localhost/127.0.0.1 (use https://): %w", trimmed, ErrInvalidInput)
	}
	target := RemoteTarget{
		Scheme: scheme,
		Host:   host,
		Port:   parsed.Port(),
		Path:   strings.TrimRight(parsed.Path, "/"),
	}
	for _, part := range []struct{ label, value string }{
		{"host", target.Host},
		{"path", target.Path},
	} {
		if err := validateRemotePart(part.label, part.value); err != nil {
			return RemoteTarget{}, fmt.Errorf("parse remote %q: %w", trimmed, err)
		}
	}
	if err := validateRemotePort(target.Port); err != nil {
		return RemoteTarget{}, fmt.Errorf("parse remote %q: %w", trimmed, err)
	}
	return target, nil
}

func isLoopbackHost(host string) bool {
	switch strings.ToLower(host) {
	case "localhost", "127.0.0.1":
		return true
	default:
		return false
	}
}

// String renders the target back into its canonical URL.
func (t RemoteTarget) String() string {
	scheme := t.Scheme
	if scheme == "" {
		scheme = RemoteScheme
	}
	rendered := &url.URL{Scheme: scheme, Path: t.Path}
	if t.Port != "" {
		rendered.Host = net.JoinHostPort(t.Host, t.Port)
	} else {
		rendered.Host = t.Host
	}
	if t.User != "" {
		rendered.User = url.User(t.User)
	}
	return rendered.String()
}

// validateRemotePart rejects values that could break the ssh invocation.
func validateRemotePart(label, value string) error {
	if value == "" {
		return nil
	}
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("%s contains a control character: %w", label, ErrInvalidInput)
		}
	}
	if strings.HasPrefix(strings.TrimLeft(value, "/"), "-") {
		// A URL path always starts with '/', so leading slashes are ignored
		// when looking for a dash prefix.
		return fmt.Errorf("%s must not start with '-': %w", label, ErrInvalidInput)
	}
	return nil
}

// validateRemotePort accepts only a plain TCP port number.
func validateRemotePort(port string) error {
	if port == "" {
		return nil
	}
	for _, r := range port {
		if r < '0' || r > '9' {
			return fmt.Errorf("port %q must be numeric: %w", port, ErrInvalidInput)
		}
	}
	number, err := strconv.Atoi(port)
	if err != nil || number < 1 || number > remoteMaxPort {
		return fmt.Errorf("port %q is out of range: %w", port, ErrInvalidInput)
	}
	return nil
}

// InitWorkspace crea el directorio .shipyard con config.yaml y shipyard.db.
func InitWorkspace(dir string, user string) (*Workspace, error) {
	paths, err := workspacePaths(dir)
	if err != nil {
		return nil, err
	}

	dbFile, err := os.OpenFile(paths.dbPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, fmt.Errorf("create workspace database %q: %w", paths.dbPath, err)
	}
	if err := dbFile.Close(); err != nil {
		return nil, fmt.Errorf("close workspace database %q: %w", paths.dbPath, err)
	}

	if err := writeWorkspaceConfig(paths.configPath, workspaceConfig{User: user}); err != nil {
		return nil, err
	}

	return &Workspace{
		RootDir:    paths.rootDir,
		DBPath:     paths.dbPath,
		ConfigPath: paths.configPath,
		User:       user,
	}, nil
}

// InitRemoteWorkspace creates only .shipyard/config.yaml pointing at an ssh://
// remote workspace, so clients never grow a phantom local database.
func InitRemoteWorkspace(dir string, user string, remote string) (*Workspace, error) {
	target, err := ParseRemoteTarget(remote)
	if err != nil {
		return nil, fmt.Errorf("init remote workspace: %w", err)
	}
	remoteURL := target.String()

	paths, err := workspacePaths(dir)
	if err != nil {
		return nil, err
	}
	if err := writeWorkspaceConfig(paths.configPath, workspaceConfig{User: user, Remote: remoteURL}); err != nil {
		return nil, err
	}

	return &Workspace{
		RootDir:    paths.rootDir,
		ConfigPath: paths.configPath,
		User:       user,
		Remote:     remoteURL,
	}, nil
}

type workspaceFiles struct {
	rootDir    string
	configPath string
	dbPath     string
}

// workspacePaths creates .shipyard/ and returns its artifact paths.
func workspacePaths(dir string) (workspaceFiles, error) {
	if strings.TrimSpace(dir) == "" {
		return workspaceFiles{}, fmt.Errorf("init workspace: empty directory: %w", ErrInvalidInput)
	}

	rootDir, err := filepath.Abs(dir)
	if err != nil {
		return workspaceFiles{}, fmt.Errorf("resolve workspace root %q: %w", dir, err)
	}

	stateDir := filepath.Join(rootDir, workspaceDirName)
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return workspaceFiles{}, fmt.Errorf("create workspace directory %q: %w", stateDir, err)
	}

	return workspaceFiles{
		rootDir:    rootDir,
		configPath: filepath.Join(stateDir, configFileName),
		dbPath:     filepath.Join(stateDir, databaseFileName),
	}, nil
}

// writeWorkspaceConfig encodes the workspace config file.
func writeWorkspaceConfig(configPath string, cfg workspaceConfig) error {
	configBody, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("encode workspace config: %w", err)
	}
	if err := os.WriteFile(configPath, configBody, 0o644); err != nil {
		return fmt.Errorf("write workspace config %q: %w", configPath, err)
	}
	return nil
}

// DiscoverWorkspace resolves the workspace root. If SY_DIR is set (non-empty
// after trimming), it resolves <SY_DIR>/.shipyard/ and returns ErrNoWorkspace
// when that workspace does not exist. Otherwise it walks up parent directories
// from startDir until it finds .shipyard/.
func DiscoverWorkspace(startDir string) (*Workspace, error) {
	if strings.TrimSpace(startDir) == "" {
		return nil, fmt.Errorf("discover workspace: empty start directory: %w", ErrInvalidInput)
	}

	if syDir := strings.TrimSpace(os.Getenv("SY_DIR")); syDir != "" {
		return discoverWorkspaceFromDir(syDir)
	}

	dir, err := filepath.Abs(startDir)
	if err != nil {
		return nil, fmt.Errorf("resolve start directory %q: %w", startDir, err)
	}

	for {
		stateDir := filepath.Join(dir, workspaceDirName)
		info, statErr := os.Stat(stateDir)
		if statErr == nil && info.IsDir() {
			return loadWorkspace(dir, stateDir)
		}
		if statErr != nil && !errors.Is(statErr, fs.ErrNotExist) {
			return nil, fmt.Errorf("inspect workspace directory %q: %w", stateDir, statErr)
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return nil, fmt.Errorf("discover workspace from %q: %w", startDir, ErrNoWorkspace)
		}
		dir = parent
	}
}

func discoverWorkspaceFromDir(dir string) (*Workspace, error) {
	rootDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve workspace directory %q: %w", dir, err)
	}

	stateDir := filepath.Join(rootDir, workspaceDirName)
	info, statErr := os.Stat(stateDir)
	if statErr != nil {
		if errors.Is(statErr, fs.ErrNotExist) {
			return nil, fmt.Errorf("discover workspace from SY_DIR %q: %w", dir, ErrNoWorkspace)
		}
		return nil, fmt.Errorf("inspect workspace directory %q: %w", stateDir, statErr)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("discover workspace from SY_DIR %q: %w", dir, ErrNoWorkspace)
	}

	return loadWorkspace(rootDir, stateDir)
}

func loadWorkspace(rootDir, stateDir string) (*Workspace, error) {
	ws := &Workspace{
		RootDir:    rootDir,
		DBPath:     filepath.Join(stateDir, databaseFileName),
		ConfigPath: filepath.Join(stateDir, configFileName),
	}
	configBody, readErr := os.ReadFile(ws.ConfigPath)
	if readErr != nil && !errors.Is(readErr, fs.ErrNotExist) {
		return nil, fmt.Errorf("read workspace config %q: %w", ws.ConfigPath, readErr)
	}
	if readErr == nil {
		var cfg workspaceConfig
		if err := yaml.Unmarshal(configBody, &cfg); err != nil {
			return nil, fmt.Errorf("decode workspace config %q: %w", ws.ConfigPath, err)
		}
		ws.User = cfg.User
		ws.Remote = strings.TrimSpace(cfg.Remote)
	}
	return ws, nil
}

// ResolveUser aplica la precedencia --user > SY_USER > config.yaml.
func ResolveUser(flagUser string, ws *Workspace) string {
	if flagUser != "" {
		return flagUser
	}
	if envUser := os.Getenv("SY_USER"); envUser != "" {
		return envUser
	}
	if ws != nil {
		return ws.User
	}
	return ""
}

// ResolveRemote aplica la precedencia --remote > SY_REMOTE > config.yaml.
func ResolveRemote(flagRemote string, ws *Workspace) string {
	if trimmed := strings.TrimSpace(flagRemote); trimmed != "" {
		return trimmed
	}
	if envRemote := strings.TrimSpace(os.Getenv("SY_REMOTE")); envRemote != "" {
		return envRemote
	}
	if ws != nil {
		return strings.TrimSpace(ws.Remote)
	}
	return ""
}
