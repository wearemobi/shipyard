package cli

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wearemobi/shipyard/internal/core"
	"github.com/wearemobi/shipyard/internal/store/sqlite"
)

func stringRef(value string) *string {
	return &value
}

// seedBoardWorkspace inicializa un workspace temporal y crea fixtures de
// issue/spec/task vía core.App (los comandos `sy issue`/`sy task` viven en
// otros slices y pueden correr en paralelo).
func seedBoardWorkspace(t *testing.T) {
	t.Helper()

	dir := t.TempDir()
	t.Chdir(dir)

	if code, _, stderr := runCLI(t, "init", "--user", "alice"); code != 0 {
		t.Fatalf("init workspace: exit %d (stderr: %s)", code, stderr)
	}

	ctx := context.Background()
	store, err := sqlite.Open(ctx, filepath.Join(dir, ".shipyard", "shipyard.db"))
	if err != nil {
		t.Fatalf("open fixture store: %v", err)
	}
	closed := false
	t.Cleanup(func() {
		if !closed {
			_ = store.Close()
		}
	})

	app, err := core.New(store, core.WithUserContext(core.UserContext{User: "alice"}))
	if err != nil {
		t.Fatalf("build fixture app: %v", err)
	}

	project, err := app.CreateProject(ctx, core.CreateProjectInput{
		Slug:  "shipyard",
		Title: "ShipYard",
	})
	if err != nil {
		t.Fatalf("seed project: %v", err)
	}

	issue, err := app.CreateIssue(ctx, core.CreateIssueInput{
		ProjectRef: project.Key,
		IssueType:  core.IssueFeature,
		Title:      "Core flow",
	})
	if err != nil {
		t.Fatalf("seed issue: %v", err)
	}

	spec, err := app.CreateSpec(ctx, core.CreateSpecInput{
		IssueKey: stringRef(issue.Item.Key),
		Title:    "Core spec",
	})
	if err != nil {
		t.Fatalf("seed spec: %v", err)
	}

	if _, err := app.CreateTask(ctx, core.CreateTaskInput{
		SpecKey:    stringRef(spec.Item.Key),
		IssueKey:   stringRef(issue.Item.Key),
		ProjectRef: stringRef(project.Key),
		TaskType:   core.TaskBuild,
		Title:      "Build board",
	}); err != nil {
		t.Fatalf("seed open task: %v", err)
	}

	inProgress, err := app.CreateTask(ctx, core.CreateTaskInput{
		SpecKey:    stringRef(spec.Item.Key),
		IssueKey:   stringRef(issue.Item.Key),
		ProjectRef: stringRef(project.Key),
		TaskType:   core.TaskBuild,
		Title:      "Wire filters",
	})
	if err != nil {
		t.Fatalf("seed in-progress task: %v", err)
	}
	if _, err := app.UpdateObject(ctx, core.UpdateObjectInput{
		Key:    inProgress.Item.Key,
		Status: stringRef("in_progress"),
	}); err != nil {
		t.Fatalf("advance in-progress task: %v", err)
	}

	reviewTask, err := app.CreateTask(ctx, core.CreateTaskInput{
		SpecKey:     stringRef(spec.Item.Key),
		IssueKey:    stringRef(issue.Item.Key),
		ProjectRef:  stringRef(project.Key),
		TaskType:    core.TaskReview,
		Title:       "Review board",
		ExternalRef: stringRef("https://github.com/wearemobi/shipyard/pull/6"),
		Assignee:    stringRef("bob"),
	})
	if err != nil {
		t.Fatalf("seed review task: %v", err)
	}
	if _, err := app.UpdateObject(ctx, core.UpdateObjectInput{
		Key:    reviewTask.Item.Key,
		Status: stringRef("in_review"),
	}); err != nil {
		t.Fatalf("advance review task: %v", err)
	}

	if err := store.Close(); err != nil {
		t.Fatalf("close fixture store: %v", err)
	}
	closed = true
}

