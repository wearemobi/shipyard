package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/wearemobi/shipyard/internal/core"
	"github.com/wearemobi/shipyard/internal/store/sqlite"
)

// runtime carries the per-invocation state shared by the command tree.
// It is never global: Execute creates one instance per call.
type runtime struct {
	jsonMode bool
	user     string
	app      *core.App
	store    core.Store
}

// Execute es el único punto de entrada llamado por cmd/sy/main.go y por cli_test.go.
func Execute(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if ctx == nil {
		ctx = context.Background()
	}
	if stdin == nil {
		stdin = strings.NewReader("")
	}
	if stdout == nil {
		stdout = io.Discard
	}
	if stderr == nil {
		stderr = io.Discard
	}

	rt := &runtime{}
	root := newRootCmd(rt)
	if args == nil {
		args = []string{}
	}
	root.SetArgs(args)
	root.SetIn(stdin)
	root.SetOut(stdout)
	root.SetErr(stderr)

	runErr := root.ExecuteContext(ctx)
	if rt.store != nil {
		if closeErr := rt.store.Close(); closeErr != nil {
			closeErr = fmt.Errorf("close workspace store: %w", closeErr)
			if runErr == nil {
				runErr = closeErr
			} else {
				runErr = errors.Join(runErr, closeErr)
			}
		}
	}

	if runErr != nil {
		printFailure(root, rt.jsonMode, runErr)
		return ExitCode(runErr)
	}
	return 0
}

func newRootCmd(rt *runtime) *cobra.Command {
	root := &cobra.Command{
		Use:           "sy",
		Short:         "ShipYard local project workspace",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			// `sy init` creates the workspace and `sy help` must work anywhere.
			switch cmd.Name() {
			case "init", "help":
				return nil
			}
			return prepare(cmd, rt)
		},
	}

	root.PersistentFlags().BoolVar(&rt.jsonMode, "json", false, "emit Response[T] JSON envelopes on stdout")
	root.PersistentFlags().StringVar(&rt.user, "user", "", "acting user (--user > SY_USER > config.yaml)")

	root.AddCommand(
		newInitCmd(rt),
		newProjectCmd(rt),
		newIssueCmd(rt),
		newSpecCmd(rt),
		newTaskCmd(rt),
		newSprintCmd(rt),
		newLinkCmd(rt),
		newUnlinkCmd(rt),
		newBoardCmd(rt),
		newReviewCmd(rt),
		newSearchCmd(rt),
		newLogCmd(rt),
		newBackupCmd(rt),
	)
	return root
}

// prepare discovers the workspace, opens the store and builds the core app.
func prepare(cmd *cobra.Command, rt *runtime) error {
	ws, err := core.DiscoverWorkspace(".")
	if err != nil {
		return fmt.Errorf("load workspace: %w", err)
	}

	store, err := sqlite.Open(cmd.Context(), ws.DBPath)
	if err != nil {
		return fmt.Errorf("open workspace database: %w", err)
	}
	rt.store = store

	user := core.ResolveUser(rt.user, ws)
	if strings.TrimSpace(user) == "" {
		return fmt.Errorf("resolve acting user: pass --user or set SY_USER: %w", core.ErrInvalidInput)
	}

	app, err := core.New(store, core.WithUserContext(core.UserContext{User: user}))
	if err != nil {
		return fmt.Errorf("build core app: %w", err)
	}
	rt.app = app
	return nil
}

// application returns the initialized core app or a programming-error guard.
func (rt *runtime) application() (*core.App, error) {
	if rt.app == nil {
		return nil, errors.New("core app is not initialized")
	}
	return rt.app, nil
}

// printFailure renders a command error as an envelope or a human line.
// A broken output stream never masks the deterministic exit code.
func printFailure(cmd *cobra.Command, jsonMode bool, err error) {
	if jsonMode {
		if writeErr := writeJSON(cmd.OutOrStdout(), Response[struct{}]{
			OK:    false,
			Error: &ErrorBody{Code: errorCode(err), Message: err.Error()},
		}); writeErr != nil {
			// stdout is unavailable; the exit code still carries the failure.
			return
		}
	} else if _, writeErr := fmt.Fprintf(cmd.ErrOrStderr(), "sy: %v\n", err); writeErr != nil {
		// stderr is unavailable; the exit code still carries the failure.
		return
	}
}
