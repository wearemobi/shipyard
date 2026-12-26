package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wearemobi/shipyard/internal/core"
)

func TestCLIEnrichmentFlow(t *testing.T) {
	initWorkspace(t)

	// Seed one object of each work type to exercise grouping and tag filters.
	code, stdout, stderr := runCLI(t,
		"issue", "create",
		"--project", "shipyard",
		"--type", "feature",
		"--title", "Tagged issue",
		"--json",
	)
	if code != 0 {
		t.Fatalf("issue create exit %d stderr=%s", code, stderr)
	}
	_ = requireSuccess[core.Detail[core.Issue]](t, code, stdout, stderr)

	code, stdout, stderr = runCLI(t,
		"spec", "create",
		"--project", "shipyard",
		"--title", "Tagged spec",
		"--json",
	)
	if code != 0 {
		t.Fatalf("spec create exit %d stderr=%s", code, stderr)
	}
	_ = requireSuccess[core.Detail[core.Object]](t, code, stdout, stderr)

	code, stdout, stderr = runCLI(t,
		"task", "create",
		"--project", "shipyard",
		"--type", "build",
		"--title", "Tagged task",
		"--json",
	)
	if code != 0 {
		t.Fatalf("task create exit %d stderr=%s", code, stderr)
	}
	_ = requireSuccess[core.Task](t, code, stdout, stderr)

	// Tags: human add, idempotent JSON add, list usage/object, remove.
	code, stdout, stderr = runCLI(t, "tag", "add", "ISSUE-001", " Backend ", "urgent")
	if code != 0 {
		t.Fatalf("tag add human exit %d stderr=%s", code, stderr)
	}
	if !strings.Contains(stdout, "ISSUE-001") || !strings.Contains(stdout, "backend, urgent") {
		t.Fatalf("unexpected tag add human output: %q", stdout)
	}

	code, stdout, stderr = runCLI(t, "tag", "add", "ISSUE-001", "urgent", "--json")
	idempotent := requireSuccess[core.ObjectTags](t, code, stdout, stderr)
	if strings.Join(idempotent.Tags, ",") != "backend,urgent" {
		t.Fatalf("idempotent tags = %v, want [backend urgent]", idempotent.Tags)
	}

	code, stdout, stderr = runCLI(t, "tag", "add", "ISSUE-001", "bad tag", "--json")
	if code != 2 {
		t.Fatalf("invalid tag exit = %d (stderr: %s), want 2", code, stderr)
	}
	if resp := decodeResponse[struct{}](t, stdout); resp.Error == nil || resp.Error.Code != "INVALID_INPUT" {
		t.Fatalf("invalid tag response = %+v", resp.Error)
	}

	code, stdout, stderr = runCLI(t, "tag", "remove", "ISSUE-001", "missing", "--json")
	if code != 3 {
		t.Fatalf("missing tag remove exit = %d (stderr: %s), want 3", code, stderr)
	}
	if resp := decodeResponse[struct{}](t, stdout); resp.Error == nil || resp.Error.Code != "NOT_FOUND" {
		t.Fatalf("missing tag remove response = %+v", resp.Error)
	}

	// Goal: create (JSON), show --md, update via body-file, stale conflict.
	code, stdout, stderr = runCLI(t, "goal", "create", "--title", "Tagged goal", "--body", "# Goal\n\nv1", "--json")
	goal := requireSuccess[core.Detail[core.Goal]](t, code, stdout, stderr)
	if goal.Item.Key != "GOAL-001" || goal.Item.Status != "active" {
		t.Fatalf("unexpected goal create: %+v", goal.Item)
	}
	if goal.Content == nil || goal.Content.Body != "# Goal\n\nv1" {
		t.Fatalf("unexpected goal content: %+v", goal.Content)
	}

	code, stdout, stderr = runCLI(t, "goal", "show", "GOAL-001", "--md")
	if code != 0 {
		t.Fatalf("goal show --md exit %d stderr=%s", code, stderr)
	}
	if !strings.Contains(stdout, "# GOAL-001: Tagged goal") || !strings.Contains(stdout, "# Goal\n\nv1") {
		t.Fatalf("unexpected goal markdown: %q", stdout)
	}

	goalBodyPath := filepath.Join(t.TempDir(), "goal-v2.md")
	if err := os.WriteFile(goalBodyPath, []byte("v2 body"), 0o600); err != nil {
		t.Fatalf("write goal body file: %v", err)
	}
	code, stdout, stderr = runCLI(t,
		"goal", "update", "GOAL-001",
		"--title", "Tagged goal v2",
		"--status", "achieved",
		"--assignee", "bob",
		"--body-file", goalBodyPath,
		"--if-version", "1",
		"--json",
	)
	updatedGoal := requireSuccess[core.Detail[core.Goal]](t, code, stdout, stderr)
	if updatedGoal.Item.Title != "Tagged goal v2" || updatedGoal.Item.Status != "achieved" || updatedGoal.Item.Version != 2 {
		t.Fatalf("unexpected goal update: %+v", updatedGoal.Item)
	}
	if updatedGoal.Content == nil || updatedGoal.Content.Version != 2 || updatedGoal.Content.Body != "v2 body" {
		t.Fatalf("unexpected updated goal content: %+v", updatedGoal.Content)
	}

	code, stdout, stderr = runCLI(t, "goal", "show", "GOAL-001", "--md", "--version", "1")
	if code != 0 || !strings.Contains(stdout, "# Goal\n\nv1") {
		t.Fatalf("goal show version 1 failed: code=%d stdout=%q stderr=%s", code, stdout, stderr)
	}

	code, stdout, _ = runCLI(t, "goal", "update", "GOAL-001", "--status", "bogus", "--json")
	if code != 2 {
		t.Fatalf("goal invalid status exit = %d, want 2", code)
	}
	if resp := decodeResponse[struct{}](t, stdout); resp.Error == nil || resp.Error.Code != "INVALID_INPUT" {
		t.Fatalf("goal invalid status response = %+v", resp.Error)
	}

	code, stdout, _ = runCLI(t, "goal", "update", "GOAL-001", "--title", "Stale", "--if-version", "1", "--json")
	if code != 4 {
		t.Fatalf("goal stale update exit = %d, want 4", code)
	}
	if resp := decodeResponse[struct{}](t, stdout); resp.Error == nil || resp.Error.Code != "CONFLICT" {
		t.Fatalf("goal stale update response = %+v", resp.Error)
	}

	// Group issue/spec/task under the goal and inspect via --expand.
	for _, obj := range []string{"ISSUE-001", "SPEC-001", "TASK-001"} {
		code, stdout, stderr = runCLI(t, "link", obj, "links_to", "GOAL-001", "--json")
		if code != 0 {
			t.Fatalf("link %s to goal exit %d stdout=%s stderr=%s", obj, code, stdout, stderr)
		}
	}
	code, stdout, stderr = runCLI(t, "goal", "show", "GOAL-001", "--expand", "--json")
	expanded := requireSuccess[core.ExpandedDetail[core.Goal]](t, code, stdout, stderr)
	if len(expanded.LinkedObjects) != 3 {
		t.Fatalf("expanded goal links = %+v, want 3 linked objects", expanded.LinkedObjects)
	}

	// Tags on spec/task/goal for filter coverage.
	for _, obj := range []string{"SPEC-001", "TASK-001", "GOAL-001"} {
		code, stdout, stderr = runCLI(t, "tag", "add", obj, "backend", "--json")
		if code != 0 {
			t.Fatalf("tag add %s exit %d stdout=%s stderr=%s", obj, code, stdout, stderr)
		}
	}
	code, stdout, stderr = runCLI(t, "tag", "list", "--json")
	usage := requireSuccess[[]core.TagUsage](t, code, stdout, stderr)
	if len(usage) != 2 || usage[0].Name != "backend" || usage[0].ObjectCount != 4 || usage[1].Name != "urgent" || usage[1].ObjectCount != 1 {
		t.Fatalf("unexpected tag usage: %+v", usage)
	}
	code, stdout, stderr = runCLI(t, "tag", "list", "ISSUE-001", "--json")
	issueTags := requireSuccess[core.ObjectTags](t, code, stdout, stderr)
	if strings.Join(issueTags.Tags, ",") != "backend,urgent" {
		t.Fatalf("issue tags = %v, want [backend urgent]", issueTags.Tags)
	}
	code, stdout, stderr = runCLI(t, "tag", "list", "ISSUE-001")
	if code != 0 || !strings.Contains(stdout, "TAG") || !strings.Contains(stdout, "backend") || !strings.Contains(stdout, "urgent") {
		t.Fatalf("unexpected tag list human output: code=%d stdout=%q stderr=%s", code, stdout, stderr)
	}

	// --tag filters on board, search and work list commands.
	code, stdout, stderr = runCLI(t, "issue", "list", "--tag", "backend", "--json")
	issues := requireSuccess[core.Page[core.Object]](t, code, stdout, stderr)
	if issues.Total != 1 || issues.Items[0].Key != "ISSUE-001" {
		t.Fatalf("unexpected tagged issue list: %+v", issues)
	}
	code, stdout, stderr = runCLI(t, "spec", "list", "--tag", "backend", "--json")
	specs := requireSuccess[core.Page[core.Object]](t, code, stdout, stderr)
	if specs.Total != 1 || specs.Items[0].Key != "SPEC-001" {
		t.Fatalf("unexpected tagged spec list: %+v", specs)
	}
	code, stdout, stderr = runCLI(t, "task", "list", "--tag", "backend", "--json")
	tasks := requireSuccess[core.Page[core.Task]](t, code, stdout, stderr)
	if tasks.Total != 1 || tasks.Items[0].Key != "TASK-001" {
		t.Fatalf("unexpected tagged task list: %+v", tasks)
	}
	code, stdout, stderr = runCLI(t, "board", "--tag", "backend", "--json")
	board := requireSuccess[core.BoardView](t, code, stdout, stderr)
	boardItems := 0
	for _, column := range board.Cols {
		boardItems += len(column.Items)
	}
	if boardItems != 4 {
		t.Fatalf("board tagged items = %d, want 4", boardItems)
	}
	code, stdout, stderr = runCLI(t, "search", "Tagged", "--tag", "backend", "--json")
	search := requireSuccess[core.Page[core.Object]](t, code, stdout, stderr)
	if search.Total != 4 {
		t.Fatalf("search tagged items = %d, want 4", search.Total)
	}
	code, stdout, _ = runCLI(t, "board", "--tag", "bad tag", "--json")
	if code != 2 {
		t.Fatalf("board invalid tag exit = %d, want 2", code)
	}
	if resp := decodeResponse[struct{}](t, stdout); resp.Error == nil || resp.Error.Code != "INVALID_INPUT" {
		t.Fatalf("board invalid tag response = %+v", resp.Error)
	}

	// Comments: add via --body/--body-file/--body -, list, show, update, delete.
	code, stdout, stderr = runCLI(t, "comment", "add", "ISSUE-001", "--body", "First comment", "--json")
	firstComment := requireSuccess[core.Comment](t, code, stdout, stderr)
	if firstComment.Key != "COMMENT-001" || firstComment.ObjectKey != "ISSUE-001" || firstComment.Author != "alice" {
		t.Fatalf("unexpected first comment: %+v", firstComment)
	}

	commentPath := filepath.Join(t.TempDir(), "comment.md")
	if err := os.WriteFile(commentPath, []byte("Second from file"), 0o600); err != nil {
		t.Fatalf("write comment file: %v", err)
	}
	code, stdout, stderr = runCLI(t, "comment", "add", "ISSUE-001", "--body-file", commentPath, "--json")
	secondComment := requireSuccess[core.Comment](t, code, stdout, stderr)
	if secondComment.Key != "COMMENT-002" || secondComment.Body != "Second from file" {
		t.Fatalf("unexpected second comment: %+v", secondComment)
	}

	code, stdout, stderr = runCLIWithStdin(t, "Third from stdin", "comment", "add", "ISSUE-001", "--body", "-", "--json")
	thirdComment := requireSuccess[core.Comment](t, code, stdout, stderr)
	if thirdComment.Key != "COMMENT-003" || thirdComment.Body != "Third from stdin" {
		t.Fatalf("unexpected third comment: %+v", thirdComment)
	}

	code, stdout, stderr = runCLI(t, "comment", "list", "ISSUE-001", "--json")
	comments := requireSuccess[[]core.Comment](t, code, stdout, stderr)
	if len(comments) != 3 || comments[0].Key != "COMMENT-001" || comments[2].Key != "COMMENT-003" {
		t.Fatalf("unexpected comment list: %+v", comments)
	}
	code, stdout, stderr = runCLI(t, "comment", "list", "ISSUE-001")
	if code != 0 || !strings.Contains(stdout, "COMMENT-001") || !strings.Contains(stdout, "First comment") || !strings.Contains(stdout, "COMMENT-003") {
		t.Fatalf("unexpected comment list human output: code=%d stdout=%q stderr=%s", code, stdout, stderr)
	}

	code, stdout, stderr = runCLI(t, "comment", "show", "COMMENT-001", "--json")
	shownComment := requireSuccess[core.Comment](t, code, stdout, stderr)
	if shownComment.Body != "First comment" {
		t.Fatalf("unexpected shown comment: %+v", shownComment)
	}
	code, stdout, _ = runCLI(t, "comment", "show", "COMMENT-001")
	if code != 0 || !strings.Contains(stdout, "KEY:") || !strings.Contains(stdout, "COMMENT-001") {
		t.Fatalf("unexpected comment show human output: code=%d stdout=%q", code, stdout)
	}

	code, stdout, stderr = runCLI(t, "comment", "update", "COMMENT-001", "--body", "Updated first comment", "--json")
	updatedComment := requireSuccess[core.Comment](t, code, stdout, stderr)
	if updatedComment.Body != "Updated first comment" {
		t.Fatalf("unexpected updated comment: %+v", updatedComment)
	}

	code, stdout, stderr = runCLI(t, "comment", "delete", "COMMENT-002", "--json")
	deleteResult := requireSuccess[struct {
		Key     string `json:"key"`
		Deleted bool   `json:"deleted"`
	}](t, code, stdout, stderr)
	if deleteResult.Key != "COMMENT-002" || !deleteResult.Deleted {
		t.Fatalf("unexpected delete result: %+v", deleteResult)
	}
	code, stdout, stderr = runCLI(t, "comment", "delete", "COMMENT-003")
	if code != 0 || !strings.Contains(stdout, "deleted COMMENT-003") {
		t.Fatalf("unexpected delete human output: code=%d stdout=%q stderr=%s", code, stdout, stderr)
	}

	// Deterministic errors for comments.
	code, stdout, _ = runCLI(t, "comment", "add", "ISSUE-001", "--body", "   ", "--json")
	if code != 2 {
		t.Fatalf("empty comment body exit = %d, want 2", code)
	}
	if resp := decodeResponse[struct{}](t, stdout); resp.Error == nil || resp.Error.Code != "INVALID_INPUT" {
		t.Fatalf("empty comment body response = %+v", resp.Error)
	}
	code, stdout, _ = runCLI(t, "comment", "show", "COMMENT-999", "--json")
	if code != 3 {
		t.Fatalf("missing comment exit = %d, want 3", code)
	}
	if resp := decodeResponse[struct{}](t, stdout); resp.Error == nil || resp.Error.Code != "NOT_FOUND" {
		t.Fatalf("missing comment response = %+v", resp.Error)
	}
	code, stdout, _ = runCLI(t, "comment", "add", "ISSUE-999", "--body", "hi", "--json")
	if code != 3 {
		t.Fatalf("comment missing object exit = %d, want 3", code)
	}
	if resp := decodeResponse[struct{}](t, stdout); resp.Error == nil || resp.Error.Code != "NOT_FOUND" {
		t.Fatalf("comment missing object response = %+v", resp.Error)
	}

	// Object activity log exposes tag and comment events.
	code, stdout, stderr = runCLI(t, "log", "ISSUE-001", "--json")
	activities := requireSuccess[[]core.Activity](t, code, stdout, stderr)
	seenActions := map[string]bool{}
	for _, activity := range activities {
		seenActions[activity.Action] = true
	}
	if !seenActions["tag"] || !seenActions["comment"] {
		t.Fatalf("log actions = %v, want tag and comment", seenActions)
	}
}