func TestCLISprintBoardAndReview(t *testing.T) {
	seedBoardWorkspace(t)

	code, stdout, stderr := runCLI(t,
		"sprint", "create",
		"--title", "Sprint 1",
		"--goal", "Launch contact page",
		"--acceptance", "All flows green",
		"--starts", "2026-01-05",
		"--ends", "2026-01-16",
		"--release", "v0.1.0",
		"--json",
	)
	created := requireSuccess[core.Sprint](t, code, stdout, stderr)
	if created.Key != "SPRINT-001" {
		t.Fatalf("expected sprint key SPRINT-001, got %q", created.Key)
	}
	if created.Status != "planned" {
		t.Fatalf("expected planned status, got %q", created.Status)
	}
	if created.Goal != "Launch contact page" {
		t.Fatalf("expected goal %q, got %q", "Launch contact page", created.Goal)
	}
	if created.StartsAt == nil || *created.StartsAt != "2026-01-05" {
		t.Fatalf("expected starts_at 2026-01-05, got %v", created.StartsAt)
	}
	if created.EndsAt == nil || *created.EndsAt != "2026-01-16" {
		t.Fatalf("expected ends_at 2026-01-16, got %v", created.EndsAt)
	}

	code, stdout, stderr = runCLI(t, "sprint", "list", "--json")
	sprints := requireSuccess[[]core.Sprint](t, code, stdout, stderr)
	if len(sprints) != 1 || sprints[0].Key != created.Key {
		t.Fatalf("expected one sprint %q, got %+v", created.Key, sprints)
	}

	code, stdout, stderr = runCLI(t, "sprint", "show", created.Key, "--json")
	shown := requireSuccess[core.Sprint](t, code, stdout, stderr)
	if shown.Key != created.Key || shown.Title != "Sprint 1" {
		t.Fatalf("unexpected sprint detail: %+v", shown)
	}

	code, stdout, stderr = runCLI(t,
		"sprint", "update", created.Key,
		"--status", "active",
		"--goal", "Launch hardened",
		"--acceptance", "Board and queue green",
		"--if-version", "1",
		"--json",
	)
	updated := requireSuccess[core.Sprint](t, code, stdout, stderr)
	if updated.Status != "active" {
		t.Fatalf("expected active status, got %q", updated.Status)
	}
	if updated.Goal != "Launch hardened" {
		t.Fatalf("expected updated goal, got %q", updated.Goal)
	}
	if updated.Version != 2 {
		t.Fatalf("expected version 2, got %d", updated.Version)
	}

	for _, key := range []string{"TASK-001", "TASK-002", "TASK-003"} {
		if code, _, stderr := runCLI(t, "link", key, "links_to", created.Key); code != 0 {
			t.Fatalf("link %s to sprint: exit %d (stderr: %s)", key, code, stderr)
		}
	}

	code, stdout, stderr = runCLI(t, "board", "--sprint", created.Key, "--json")
	view := requireSuccess[core.BoardView](t, code, stdout, stderr)
	if view.Sprint == nil || view.Sprint.Key != created.Key {
		t.Fatalf("expected board sprint %q, got %+v", created.Key, view.Sprint)
	}
	columns := make(map[string]map[string]bool, len(view.Cols))
	for _, column := range view.Cols {
		keys := make(map[string]bool, len(column.Items))
		for _, item := range column.Items {
			keys[item.Key] = true
		}
		columns[column.Status] = keys
	}
	for status, key := range map[string]string{
		"open":        "TASK-001",
		"in_progress": "TASK-002",
		"in_review":   "TASK-003",
	} {
		if !columns[status][key] {
			t.Fatalf("expected %s in board column %q, got %+v", key, status, view.Cols)
		}
	}

	code, stdout, stderr = runCLI(t, "board", "--sprint", created.Key)
	if code != 0 {
		t.Fatalf("human board: exit %d (stderr: %s)", code, stderr)
	}
	for _, want := range []string{
		"sprint: SPRINT-001",
		"[open]",
		"[in_progress]",
		"[in_review]",
		"TASK-001",
		"TASK-002",
		"TASK-003",
	} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("expected human board to contain %q, got:\n%s", want, stdout)
		}
	}

	code, stdout, stderr = runCLI(t, "review", "--json")
	queue := requireSuccess[[]core.Task](t, code, stdout, stderr)
	if len(queue) != 1 {
		t.Fatalf("expected one review task, got %+v", queue)
	}
	review := queue[0]
	if review.Key != "TASK-003" || review.Status != "in_review" {
		t.Fatalf("unexpected review task: %+v", review)
	}
	if review.ExternalRef == nil || *review.ExternalRef != "https://github.com/wearemobi/shipyard/pull/6" {
		t.Fatalf("expected review external_ref, got %v", review.ExternalRef)
	}

	code, stdout, stderr = runCLI(t, "review")
	if code != 0 {
		t.Fatalf("human review: exit %d (stderr: %s)", code, stderr)
	}
	for _, want := range []string{
		"TASK-003",
		"in_review",
		"https://github.com/wearemobi/shipyard/pull/6",
	} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("expected human review to contain %q, got:\n%s", want, stdout)
		}
	}

	code, stdout, stderr = runCLI(t, "review", "--assignee", "bob", "--json")
	bobQueue := requireSuccess[[]core.Task](t, code, stdout, stderr)
	if len(bobQueue) != 1 || bobQueue[0].Key != "TASK-003" {
		t.Fatalf("expected bob's review task, got %+v", bobQueue)
	}

	code, stdout, stderr = runCLI(t, "review", "--assignee", "alice", "--json")
	aliceQueue := requireSuccess[[]core.Task](t, code, stdout, stderr)
	if len(aliceQueue) != 0 {
		t.Fatalf("expected an empty review queue for alice, got %+v", aliceQueue)
	}
}

