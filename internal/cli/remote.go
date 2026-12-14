package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"

	"github.com/wearemobi/shipyard/internal/core"
)

const (
	// remoteBinary is the sy executable invoked on the remote host.
	remoteBinary = "sy"
	// systemSSHBinary is the ssh executable used by default.
	systemSSHBinary = "ssh"
	// sshTransportExit is the status ssh reports when the remote command never
	// ran (connection, authentication or DNS failure).
	sshTransportExit = 255
)

// sshInvocation describes one system ssh call.
type sshInvocation struct {
	Binary string
	Args   []string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// sshRunner executes one ssh invocation and reports its exit status. Tests
// inject a deterministic runner instead of touching the network.
type sshRunner func(ctx context.Context, invocation sshInvocation) (int, error)

// systemSSHRunner runs the system ssh binary through exec.CommandContext.
func systemSSHRunner(ctx context.Context, invocation sshInvocation) (int, error) {
	command := exec.CommandContext(ctx, invocation.Binary, invocation.Args...)
	command.Stdin = invocation.Stdin
	command.Stdout = invocation.Stdout
	command.Stderr = invocation.Stderr

	err := command.Run()
	if err == nil {
		return 0, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), nil
	}
	return 0, fmt.Errorf("run %s: %w", invocation.Binary, err)
}

// remoteExitError carries a remote exit status that must be propagated as-is.
// It is also the success signal that stops the local command tree from running.
type remoteExitError struct {
	code   int
	target core.RemoteTarget
}

func (e *remoteExitError) Error() string {
	return fmt.Sprintf("remote command on %s exited with status %d", e.target, e.code)
}

// localCommand reports whether the command (or one of its ancestors) must
// always run on this machine, e.g. `init`, `help` or `completion bash`.
func localCommand(cmd *cobra.Command) bool {
	for current := cmd; current != nil; current = current.Parent() {
		switch current.Name() {
		case "init", "help", "completion", "__complete", "__completeNoDesc":
			return true
		}
	}
	return false
}

// runRemote executes the current command on the ssh:// target. The acting user
// comes from --user, SY_USER or the local config, and is exported as SY_USER.
// It always returns an error so the local command tree never runs afterwards.
func (rt *runtime) runRemote(cmd *cobra.Command, ws *core.Workspace, reference string) error {
	target, err := core.ParseRemoteTarget(reference)
	if err != nil {
		return fmt.Errorf("resolve remote target: %w", err)
	}

	forwarded, body, err := remoteForwardedArgs(rt.args)
	if err != nil {
		return err
	}

	stdin := rt.stdin
	if body != nil {
		stdin = body
	}

	invocation := sshInvocation{
		Binary: rt.sshBinary,
		Args:   sshArgs(target, remoteCommand(target, core.ResolveUser(rt.user, ws), forwarded)),
		Stdin:  stdin,
		Stdout: cmd.OutOrStdout(),
		Stderr: cmd.ErrOrStderr(),
	}

	status, runErr := rt.ssh(cmd.Context(), invocation)
	if runErr != nil {
		return fmt.Errorf("run remote command on %s: %w", target, runErr)
	}
	switch {
	case status < 0:
		return fmt.Errorf("remote command on %s terminated without an exit status", target)
	case status == sshTransportExit:
		return fmt.Errorf("ssh transport to %s failed with exit status %d", target, status)
	default:
		return &remoteExitError{code: status, target: target}
	}
}

// sshArgs builds the argument list for the ssh binary: [-p <port>] [user@]host
// <command>.
func sshArgs(target core.RemoteTarget, command string) []string {
	args := make([]string, 0, 4)
	if target.Port != "" {
		args = append(args, "-p", target.Port)
	}
	destination := target.Host
	if target.User != "" {
		destination = target.User + "@" + target.Host
	}
	return append(args, destination, command)
}

// remoteCommand renders the POSIX-quoted remote shell invocation. Every value
// is single-quoted so spaces and quotes survive the remote shell verbatim.
func remoteCommand(target core.RemoteTarget, user string, args []string) string {
	var command strings.Builder
	command.WriteString("SY_DIR=")
	command.WriteString(shellQuote(target.Path))
	if user != "" {
		command.WriteString(" SY_USER=")
		command.WriteString(shellQuote(user))
	}
	command.WriteString(" ")
	command.WriteString(remoteBinary)
	for _, arg := range args {
		command.WriteString(" ")
		command.WriteString(shellQuote(arg))
	}
	return command.String()
}

// shellQuote wraps value in POSIX single quotes, escaping embedded quotes as
// '"'"' so the remote shell sees one literal word.
func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'"'"'`) + "'"
}

// remoteForwardedArgs forwards the original arguments minus --remote (resolved
// locally) and rewrites a local --body-file into "--body -" fed through stdin.
func remoteForwardedArgs(args []string) ([]string, io.Reader, error) {
	forwarded := make([]string, 0, len(args))
	var body io.Reader

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--remote":
			i++ // the value is consumed by the local flag
		case strings.HasPrefix(arg, "--remote="):
			// resolved locally; never forwarded
		case arg == "--body-file":
			if i+1 >= len(args) {
				forwarded = append(forwarded, arg)
				continue
			}
			i++
			rewritten, content, err := translateBodyFile(args[i])
			if err != nil {
				return nil, nil, err
			}
			forwarded = append(forwarded, rewritten...)
			if content != nil {
				body = content
			}
		case strings.HasPrefix(arg, "--body-file="):
			rewritten, content, err := translateBodyFile(strings.TrimPrefix(arg, "--body-file="))
			if err != nil {
				return nil, nil, err
			}
			forwarded = append(forwarded, rewritten...)
			if content != nil {
				body = content
			}
		default:
			forwarded = append(forwarded, arg)
		}
	}
	return forwarded, body, nil
}

// translateBodyFile reads a local body file so the remote command can read it
// from stdin. A "-" path is forwarded untouched.
func translateBodyFile(path string) ([]string, io.Reader, error) {
	if path == "-" {
		return []string{"--body-file", path}, nil, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("read body file %q: %w", path, err)
	}
	return []string{"--body", "-"}, strings.NewReader(string(raw)), nil
}
