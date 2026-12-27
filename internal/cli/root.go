package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/wearemobi/shipyard/internal/core"
	"github.com/wearemobi/shipyard/internal/remotehttp"
	"github.com/wearemobi/shipyard/internal/store/sqlite"
)

// runtime carries the per-invocation state shared by the command tree.
// It is never global: Execute creates one instance per call.
type runtime struct {
	jsonMode  bool
	user      string
	actor     string
	remote    string
	app       application
	store     core.Store
	args      []string
	stdin     io.Reader
	ssh       sshRunner
	sshBinary string
}

// Execute es el único punto de entrada llamado por cmd/sy/main.go y por cli_test.go.
func Execute(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return executeWithSSH(ctx, args, stdin, stdout, stderr, systemSSHRunner)
}

// executeWithSSH runs the command tree with an injected ssh runner so remote
// mode is testable without a network or a real ssh binary.
func executeWithSSH(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, ssh sshRunner) int {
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
	if ssh == nil {
		ssh = systemSSHRunner
	}

	rt := &runtime{
		args:      args,
		stdin:     stdin,
		ssh:       ssh,
		sshBinary: systemSSHBinary,
	}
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
		// A remote dispatch already rendered its own output: only the exit
		// status travels back to the caller.
		var remoteExit *remoteExitError
		if errors.As(runErr, &remoteExit) {
			return remoteExit.code
		}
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
			// `sy init` creates the workspace and `sy help`/`sy completion` must
			// work anywhere, even without a local or remote workspace.
			if localCommand(cmd) {
				return nil
			}
			return prepare(cmd, rt)
		},
	}

	root.PersistentFlags().BoolVar(&rt.jsonMode, "json", false, "emit Response[T] JSON envelopes on stdout")
	root.PersistentFlags().StringVar(&rt.user, "user", "", "acting user (--user > SY_USER > config.yaml)")
	root.PersistentFlags().StringVar(&rt.remote, "remote", "", "run the command on a remote workspace over ssh:// (--remote > SY_REMOTE > config.yaml)")

	root.AddCommand(
		newInitCmd(rt),
		newProjectCmd(rt),
		newIssueCmd(rt),
		newSpecCmd(rt),
		newTaskCmd(rt),
		newSprintCmd(rt),
		newTestcaseCmd(rt),
		newTestsuiteCmd(rt),
		newTestrunCmd(rt),
		newWikiCmd(rt),
		newSkillCmd(rt),
		newProfileCmd(rt),
		newMemoryCmd(rt),
		newTagCmd(rt),
		newGoalCmd(rt),
		newCommentCmd(rt),
		newLinkCmd(rt),
		newUnlinkCmd(rt),
		newBoardCmd(rt),
		newReviewCmd(rt),
		newSearchCmd(rt),
		newLogCmd(rt),
		newBackupCmd(rt),
		newReportCmd(rt),
		newServerCmd(rt),
	)
	return root
}

// prepare resolves the remote target and either dispatches over ssh:// or
// opens the local workspace database and builds the core app.
func prepare(cmd *cobra.Command, rt *runtime) error {
	ws, wsErr := core.DiscoverWorkspace(".")
	if wsErr != nil {
		ws = nil
	}

	if reference := core.ResolveRemote(rt.remote, ws); reference != "" {
		target, err := core.ParseRemoteTarget(reference)
		if err != nil {
			return fmt.Errorf("resolve remote target: %w", err)
		}
		if target.Scheme == core.RemoteSchemeSSH {
			return rt.runRemote(cmd, ws, reference)
		}
		return rt.openRemoteHTTP(ws, target)
	}
	if wsErr != nil {
		return fmt.Errorf("load workspace: %w", wsErr)
	}

	return rt.openWorkspace(cmd, ws)
}

// openWorkspace opens the local store and builds the core app.
func (rt *runtime) openWorkspace(cmd *cobra.Command, ws *core.Workspace) error {
	store, err := sqlite.Open(cmd.Context(), ws.DBPath)
	if err != nil {
		return fmt.Errorf("open workspace database: %w", err)
	}
	rt.store = store

	// Upgrade existing workspaces transparently before any command reads data.
	if err := store.Migrate(cmd.Context()); err != nil {
		return fmt.Errorf("migrate workspace database: %w", err)
	}

	user := core.ResolveUser(rt.user, ws)
	if strings.TrimSpace(user) == "" {
		return fmt.Errorf("resolve acting user: pass --user or set SY_USER: %w", core.ErrInvalidInput)
	}
	rt.actor = user

	app, err := core.New(store, core.WithUserContext(core.UserContext{User: user}))
	if err != nil {
		return fmt.Errorf("build core app: %w", err)
	}
	rt.app = app
	return nil
}

// openRemoteHTTP builds the HTTP transport client for an http(s) remote
// workspace without opening a local SQLite database.
func (rt *runtime) openRemoteHTTP(ws *core.Workspace, target core.RemoteTarget) error {
	user := core.ResolveUser(rt.user, ws)
	if strings.TrimSpace(user) == "" {
		return fmt.Errorf("resolve acting user: pass --user or set SY_USER: %w", core.ErrInvalidInput)
	}
	rt.actor = user
	client, err := remotehttp.New(target, user)
	if err != nil {
		return fmt.Errorf("build http remote client: %w", err)
	}
	rt.app = client
	return nil
}

// application returns the initialized application or a programming-error guard.
func (rt *runtime) application() (application, error) {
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