func TestCLILinkAndUnlink(t *testing.T) {
	seedBoardWorkspace(t)

	code, stdout, stderr := runCLI(t, "link", "ISSUE-001", "links_to", "TASK-001", "--json")
	linked := requireSuccess[linkResult](t, code, stdout, stderr)
	if linked.Src != "ISSUE-001" || linked.LinkType != core.LinkLinksTo || linked.Dst != "TASK-001" {
		t.Fatalf("unexpected links_to result: %+v", linked)
	}
	if linked.Removed {
		t.Fatalf("expected link result to keep removed=false")
	}

	code, stdout, stderr = runCLI(t, "link", "TASK-002", "blocks", "TASK-001", "--json")
	blocked := requireSuccess[linkResult](t, code, stdout, stderr)
	if blocked.LinkType != core.LinkBlocks {
		t.Fatalf("expected blocks link, got %+v", blocked)
	}

	code, stdout, stderr = runCLI(t, "unlink", "TASK-002", "blocks", "TASK-001", "--json")
	removed := requireSuccess[linkResult](t, code, stdout, stderr)
	if !removed.Removed || removed.LinkType != core.LinkBlocks {
		t.Fatalf("unexpected unlink result: %+v", removed)
	}

	for _, tc := range []struct {
		name string
		args []string
	}{
		{
			name: "invalid link type",
			args: []string{"link", "TASK-001", "bogus", "ISSUE-001", "--json"},
		},
		{
			name: "self link",
			args: []string{"link", "TASK-001", "blocks", "TASK-001", "--json"},
		},
		{
			name: "invalid unlink type",
			args: []string{"unlink", "TASK-001", "bogus", "ISSUE-001", "--json"},
		},
	} {
		code, stdout, _ := runCLI(t, tc.args...)
		if code != 2 {
			t.Fatalf("%s: expected exit code 2, got %d", tc.name, code)
		}
		response := decodeResponse[struct{}](t, stdout)
		if response.OK || response.Error == nil {
			t.Fatalf("%s: expected error response, got %s", tc.name, stdout)
		}
		if response.Error.Code != "INVALID_INPUT" {
			t.Fatalf("%s: expected INVALID_INPUT, got %q", tc.name, response.Error.Code)
		}
	}
}

func TestCLIBoardShowsActiveBlockers(t *testing.T) {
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
	blocker, err := app.CreateIssue(ctx, core.CreateIssueInput{ProjectRef: project.Key, IssueType: core.IssueBug, Title: "Blocker"})
	if err != nil {
		t.Fatalf("create blocker issue: %v", err)
	}
	blocked, err := app.CreateIssue(ctx, core.CreateIssueInput{ProjectRef: project.Key, IssueType: core.IssueFeature, Title: "Blocked"})
	if err != nil {
		t.Fatalf("create blocked issue: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	if code, _, stderr := runCLI(t, "link", blocker.Item.Key, "blocks", blocked.Item.Key); code != 0 {
		t.Fatalf("link blocker: exit %d stderr=%s", code, stderr)
	}

	code, stdout, stderr := runCLI(t, "board", "--project", "shipyard", "--json")
	view := requireSuccess[core.BoardView](t, code, stdout, stderr)
	got := view.BlockedBy[blocked.Item.Key]
	if len(got) != 1 || got[0] != blocker.Item.Key {
		t.Fatalf("expected blocked_by[%s]=[%s], got %+v", blocked.Item.Key, blocker.Item.Key, view.BlockedBy)
	}

	code, stdout, stderr = runCLI(t, "board", "--project", "shipyard")
	if code != 0 {
		t.Fatalf("board human failed: exit %d stderr=%s", code, stderr)
	}
	for _, want := range []string{"BLOCKED_BY", blocker.Item.Key, blocked.Item.Key} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("expected human board to contain %q, got:\n%s", want, stdout)
		}
	}

	// When blocker is done, it should no longer block.
	if code, _, stderr := runCLI(t, "issue", "update", blocker.Item.Key, "--status", "done", "--json"); code != 0 {
		t.Fatalf("update blocker to done failed: exit %d stderr=%s", code, stderr)
	}

	code, stdout, stderr = runCLI(t, "board", "--project", "shipyard", "--json")
	view = requireSuccess[core.BoardView](t, code, stdout, stderr)
	if blockers, ok := view.BlockedBy[blocked.Item.Key]; ok && len(blockers) > 0 {
		t.Fatalf("expected no active blockers after done, got %+v", view.BlockedBy)
	}
}
