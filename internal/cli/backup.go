package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/wearemobi/shipyard/internal/core"
)

const (
	backupDirName       = "backups"
	backupFilePrefix    = "shipyard-"
	backupFileSuffix    = ".db"
	backupFileTimestamp = "20060102-150405"
)

// backupStore is the narrow surface `sy backup` needs from the workspace store.
// Remote stores (SPEC-010) execute this same command on the host that owns the
// database, so the local implementation is the only one required.
type backupStore interface {
	Backup(ctx context.Context, destPath string) error
}

// BackupResult describe el archivo de respaldo emitido por `sy backup`.
type BackupResult struct {
	Path      string `json:"path"`
	SizeBytes int64  `json:"size_bytes"`
	CreatedAt string `json:"created_at"`
}

func newBackupCmd(rt *runtime) *cobra.Command {
	return &cobra.Command{
		Use:   "backup [path]",
		Short: "Write a consistent hot SQLite backup",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			store, ok := rt.store.(backupStore)
			if !ok {
				return errors.New("backup: workspace store does not support backups")
			}

			now := time.Now().UTC()
			destPath, err := resolveBackupPath(args, now)
			if err != nil {
				return err
			}

			if err := store.Backup(cmd.Context(), destPath); err != nil {
				return err
			}

			result, err := describeBackup(destPath, now)
			if err != nil {
				return err
			}

			if rt.jsonMode {
				return writeResponse(cmd, result)
			}
			return writeBackup(cmd.OutOrStdout(), result)
		},
	}
}

// resolveBackupPath returns the explicit destination or the default path under
// <workspace>/.shipyard/backups/ using a UTC timestamp.
func resolveBackupPath(args []string, now time.Time) (string, error) {
	if len(args) == 1 {
		if destPath := strings.TrimSpace(args[0]); destPath != "" {
			return destPath, nil
		}
		return "", fmt.Errorf("backup: empty destination path: %w", core.ErrInvalidInput)
	}

	workspace, err := core.DiscoverWorkspace(".")
	if err != nil {
		return "", fmt.Errorf("load workspace: %w", err)
	}
	fileName := backupFilePrefix + now.Format(backupFileTimestamp) + backupFileSuffix
	return filepath.Join(workspace.RootDir, ".shipyard", backupDirName, fileName), nil
}

// describeBackup resolves the absolute path and inspects the written file.
func describeBackup(destPath string, now time.Time) (BackupResult, error) {
	absolutePath, err := filepath.Abs(destPath)
	if err != nil {
		return BackupResult{}, fmt.Errorf("resolve backup path %q: %w", destPath, err)
	}

	info, err := os.Stat(absolutePath)
	if err != nil {
		return BackupResult{}, fmt.Errorf("inspect backup file %q: %w", absolutePath, err)
	}

	return BackupResult{
		Path:      absolutePath,
		SizeBytes: info.Size(),
		CreatedAt: now.Format(time.RFC3339),
	}, nil
}

func writeBackup(w io.Writer, result BackupResult) error {
	return writeKeyValues(w, [][2]string{
		{"BACKUP", result.Path},
		{"SIZE_BYTES", strconv.FormatInt(result.SizeBytes, 10)},
		{"CREATED_AT", result.CreatedAt},
	})
}
