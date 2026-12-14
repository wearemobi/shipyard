package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wearemobi/shipyard/internal/core"
	"github.com/wearemobi/shipyard/internal/store/sqlite"
)

func TestCLITaskCreateUpdateAndShowMD(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	if code, _, stderr := runCLI(t, "init", "--user", "alice"); code != 0 {
		t.Fatalf("expected init exit code 0, got %d (stderr: %s)", code, stderr)
	}
	if code, _, stderr := runCLI(t, "project", "create", "shipyard", "--name", "ShipYard", "--json"); code != 0 {
		t.Fatalf("expected project create exit code 0, got %d (stderr: %s)", code, stderr)
	}

	bodyFile := filepath.Join(dir, "task.md")
	if err := os.WriteFile(bodyFile, []byte("Initial task body."), 0o600); err != nil {
		t.Fatalf("write body file: %v", err)
	}

	code, stdout, stderr := runCLI(t,
		"task", "create",
		"--project", "shipyard",
		"--type", "build",
		"--title", "Implement task CLI",
		"--ref", "https://example.com/shipyard/pull/1",
		"--body-file", bodyFile,
		"--json",
	)
	created := requireSuccess[core.Task](t, code, stdout, stderr)
	if created.Key != "TASK-001" {
		t.Fatalf("expected key TASK-001, got %q", created.Key)
	}
	if created.TaskType != core.TaskBuild {
		t.Fatalf("expected task type build, got %q", created.TaskType)
	}
	if created.Status != "open" {
		t.Fatalf("expected status open, got %q", created.Status)
	}
	if created.Version != 1 {
		t.Fatalf("expected version 1, got %d", created.Version)
	}
	if created.Author != "alice" {
		t.Fatalf("expected author alice, got %q", created.Author)
	}
	if created.ExternalRef == nil || *created.ExternalRef != "https://example.com/shipyard/pull/1" {
		t.Fatalf("expected external ref to be stored, got %v", created.ExternalRef)
	}

	code, stdout, stderr = runCLI(t,
		"task", "update", created.Key,
		"--status", "in_progress",
		"--ref", "https://example.com/shipyard/pull/2",
		"--body", "Updated task body.",
		"--if-version", "1",
		"--json",
	)
	updated := requireSuccess[core.Task](t, code, stdout, stderr)
	if updated.Version != 2 {
		t.Fatalf("expected updated version 2, got %d", updated.Version)
	}
	if updated.Status != "in_progress" {
		t.Fatalf("expected updated status in_progress, got %q", updated.Status)
	}
	if updated.ExternalRef == nil || *updated.ExternalRef != "https://example.com/shipyard/pull/2" {
		t.Fatalf("expected updated external ref, got %v", updated.ExternalRef)
	}
	if updated.Title != created.Title {
		t.Fatalf("expected title %q to be preserved, got %q", created.Title, updated.Title)
	}

	code, stdout, stderr = runCLI(t, "task", "show", created.Key, "--md")
	if code != 0 {
		t.Fatalf("expected task show --md exit code 0, got %d (stderr: %s)", code, stderr)
	}
	for _, want := range []string{"# TASK-001: Implement task CLI", "Updated task body."} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("expected markdown output to contain %q, got %q", want, stdout)
		}
	}

	code, stdout, stderr = runCLI(t, "task", "show", created.Key, "--version", "1", "--md")
	if code != 0 {
		t.Fatalf("expected task show --version 1 --md exit code 0, got %d (stderr: %s)", code, stderr)
	}
	if !strings.Contains(stdout, "Initial task body.") {
		t.Fatalf("expected version 1 body, got %q", stdout)
	}

	code, stdout, stderr = runCLI(t, "task", "show", created.Key, "--json")
	shown := requireSuccess[core.Task](t, code, stdout, stderr)
	if shown.Key != created.Key || shown.Version != 2 {
		t.Fatalf("expected shown task %q at version 2, got %q at version %d", created.Key, shown.Key, shown.Version)
	}

	code, stdout, stderr = runCLI(t, "task", "list", "--type", "build", "--json")
	page := requireSuccess[core.Page[core.Task]](t, code, stdout, stderr)
	if page.Total != 1 || len(page.Items) != 1 {
		t.Fatalf("expected 1 listed task, got total %d and %d items", page.Total, len(page.Items))
	}
	if page.Items[0].Key != created.Key {
		t.Fatalf("expected listed key %q, got %q", created.Key, page.Items[0].Key)
	}

	code, stdout, _ = runCLI(t, "task", "update", created.Key, "--status", "done", "--if-version", "1", "--json")
	if code != 4 {
		t.Fatalf("expected conflict exit code 4, got %d", code)
	}
	response := decodeResponse[struct{}](t, stdout)
	if response.OK || response.Error == nil {
		t.Fatalf("expected error response, got %s", stdout)
	}
	if response.Error.Code != "CONFLICT" {
		t.Fatalf("expected CONFLICT, got %q", response.Error.Code)
	}
}

