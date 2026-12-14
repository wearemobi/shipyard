package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/wearemobi/shipyard/internal/core"
	"github.com/wearemobi/shipyard/internal/store/sqlite"
)

// initResult describe el workspace recién creado.
type initResult struct {
	Workspace string `json:"workspace"`
	Database  string `json:"database,omitempty"`
	Config    string `json:"config"`
	User      string `json:"user,omitempty"`
	Remote    string `json:"remote,omitempty"`
}

func newInitCmd(rt *runtime) *cobra.Command {
	var remote string

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Initialize a .shipyard workspace in the current directory",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			// A --remote initialization only writes .shipyard/config.yaml; it
			// never creates a local database on a remote client.
			if reference := firstNonEmpty(remote, rt.remote); reference != "" {
				return runRemoteInit(cmd, rt, reference)
			}

			workspace, err := core.InitWorkspace(".", core.ResolveUser(rt.user, nil))
			if err != nil {
				return fmt.Errorf("initialize workspace: %w", err)
			}

			store, err := sqlite.Open(cmd.Context(), workspace.DBPath)
			if err != nil {
				return fmt.Errorf("open workspace database: %w", err)
			}
			rt.store = store

			if err := store.Migrate(cmd.Context()); err != nil {
				return fmt.Errorf("migrate workspace database: %w", err)
			}

			result := initResult{
				Workspace: workspace.RootDir,
				Database:  workspace.DBPath,
				Config:    workspace.ConfigPath,
				User:      workspace.User,
			}
			if rt.jsonMode {
				return writeResponse(cmd, result)
			}
			return writeKeyValues(cmd.OutOrStdout(), [][2]string{
				{"WORKSPACE", result.Workspace},
				{"DATABASE", result.Database},
				{"CONFIG", result.Config},
				{"USER", result.User},
			})
		},
	}

	cmd.Flags().StringVar(&remote, "remote", "", "create a client workspace for an ssh:// remote instead of a local database")
	return cmd
}

// runRemoteInit creates only the client config for an ssh:// workspace.
func runRemoteInit(cmd *cobra.Command, rt *runtime, reference string) error {
	workspace, err := core.InitRemoteWorkspace(".", core.ResolveUser(rt.user, nil), reference)
	if err != nil {
		return fmt.Errorf("initialize remote workspace: %w", err)
	}

	result := initResult{
		Workspace: workspace.RootDir,
		Config:    workspace.ConfigPath,
		User:      workspace.User,
		Remote:    workspace.Remote,
	}
	if rt.jsonMode {
		return writeResponse(cmd, result)
	}
	return writeKeyValues(cmd.OutOrStdout(), [][2]string{
		{"WORKSPACE", result.Workspace},
		{"CONFIG", result.Config},
		{"USER", result.User},
		{"REMOTE", result.Remote},
	})
}
