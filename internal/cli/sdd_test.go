package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wearemobi/shipyard/internal/core"
)

// runCLIWithStdin ejecuta el CLI con un stdin controlado para "--body -".
func runCLIWithStdin(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()

	var stdout, stderr bytes.Buffer
	code := Execute(context.Background(), args, strings.NewReader(stdin), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func initWorkspace(t *testing.T) {
	t.Helper()

	t.Chdir(t.TempDir())
	if code, _, stderr := runCLI(t, "init", "--user", "alice"); code != 0 {
		t.Fatalf("expected init exit code 0, got %d (stderr: %s)", code, stderr)
	}
	if code, stdout, stderr := runCLI(t, "project", "create", "shipyard", "--name", "ShipYard", "--json"); code != 0 {
		t.Fatalf("expected project create exit code 0, got %d (stdout: %s, stderr: %s)", code, stdout, stderr)
	}
}

func TestCLIIssueAndSpecFlow(t *testing.T) {
	initWorkspace(t)

	code, stdout, stderr := runCLI(t,
		"issue", "create",
		"--project", "shipyard",
		"--type", "feature",
		"--title", "SDD core",
		"--body", "Initial issue body",
		"--release", "v0.1.0",
		"--assignee", "bob",
		"--json",
	)
	issue := requireSuccess[core.Detail[core.Issue]](t, code, stdout, stderr)
	if issue.Item.Key != "ISSUE-001" {
		t.Fatalf("expected issue key ISSUE-001, got %q", issue.Item.Key)
	}
	if issue.Item.Type != core.TypeIssue {
		t.Fatalf("expected issue type %q, got %q", core.TypeIssue, issue.Item.Type)
	}
	if issue.Item.IssueType != core.IssueFeature {
		t.Fatalf("expected issue type feature, got %q", issue.Item.IssueType)
	}
	if issue.Item.Status != "triage" {
		t.Fatalf("expected issue status triage, got %q", issue.Item.Status)
	}
	if issue.Item.Version != 1 {
		t.Fatalf("expected issue version 1, got %d", issue.Item.Version)
	}
	if issue.Content == nil || issue.Content.Body != "Initial issue body" {
		t.Fatalf("expected issue body content, got %+v", issue.Content)
	}
	if len(issue.Links) != 1 {
		t.Fatalf("expected 1 project link, got %d", len(issue.Links))
	}

	bodyPath := filepath.Join(t.TempDir(), "SPEC-001.md")
	specBody := "# SPEC-001: CLI SDD\n\nInitial spec body\n"
	if err := os.WriteFile(bodyPath, []byte(specBody), 0o600); err != nil {
		t.Fatalf("write spec body file: %v", err)
	}

	code, stdout, stderr = runCLI(t,
		"spec", "create",
		"--title", "CLI SDD",
		"--issue", "ISSUE-001",
		"--body-file", bodyPath,
		"--release", "v0.1.0",
		"--json",
	)
	spec := requireSuccess[core.Detail[core.Object]](t, code, stdout, stderr)
	if spec.Item.Key != "SPEC-001" {
		t.Fatalf("expected spec key SPEC-001, got %q", spec.Item.Key)
	}
	if spec.Item.Type != core.TypeSpec {
		t.Fatalf("expected spec type %q, got %q", core.TypeSpec, spec.Item.Type)
	}
	if spec.Item.Status != "draft" {
		t.Fatalf("expected spec status draft, got %q", spec.Item.Status)
	}
	if spec.Item.Version != 1 {
		t.Fatalf("expected spec version 1, got %d", spec.Item.Version)
	}
	if spec.Content == nil || spec.Content.Body != specBody {
		t.Fatalf("expected spec body from file, got %+v", spec.Content)
	}
	if len(spec.Links) != 1 {
		t.Fatalf("expected 1 issue link, got %d", len(spec.Links))
	}

	code, stdout, stderr = runCLIWithStdin(t, "Updated spec body",
		"spec", "update", "SPEC-001",
		"--body", "-",
		"--json",
	)
	updated := requireSuccess[core.Detail[core.Object]](t, code, stdout, stderr)
	if updated.Item.Version != 2 {
		t.Fatalf("expected spec version 2, got %d", updated.Item.Version)
	}
	if updated.Content == nil || updated.Content.Body != "Updated spec body" {
		t.Fatalf("expected spec body from stdin, got %+v", updated.Content)
	}
	if updated.Content.Version != 2 {
		t.Fatalf("expected content version 2, got %d", updated.Content.Version)
	}

	code, stdout, stderr = runCLI(t, "spec", "show", "SPEC-001", "--md")
	if code != 0 {
		t.Fatalf("expected spec show --md exit code 0, got %d (stderr: %s)", code, stderr)
	}
	if want := "# SPEC-001: CLI SDD\n\nUpdated spec body\n"; stdout != want {
		t.Fatalf("expected spec markdown %q, got %q", want, stdout)
	}

	code, stdout, stderr = runCLI(t, "issue", "show", "ISSUE-001", "--md")
	if code != 0 {
		t.Fatalf("expected issue show --md exit code 0, got %d (stderr: %s)", code, stderr)
	}
	if want := "# ISSUE-001: SDD core\n\nInitial issue body\n"; stdout != want {
		t.Fatalf("expected issue markdown %q, got %q", want, stdout)
	}

	code, stdout, stderr = runCLI(t, "spec", "show", "SPEC-001", "--json")
	shown := requireSuccess[core.Detail[core.Object]](t, code, stdout, stderr)
	if shown.Item.Version != 2 {
		t.Fatalf("expected shown spec version 2, got %d", shown.Item.Version)
	}
	if shown.Content == nil || shown.Content.Body != "Updated spec body" {
		t.Fatalf("expected shown spec body, got %+v", shown.Content)
	}

	code, stdout, stderr = runCLI(t, "issue", "list", "--json")
	issues := requireSuccess[core.Page[core.Object]](t, code, stdout, stderr)
	if len(issues.Items) != 1 || issues.Items[0].Key != "ISSUE-001" {
		t.Fatalf("expected one issue in list, got %+v", issues.Items)
	}

	code, stdout, stderr = runCLI(t, "spec", "list", "--json")
	specs := requireSuccess[core.Page[core.Object]](t, code, stdout, stderr)
	if len(specs.Items) != 1 || specs.Items[0].Key != "SPEC-001" {
		t.Fatalf("expected one spec in list, got %+v", specs.Items)
	}

	code, stdout, stderr = runCLI(t,
		"issue", "update", "ISSUE-001",
		"--status", "open",
		"--type", "bug",
		"--json",
	)
	updatedIssue := requireSuccess[core.Detail[core.Issue]](t, code, stdout, stderr)
	if updatedIssue.Item.Status != "open" {
		t.Fatalf("expected issue status open, got %q", updatedIssue.Item.Status)
	}
	if updatedIssue.Item.IssueType != core.IssueBug {
		t.Fatalf("expected issue type bug, got %q", updatedIssue.Item.IssueType)
	}
	if updatedIssue.Item.Version != 2 {
		t.Fatalf("expected issue version 2, got %d", updatedIssue.Item.Version)
	}
}

func TestCLIConflictIfVersion(t *testing.T) {
	initWorkspace(t)

	code, stdout, stderr := runCLI(t, "spec", "create", "--title", "Conflict spec", "--json")
	if code != 0 {
		t.Fatalf("expected spec create exit code 0, got %d (stdout: %s, stderr: %s)", code, stdout, stderr)
	}

	code, stdout, stderr = runCLI(t, "spec", "update", "SPEC-001", "--title", "Conflict spec v2", "--json")
	updated := requireSuccess[core.Detail[core.Object]](t, code, stdout, stderr)
	if updated.Item.Version != 2 {
		t.Fatalf("expected spec version 2, got %d", updated.Item.Version)
	}

	code, stdout, _ = runCLI(t,
		"spec", "update", "SPEC-001",
		"--if-version", "1",
		"--title", "Stale title",
		"--json",
	)
	if code != 4 {
		t.Fatalf("expected exit code 4 (CONFLICT), got %d", code)
	}
	response := decodeResponse[struct{}](t, stdout)
	if response.OK || response.Error == nil {
		t.Fatalf("expected error response, got %s", stdout)
	}
	if response.Error.Code != "CONFLICT" {
		t.Fatalf("expected CONFLICT, got %q", response.Error.Code)
	}
}