func TestCLITaskClaimAndRelease(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	if code, _, stderr := runCLI(t, "init", "--user", "alice"); code != 0 {
		t.Fatalf("expected init exit code 0, got %d (stderr: %s)", code, stderr)
	}
	if code, _, stderr := runCLI(t, "project", "create", "shipyard", "--name", "ShipYard", "--json"); code != 0 {
		t.Fatalf("expected project create exit code 0, got %d (stderr: %s)", code, stderr)
	}

	code, stdout, stderr := runCLI(t,
		"task", "create",
		"--project", "shipyard",
		"--type", "triage",
		"--title", "Claimable task",
		"--json",
	)
	created := requireSuccess[core.Task](t, code, stdout, stderr)
	if created.Key != "TASK-001" {
		t.Fatalf("expected key TASK-001, got %q", created.Key)
	}

	code, stdout, stderr = runCLI(t, "task", "claim", created.Key, "--json")
	claimed := requireSuccess[core.Task](t, code, stdout, stderr)
	if claimed.Assignee == nil || *claimed.Assignee != "alice" {
		t.Fatalf("expected assignee alice after claim, got %v", claimed.Assignee)
	}

	code, stdout, _ = runCLI(t, "task", "claim", created.Key, "--json")
	if code != 4 {
		t.Fatalf("expected second claim conflict exit code 4, got %d", code)
	}
	response := decodeResponse[struct{}](t, stdout)
	if response.OK || response.Error == nil {
		t.Fatalf("expected error response, got %s", stdout)
	}
	if response.Error.Code != "CONFLICT" {
		t.Fatalf("expected CONFLICT, got %q", response.Error.Code)
	}

	code, stdout, stderr = runCLI(t, "task", "release", created.Key, "--json")
	released := requireSuccess[core.Task](t, code, stdout, stderr)
	if released.Assignee != nil {
		t.Fatalf("expected no assignee after release, got %v", released.Assignee)
	}

	code, stdout, _ = runCLI(t, "task", "release", created.Key, "--json")
	if code != 4 {
		t.Fatalf("expected second release conflict exit code 4, got %d", code)
	}
	response = decodeResponse[struct{}](t, stdout)
	if response.OK || response.Error == nil {
		t.Fatalf("expected error response, got %s", stdout)
	}
	if response.Error.Code != "CONFLICT" {
		t.Fatalf("expected CONFLICT, got %q", response.Error.Code)
	}
}

func TestCLITaskShowExpand(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	if code, _, stderr := runCLI(t, "init", "--user", "alice"); code != 0 {
		t.Fatalf("init workspace: exit %d stderr=%s", code, stderr)
	}

	ctx := context.Background()
	store, err := sqlite.Open(ctx, filepath.Join(dir, ".shipyard", "shipyard.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	app, err := core.New(store, core.WithUserContext(core.UserContext{User: "alice"}))
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	project, err := app.CreateProject(ctx, core.CreateProjectInput{Slug: "shipyard", Title: "ShipYard"})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	issue, err := app.CreateIssue(ctx, core.CreateIssueInput{ProjectRef: project.Key, IssueType: core.IssueFeature, Title: "Parent issue"})
	if err != nil {
		t.Fatalf("create issue: %v", err)
	}
	task, err := app.CreateTask(ctx, core.CreateTaskInput{
		IssueKey:   &issue.Item.Key,
		ProjectRef: &project.Key,
		TaskType:   core.TaskBuild,
		Title:      "Build it",
	})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	if code, _, stderr := runCLI(t, "link", task.Item.Key, "blocks", issue.Item.Key); code != 0 {
		t.Fatalf("link task blocks issue: exit %d stderr=%s", code, stderr)
	}

	// No-regression: JSON without --expand returns Task item.
	code, stdout, stderr := runCLI(t, "task", "show", task.Item.Key, "--json")
	shown := requireSuccess[core.Task](t, code, stdout, stderr)
	if shown.Key != task.Item.Key {
		t.Fatalf("expected task %q, got %q", task.Item.Key, shown.Key)
	}

	// Expand JSON.
	code, stdout, stderr = runCLI(t, "task", "show", task.Item.Key, "--expand", "--json")
	expanded := requireSuccess[core.ExpandedDetail[core.Task]](t, code, stdout, stderr)
	if expanded.Item.Key != task.Item.Key {
		t.Fatalf("expected expanded task key %q, got %q", task.Item.Key, expanded.Item.Key)
	}
	foundIssue := false
	for _, obj := range expanded.LinkedObjects {
		if obj.Key == issue.Item.Key {
			foundIssue = true
		}
	}
	if !foundIssue {
		t.Fatalf("expected linked issue %q, got %+v", issue.Item.Key, expanded.LinkedObjects)
	}
	foundLink := false
	for _, l := range expanded.Links {
		if l.SrcKey == "" || l.DstKey == "" {
			t.Fatalf("expected src/dst key populated, got %+v", l)
		}
		if l.SrcKey == task.Item.Key && l.DstKey == issue.Item.Key && l.LinkType == core.LinkBlocks {
			foundLink = true
		}
	}
	if !foundLink {
		t.Fatalf("expected task blocks issue link, got %+v", expanded.Links)
	}

	// Expand human.
	code, stdout, stderr = runCLI(t, "task", "show", task.Item.Key, "--expand")
	if code != 0 {
		t.Fatalf("task show --expand failed: exit %d stderr=%s", code, stderr)
	}
	for _, want := range []string{"LINKS:", "LINK_TYPE", "DIRECTION", "KEY", "STATUS", "TITLE", "blocks", "out", issue.Item.Key} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("expected human expanded task output to contain %q, got:\n%s", want, stdout)
		}
	}
}
