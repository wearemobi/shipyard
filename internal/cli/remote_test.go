package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fakeSSH records ssh invocations and returns a scripted result.
type fakeSSH struct {
	status int
	err    error
	stdout string
	stderr string
	calls  []sshInvocation
	stdin  string
}

func (f *fakeSSH) run(_ context.Context, invocation sshInvocation) (int, error) {
	f.calls = append(f.calls, invocation)

	if invocation.Stdout != nil && f.stdout != "" {
		if _, err := io.WriteString(invocation.Stdout, f.stdout); err != nil {
			return 0, err
		}
	}
	if invocation.Stderr != nil && f.stderr != "" {
		if _, err := io.WriteString(invocation.Stderr, f.stderr); err != nil {
			return 0, err
		}
	}
	if invocation.Stdin != nil {
		raw, err := io.ReadAll(invocation.Stdin)
		if err != nil {
			return 0, err
		}
		f.stdin = string(raw)
	}
	if f.err != nil {
		return 0, f.err
	}
	return f.status, nil
}

// onlyCall returns the single recorded invocation or fails the test.
func (f *fakeSSH) onlyCall(t *testing.T) sshInvocation {
	t.Helper()

	if len(f.calls) != 1 {
		t.Fatalf("expected exactly one ssh invocation, got %d", len(f.calls))
	}
	return f.calls[0]
}

// requireCommand fails unless the invocation carries the expected ssh
// arguments and remote shell command.
func requireCommand(t *testing.T, invocation sshInvocation, wantArgs []string, wantCommand string) {
	t.Helper()

	if invocation.Binary != "ssh" {
		t.Fatalf("expected ssh binary, got %q", invocation.Binary)
	}
	if len(invocation.Args) != len(wantArgs) {
		t.Fatalf("ssh args = %q, want %q", invocation.Args, wantArgs)
	}
	if !slices.Equal(invocation.Args, wantArgs) {
		t.Fatalf("ssh args = %q, want %q", invocation.Args, wantArgs)
	}
	if got := invocation.Args[len(invocation.Args)-1]; got != wantCommand {
		t.Fatalf("remote command = %q, want %q", got, wantCommand)
	}
}

func TestCLIInitRemoteCreatesConfigOnly(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("SY_REMOTE", "")

	code, stdout, stderr := runCLI(t,
		"init",
		"--remote", "ssh://carlos@mac-mini:2222/Users/carlos/shipyard",
		"--user", "alice",
		"--json",
	)
	init := requireSuccess[initResult](t, code, stdout, stderr)
	if init.Remote != "ssh://carlos@mac-mini:2222/Users/carlos/shipyard" {
		t.Fatalf("expected remote %q, got %q", "ssh://carlos@mac-mini:2222/Users/carlos/shipyard", init.Remote)
	}
	if init.User != "alice" {
		t.Fatalf("expected user %q, got %q", "alice", init.User)
	}
	if init.Database != "" {
		t.Fatalf("expected no database in a client workspace, got %q", init.Database)
	}

	configPath := filepath.Join(dir, ".shipyard", "config.yaml")
	configBody, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("read client config: %v", err)
	}
	for _, want := range []string{
		"user: alice",
		"remote: ssh://carlos@mac-mini:2222/Users/carlos/shipyard",
	} {
		if !strings.Contains(string(configBody), want) {
			t.Fatalf("expected config to contain %q, got:\n%s", want, configBody)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".shipyard", "shipyard.db")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected no local database, got %v", err)
	}

	t.Run("human output", func(t *testing.T) {
		t.Chdir(t.TempDir())

		code, stdout, stderr := runCLI(t, "init", "--remote", "ssh://build-box/srv/shipyard", "--user", "alice")
		if code != 0 {
			t.Fatalf("expected exit code 0, got %d (stderr: %s)", code, stderr)
		}
		for _, want := range []string{"CONFIG", "REMOTE", "ssh://build-box/srv/shipyard"} {
			if !strings.Contains(stdout, want) {
				t.Fatalf("expected human output to contain %q, got:\n%s", want, stdout)
			}
		}
		if strings.Contains(stdout, "DATABASE") {
			t.Fatalf("expected no DATABASE line for a client workspace, got:\n%s", stdout)
		}
	})

	t.Run("rejects unsupported scheme", func(t *testing.T) {
		local := t.TempDir()
		t.Chdir(local)

		code, stdout, _ := runCLI(t, "init", "--remote", "ftp://example.com/ws", "--user", "alice", "--json")
		if code != 2 {
			t.Fatalf("expected exit code 2, got %d", code)
		}
		response := decodeResponse[struct{}](t, stdout)
		if response.OK || response.Error == nil || response.Error.Code != "INVALID_INPUT" {
			t.Fatalf("expected INVALID_INPUT response, got %s", stdout)
		}
		if _, err := os.Stat(filepath.Join(local, ".shipyard")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected no workspace artifacts, got %v", err)
		}
	})

	t.Run("rejects argument injection", func(t *testing.T) {
		t.Chdir(t.TempDir())

		for _, reference := range []string{
			"ssh://-oProxyCommand=id/ws",
			"ssh://carlos@-oProxyCommand=id/ws",
			"ssh://build-box/-rf/ws",
		} {
			code, _, _ := runCLI(t, "init", "--remote", reference, "--user", "alice")
			if code != 2 {
				t.Fatalf("expected exit code 2 for %q, got %d", reference, code)
			}
		}
	})
}

