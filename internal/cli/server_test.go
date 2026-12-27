package cli

import (
	"strings"
	"testing"
)

func TestCLIServerHelp(t *testing.T) {
	t.Chdir(t.TempDir())

	code, stdout, stderr := runCLI(t, "server", "--help")
	if code != 0 {
		t.Fatalf("server --help exit %d: %s", code, stderr)
	}
	for _, want := range []string{"--addr", "127.0.0.1:8080", "--insecure-actor"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("expected server help to contain %q, got:\n%s", want, stdout)
		}
	}
}
