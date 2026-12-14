package core

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	workspaceDirName = ".shipyard"
	configFileName   = "config.yaml"
	databaseFileName = "shipyard.db"
)

// Workspace describe el estado local de un proyecto ShipYard.
type Workspace struct {
	RootDir    string
	DBPath     string
	ConfigPath string
	User       string
}

type workspaceConfig struct {
	User string `yaml:"user"`
}

// InitWorkspace crea el directorio .shipyard con config.yaml y shipyard.db.
func InitWorkspace(dir string, user string) (*Workspace, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, fmt.Errorf("init workspace: empty directory: %w", ErrInvalidInput)
	}

	rootDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve workspace root %q: %w", dir, err)
	}

	stateDir := filepath.Join(rootDir, workspaceDirName)
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return nil, fmt.Errorf("create workspace directory %q: %w", stateDir, err)
	}

	configPath := filepath.Join(stateDir, configFileName)
	configBody, err := yaml.Marshal(workspaceConfig{User: user})
	if err != nil {
		return nil, fmt.Errorf("encode workspace config: %w", err)
	}
	if err := os.WriteFile(configPath, configBody, 0o644); err != nil {
		return nil, fmt.Errorf("write workspace config %q: %w", configPath, err)
	}

	dbPath := filepath.Join(stateDir, databaseFileName)
	dbFile, err := os.OpenFile(dbPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, fmt.Errorf("create workspace database %q: %w", dbPath, err)
	}
	if err := dbFile.Close(); err != nil {
		return nil, fmt.Errorf("close workspace database %q: %w", dbPath, err)
	}

	return &Workspace{
		RootDir:    rootDir,
		DBPath:     dbPath,
		ConfigPath: configPath,
		User:       user,
	}, nil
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