func TestCLIRemoteDispatch(t *testing.T) {
	t.Run("flag over ssh", func(t *testing.T) {
		t.Chdir(t.TempDir())
		t.Setenv("SY_REMOTE", "")
		t.Setenv("SY_USER", "")

		fake := &fakeSSH{stdout: "{\"ok\":true}\n"}
		code, stdout, stderr := runCLIWithSSH(t, fake.run, "",
			"--remote", "ssh://deploy@build-box:2200/srv/shipyard",
			"--user", "alice",
			"project", "list", "--json",
		)
		if code != 0 {
			t.Fatalf("expected exit code 0, got %d (stderr: %s)", code, stderr)
		}
		if stdout != "{\"ok\":true}\n" {
			t.Fatalf("expected remote stdout to pass through, got %q", stdout)
		}

		command := "SY_DIR='/srv/shipyard' SY_USER='alice' sy '--user' 'alice' 'project' 'list' '--json'"
		requireCommand(t, fake.onlyCall(t), []string{"-p", "2200", "deploy@build-box", command}, command)
	})

	t.Run("inline flag form without user", func(t *testing.T) {
		t.Chdir(t.TempDir())
		t.Setenv("SY_REMOTE", "")
		t.Setenv("SY_USER", "")

		fake := &fakeSSH{}
		code, _, stderr := runCLIWithSSH(t, fake.run, "",
			"--remote=ssh://build-box/srv/shipyard",
			"project", "list",
		)
		if code != 0 {
			t.Fatalf("expected exit code 0, got %d (stderr: %s)", code, stderr)
		}

		requireCommand(t, fake.onlyCall(t),
			[]string{"build-box", "SY_DIR='/srv/shipyard' sy 'project' 'list'"},
			"SY_DIR='/srv/shipyard' sy 'project' 'list'",
		)
	})

	t.Run("body file is fed through stdin", func(t *testing.T) {
		dir := t.TempDir()
		t.Chdir(dir)
		t.Setenv("SY_REMOTE", "")

		body := "Remote body with 'quotes'\nand a second line.\n"
		bodyPath := filepath.Join(dir, "body.md")
		if err := os.WriteFile(bodyPath, []byte(body), 0o600); err != nil {
			t.Fatalf("write body file: %v", err)
		}

		for _, bodyFileArgs := range [][]string{
			{"--body-file", bodyPath},
			{"--body-file=" + bodyPath},
		} {
			args := append([]string{"--remote", "ssh://host/srv/ws", "--user", "alice", "issue", "create"}, bodyFileArgs...)
			args = append(args, "--json")

			fake := &fakeSSH{}
			code, _, stderr := runCLIWithSSH(t, fake.run, "unused local stdin", args...)
			if code != 0 {
				t.Fatalf("expected exit code 0, got %d (stderr: %s)", code, stderr)
			}

			command := "SY_DIR='/srv/ws' SY_USER='alice' sy '--user' 'alice' 'issue' 'create' '--body' '-' '--json'"
			requireCommand(t, fake.onlyCall(t), []string{"host", command}, command)
			if fake.stdin != body {
				t.Fatalf("expected body file content on stdin, got %q", fake.stdin)
			}
		}
	})

	t.Run("body file dash is forwarded untouched", func(t *testing.T) {
		t.Chdir(t.TempDir())
		t.Setenv("SY_REMOTE", "")

		fake := &fakeSSH{}
		code, _, stderr := runCLIWithSSH(t, fake.run, "local stdin",
			"--remote", "ssh://host/srv/ws", "--user", "alice",
			"issue", "create", "--body-file", "-",
		)
		if code != 0 {
			t.Fatalf("expected exit code 0, got %d (stderr: %s)", code, stderr)
		}
		if fake.stdin != "local stdin" {
			t.Fatalf("expected local stdin to pass through, got %q", fake.stdin)
		}

		command := "SY_DIR='/srv/ws' SY_USER='alice' sy '--user' 'alice' 'issue' 'create' '--body-file' '-'"
		requireCommand(t, fake.onlyCall(t), []string{"host", command}, command)
	})
}

