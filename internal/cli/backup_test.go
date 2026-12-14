package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wearemobi/shipyard/internal/core"
	"github.com/wearemobi/shipyard/internal/store/sqlite"
)

// initBackupWorkspace creates a migrated workspace with one project so backups
// always have data to copy.
func initBackupWorkspace(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	t.Chdir(dir)

	if code, _, stderr := runCLI(t, "init", "--user", "alice"); code != 0 {
		t.Fatalf("expected init exit code 0, got %d (stderr: %s)", code, stderr)
	}

	code, stdout, stderr := runCLI(t,
		"project", "create", "shipyard",
		"--name", "ShipYard",
		"--json",
	)
	requireSuccess[core.Project](t, code, stdout, stderr)

	return dir
}

func TestCLIBackupDefaultPath(t *testing.T) {
	dir := initBackupWorkspace(t)

	code, stdout, stderr := runCLI(t, "backup")
	if code != 0 {
		t.Fatalf("expected backup exit code 0, got %d (stderr: %s)", code, stderr)
	}
	for _, want := range []string{"BACKUP:", "SIZE_BYTES:", "CREATED_AT:"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("expected human output to contain %q, got %q", want, stdout)
		}
	}

	backupDir := filepath.Join(dir, ".shipyard", "backups")
	matches, err := filepath.Glob(filepath.Join(backupDir, "shipyard-*.db"))
	if err != nil {
		t.Fatalf("glob backups error = %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("len(backups) = %d, want 1 (glob %q)", len(matches), filepath.Join(backupDir, "shipyard-*.db"))
	}

	stamp := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(matches[0]), "shipyard-"), ".db")
	if _, err := time.Parse("20060102-150405", stamp); err != nil {
		t.Errorf("backup timestamp %q is not YYYYMMDD-HHMMSS: %v", stamp, err)
	}
	if !strings.Contains(stdout, matches[0]) {
		t.Errorf("human output does not mention backup path %q: %q", matches[0], stdout)
	}

	store, err := sqlite.Open(t.Context(), matches[0])
	if err != nil {
		t.Fatalf("open backup database error = %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("close backup database error = %v", err)
		}
	})

	project, err := store.GetObjectByKey(t.Context(), "PROJ-001")
	if err != nil {
		t.Fatalf("GetObjectByKey(backup) error = %v", err)
	}
	if project.Title != "ShipYard" {
		t.Errorf("backup project title = %q, want ShipYard", project.Title)
	}
}

func TestCLIBackupDefaultPathFromSubdirectory(t *testing.T) {
	dir := initBackupWorkspace(t)

	nested := filepath.Join(dir, "nested", "deeper")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("create nested directory error = %v", err)
	}
	t.Chdir(nested)

	code, stdout, stderr := runCLI(t, "backup", "--json")
	result := requireSuccess[BackupResult](t, code, stdout, stderr)

	wantDir := filepath.Join(dir, ".shipyard", "backups")
	if filepath.Dir(result.Path) != wantDir {
		t.Errorf("backup directory = %q, want %q", filepath.Dir(result.Path), wantDir)
	}
}

func TestCLIBackupExplicitPath(t *testing.T) {
	dir := initBackupWorkspace(t)

	dest := filepath.Join(dir, "snapshots", "manual.db")
	code, stdout, stderr := runCLI(t, "backup", dest, "--json")
	result := requireSuccess[BackupResult](t, code, stdout, stderr)

	if result.Path != dest {
		t.Errorf("backup path = %q, want %q", result.Path, dest)
	}
	if result.SizeBytes <= 0 {
		t.Errorf("backup size_bytes = %d, want > 0", result.SizeBytes)
	}
	if _, err := time.Parse(time.RFC3339, result.CreatedAt); err != nil {
		t.Errorf("backup created_at %q is not RFC3339: %v", result.CreatedAt, err)
	}
	if _, err := os.Stat(dest); err != nil {
		t.Errorf("stat explicit backup error = %v", err)
	}

	code, stdout, _ = runCLI(t, "backup", dest, "--json")
	if code != 4 {
		t.Fatalf("expected conflict exit code 4, got %d", code)
	}
	response := decodeResponse[struct{}](t, stdout)
	if response.OK || response.Error == nil || response.Error.Code != "CONFLICT" {
		t.Fatalf("expected CONFLICT response, got %s", stdout)
	}

	dbPath := filepath.Join(dir, ".shipyard", "shipyard.db")
	code, stdout, _ = runCLI(t, "backup", dbPath, "--json")
	if code != 2 {
		t.Fatalf("expected invalid input exit code 2, got %d", code)
	}
	response = decodeResponse[struct{}](t, stdout)
	if response.OK || response.Error == nil || response.Error.Code != "INVALID_INPUT" {
		t.Fatalf("expected INVALID_INPUT response, got %s", stdout)
	}
}