func TestCLIRemotePrecedence(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("SY_REMOTE", "")

	if code, _, stderr := runCLI(t, "init", "--remote", "ssh://config-host/config/path", "--user", "alice"); code != 0 {
		t.Fatalf("init remote workspace: exit %d (stderr: %s)", code, stderr)
	}

	t.Run("config.yaml fallback", func(t *testing.T) {
		t.Setenv("SY_REMOTE", "")

		fake := &fakeSSH{}
		code, _, stderr := runCLIWithSSH(t, fake.run, "", "project", "list")
		if code != 0 {
			t.Fatalf("expected exit code 0, got %d (stderr: %s)", code, stderr)
		}

		command := "SY_DIR='/config/path' SY_USER='alice' sy 'project' 'list'"
		requireCommand(t, fake.onlyCall(t), []string{"config-host", command}, command)
	})

	t.Run("SY_REMOTE beats config.yaml", func(t *testing.T) {
		t.Setenv("SY_REMOTE", "ssh://env-host:2022/env/path")

		fake := &fakeSSH{}
		code, _, stderr := runCLIWithSSH(t, fake.run, "", "project", "list")
		if code != 0 {
			t.Fatalf("expected exit code 0, got %d (stderr: %s)", code, stderr)
		}

		command := "SY_DIR='/env/path' SY_USER='alice' sy 'project' 'list'"
		requireCommand(t, fake.onlyCall(t), []string{"-p", "2022", "env-host", command}, command)
	})

	t.Run("--remote beats SY_REMOTE", func(t *testing.T) {
		t.Setenv("SY_REMOTE", "ssh://env-host/env/path")

		fake := &fakeSSH{}
		code, _, stderr := runCLIWithSSH(t, fake.run, "",
			"--remote", "ssh://flag-host/flag/path",
			"project", "list",
		)
		if code != 0 {
			t.Fatalf("expected exit code 0, got %d (stderr: %s)", code, stderr)
		}

		command := "SY_DIR='/flag/path' SY_USER='alice' sy 'project' 'list'"
		requireCommand(t, fake.onlyCall(t), []string{"flag-host", command}, command)
	})
}

func TestCLIRemoteQuoting(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("SY_REMOTE", "")
	t.Setenv("SY_USER", "")

	fake := &fakeSSH{}
	code, _, stderr := runCLIWithSSH(t, fake.run, "",
		"--remote", "ssh://ops@build-box/srv/my workspace's dir",
		"--user", "al ice",
		"issue", "create", "--body", "it's ready \"now\"",
	)
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d (stderr: %s)", code, stderr)
	}

	command := `SY_DIR='/srv/my workspace'"'"'s dir' SY_USER='al ice' sy '--user' 'al ice' 'issue' 'create' '--body' 'it'"'"'s ready "now"'`
	requireCommand(t, fake.onlyCall(t), []string{"ops@build-box", command}, command)
}

func TestCLIRemoteExitCodes(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("SY_REMOTE", "")

	args := []string{"--remote", "ssh://host/srv/ws", "--user", "alice", "project", "list"}

	for _, status := range []int{0, 2, 3, 4} {
		t.Run(fmt.Sprintf("status %d", status), func(t *testing.T) {
			fake := &fakeSSH{status: status, stdout: "REMOTE-OUT\n", stderr: "REMOTE-ERR\n"}
			code, stdout, stderr := runCLIWithSSH(t, fake.run, "", args...)
			if code != status {
				t.Fatalf("expected exit code %d, got %d", status, code)
			}
			if stdout != "REMOTE-OUT\n" {
				t.Fatalf("expected remote stdout to pass through, got %q", stdout)
			}
			if !strings.Contains(stderr, "REMOTE-ERR") {
				t.Fatalf("expected remote stderr to pass through, got %q", stderr)
			}
		})
	}

	t.Run("ssh transport failure", func(t *testing.T) {
		fake := &fakeSSH{status: 255}
		code, stdout, stderr := runCLIWithSSH(t, fake.run, "", args...)
		if code != 1 {
			t.Fatalf("expected exit code 1, got %d", code)
		}
		if stdout != "" {
			t.Fatalf("expected no stdout on transport failure, got %q", stdout)
		}
		for _, want := range []string{"ssh transport", "ssh://host/srv/ws"} {
			if !strings.Contains(stderr, want) {
				t.Fatalf("expected stderr to contain %q, got %q", want, stderr)
			}
		}
	})

	t.Run("ssh launch failure", func(t *testing.T) {
		fake := &fakeSSH{err: errors.New(`exec: "ssh": executable file not found in $PATH`)}
		code, _, stderr := runCLIWithSSH(t, fake.run, "", args...)
		if code != 1 {
			t.Fatalf("expected exit code 1, got %d", code)
		}
		for _, want := range []string{"run remote command", "executable file not found"} {
			if !strings.Contains(stderr, want) {
				t.Fatalf("expected stderr to contain %q, got %q", want, stderr)
			}
		}
	})
}

func TestCLIRemoteSkipsLocalCommands(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("SY_REMOTE", "ssh://host/srv/ws")
	t.Setenv("SY_USER", "alice")

	fake := &fakeSSH{}

	if code, _, stderr := runCLIWithSSH(t, fake.run, "", "help"); code != 0 {
		t.Fatalf("expected help exit code 0, got %d (stderr: %s)", code, stderr)
	}
	if code, _, stderr := runCLIWithSSH(t, fake.run, "", "completion", "bash"); code != 0 {
		t.Fatalf("expected completion exit code 0, got %d (stderr: %s)", code, stderr)
	}
	if code, _, stderr := runCLIWithSSH(t, fake.run, "", "init", "--remote", "ssh://host/srv/ws", "--user", "alice"); code != 0 {
		t.Fatalf("expected init exit code 0, got %d (stderr: %s)", code, stderr)
	}
	if len(fake.calls) != 0 {
		t.Fatalf("expected no ssh invocation for local commands, got %d", len(fake.calls))
	}
}

func TestCLIRemoteRejectsInvalidTarget(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("SY_REMOTE", "")

	for _, reference := range []string{
		"http://host/ws",
		"https://host/ws?query=1",
		"https://user:secret@host/ws",
		"ssh://",
		"ssh://host",
		"ssh://-host/ws",
		"/srv/ws",
	} {
		fake := &fakeSSH{}
		code, stdout, _ := runCLIWithSSH(t, fake.run, "",
			"--remote", reference,
			"--user", "alice",
			"project", "list", "--json",
		)
		if code != 2 {
			t.Fatalf("expected exit code 2 for %q, got %d", reference, code)
		}
		response := decodeResponse[struct{}](t, stdout)
		if response.OK || response.Error == nil || response.Error.Code != "INVALID_INPUT" {
			t.Fatalf("expected INVALID_INPUT response for %q, got %s", reference, stdout)
		}
		if len(fake.calls) != 0 {
			t.Fatalf("expected no ssh invocation for %q", reference)
		}
	}
}
