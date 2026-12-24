package core_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/wearemobi/shipyard/internal/core"
)

func TestGoalCRUDAndStatuses(t *testing.T) {
	ctx := context.Background()
	store := newStore(t)
	app := newApp(t, store, "alice")

	if _, err := app.CreateGoal(ctx, core.CreateGoalInput{Title: "  "}); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("empty goal title error = %v, want ErrInvalidInput", err)
	}

	goal, err := app.CreateGoal(ctx, core.CreateGoalInput{
		Title: "Ship v0.5",
		Body:  ptr("# Goal\n\nDeliver enrichment."),
	})
	mustNoError(t, err, "create goal")
	if goal.Item.Key != "GOAL-001" || goal.Item.Status != "active" || goal.Item.Type != core.TypeGoal {
		t.Fatalf("unexpected goal: %+v", goal.Item)
	}
	if goal.Content == nil || goal.Content.Version != 1 || !strings.Contains(goal.Content.Body, "Deliver enrichment") {
		t.Fatalf("unexpected goal content: %+v", goal.Content)
	}

	got, err := app.GetGoal(ctx, "GOAL-001")
	mustNoError(t, err, "get goal")
	if got.Item.ID != goal.Item.ID {
		t.Fatalf("goal mismatch: %s vs %s", got.Item.ID, goal.Item.ID)
	}

	updated, err := app.UpdateObject(ctx, core.UpdateObjectInput{
		Key:      "GOAL-001",
		Title:    ptr("Ship v0.5 cleanly"),
		Status:   ptr("achieved"),
		Assignee: ptr("bob"),
		Body:     ptr("v2 body"),
	})
	mustNoError(t, err, "update goal via UpdateObject")
	if updated.Item.Title != "Ship v0.5 cleanly" || updated.Item.Status != "achieved" {
		t.Fatalf("unexpected updated goal: %+v", updated.Item)
	}
	if updated.Item.Assignee == nil || *updated.Item.Assignee != "bob" {
		t.Fatalf("unexpected goal assignee: %+v", updated.Item.Assignee)
	}
	if updated.Content == nil || updated.Content.Version != 2 || updated.Content.Body != "v2 body" {
		t.Fatalf("unexpected updated goal content: %+v", updated.Content)
	}

	_, err = app.UpdateObject(ctx, core.UpdateObjectInput{
		Key:             "GOAL-001",
		Title:           ptr("Stale"),
		ExpectedVersion: ptr(1),
	})
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("stale goal update error = %v, want ErrConflict", err)
	}

	_, err = app.UpdateObject(ctx, core.UpdateObjectInput{
		Key:    "GOAL-001",
		Status: ptr("bogus"),
	})
	if !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("invalid goal status error = %v, want ErrInvalidInput", err)
	}

	goals, err := app.ListGoals(ctx, core.ListFilter{Status: ptr("achieved"), SortBy: "key"})
	mustNoError(t, err, "list achieved goals")
	if goals.Total != 1 || goals.Items[0].Key != "GOAL-001" {
		t.Fatalf("unexpected goals page: %+v", goals)
	}

	if _, err := app.GetGoal(ctx, "GOAL-999"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("missing goal error = %v, want ErrNotFound", err)
	}
}

func TestTagsLifecycle(t *testing.T) {
	ctx := context.Background()
	store := newStore(t)
	app := newApp(t, store, "alice")
	project := mustCreateProject(t, app)

	issue, err := app.CreateIssue(ctx, core.CreateIssueInput{
		ProjectRef: project.Slug,
		IssueType:  core.IssueFeature,
		Title:      "Tagged issue",
	})
	mustNoError(t, err, "create issue")
	task, err := app.CreateTask(ctx, core.CreateTaskInput{
		ProjectRef: ptr(project.Slug),
		TaskType:   core.TaskBuild,
		Title:      "Tagged task",
	})
	mustNoError(t, err, "create task")

	for _, bad := range []string{"", "   ", "UPPER space", "bad!", strings.Repeat("a", 65)} {
		if _, err := app.AddTags(ctx, issue.Item.Key, []string{bad}); !errors.Is(err, core.ErrInvalidInput) {
			t.Fatalf("AddTags(%q) error = %v, want ErrInvalidInput", bad, err)
		}
	}
	if _, err := app.AddTags(ctx, issue.Item.Key, nil); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("AddTags(nil) error = %v, want ErrInvalidInput", err)
	}
	if _, err := app.AddTags(ctx, "ISSUE-999", []string{"backend"}); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("AddTags missing object error = %v, want ErrNotFound", err)
	}

	result, err := app.AddTags(ctx, issue.Item.Key, []string{" Backend ", "urgent", "backend"})
	mustNoError(t, err, "add tags to issue")
	if result.Object != "ISSUE-001" {
		t.Fatalf("tags object = %q, want ISSUE-001", result.Object)
	}
	if strings.Join(result.Tags, ",") != "backend,urgent" {
		t.Fatalf("issue tags = %v, want [backend urgent]", result.Tags)
	}

	// Re-adding is idempotent and does not create duplicate activity entries.
	_, err = app.AddTags(ctx, issue.Item.Key, []string{"backend"})
	mustNoError(t, err, "idempotent add tags")
	logEntries, err := app.Log(ctx, &issue.Item.Key, 50)
	mustNoError(t, err, "log issue")
	tagAdds := 0
	for _, entry := range logEntries {
		if entry.Action == "tag" && entry.Summary != nil && *entry.Summary == "tag backend added" {
			tagAdds++
		}
	}
	if tagAdds != 1 {
		t.Fatalf("tag backend add activity count = %d, want 1", tagAdds)
	}

	_, err = app.AddTags(ctx, task.Item.Key, []string{"URGENT"})
	mustNoError(t, err, "add urgent to task")
	usage, err := app.ListTags(ctx)
	mustNoError(t, err, "list tags")
	if len(usage) != 2 ||
		usage[0].Name != "backend" || usage[0].ObjectCount != 1 ||
		usage[1].Name != "urgent" || usage[1].ObjectCount != 2 {
		t.Fatalf("unexpected tag usage: %+v", usage)
	}

	if _, err := app.RemoveTags(ctx, issue.Item.Key, []string{"missing"}); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("remove missing tag error = %v, want ErrNotFound", err)
	}
	if _, err := app.RemoveTags(ctx, "ISSUE-999", []string{"backend"}); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("remove tag from missing object error = %v, want ErrNotFound", err)
	}

	afterRemove, err := app.RemoveTags(ctx, issue.Item.Key, []string{"urgent"})
	mustNoError(t, err, "remove urgent from issue")
	if strings.Join(afterRemove.Tags, ",") != "backend" {
		t.Fatalf("issue tags after remove = %v, want [backend]", afterRemove.Tags)
	}
	usage, err = app.ListTags(ctx)
	mustNoError(t, err, "list tags after partial remove")
	if len(usage) != 2 || usage[1].Name != "urgent" || usage[1].ObjectCount != 1 {
		t.Fatalf("urgent should remain attached to task: %+v", usage)
	}

	_, err = app.RemoveTags(ctx, task.Item.Key, []string{"urgent"})
	mustNoError(t, err, "remove urgent from task")
	usage, err = app.ListTags(ctx)
	mustNoError(t, err, "list tags after prune")
	if len(usage) != 1 || usage[0].Name != "backend" || usage[0].ObjectCount != 1 {
		t.Fatalf("orphan tag was not pruned: %+v", usage)
	}

	issueTags, err := app.ListObjectTags(ctx, issue.Item.Key)
	mustNoError(t, err, "list issue tags")
	if strings.Join(issueTags.Tags, ",") != "backend" {
		t.Fatalf("issue tags = %v, want [backend]", issueTags.Tags)
	}
	if _, err := app.ListObjectTags(ctx, "ISSUE-999"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("list tags missing object error = %v, want ErrNotFound", err)
	}
}

func TestTagFilterAcrossQueries(t *testing.T) {
	ctx := context.Background()
	store := newStore(t)
	app := newApp(t, store, "alice")
	project := mustCreateProject(t, app)

	issue, err := app.CreateIssue(ctx, core.CreateIssueInput{
		ProjectRef: project.Slug,
		IssueType:  core.IssueFeature,
		Title:      "Filtered issue",
	})
	mustNoError(t, err, "create issue")
	task, err := app.CreateTask(ctx, core.CreateTaskInput{
		ProjectRef: ptr(project.Slug),
		TaskType:   core.TaskBuild,
		Title:      "Filtered task",
	})
	mustNoError(t, err, "create task")
	goal, err := app.CreateGoal(ctx, core.CreateGoalInput{Title: "Filtered goal"})
	mustNoError(t, err, "create goal")

	for _, key := range []string{issue.Item.Key, task.Item.Key, goal.Item.Key} {
		if _, err := app.AddTags(ctx, key, []string{"backend"}); err != nil {
			t.Fatalf("AddTags(%s) error = %v", key, err)
		}
	}

	objects, err := app.ListObjects(ctx, core.ListFilter{Type: ptr(core.TypeIssue), Tag: ptr(" BACKEND "), SortBy: "key"})
	mustNoError(t, err, "list objects by tag")
	if objects.Total != 1 || objects.Items[0].Key != issue.Item.Key {
		t.Fatalf("unexpected tagged objects: %+v", objects)
	}

	tasks, err := app.ListTasks(ctx, core.ListFilter{Tag: ptr("backend"), SortBy: "key"}, nil)
	mustNoError(t, err, "list tasks by tag")
	if tasks.Total != 1 || tasks.Items[0].Key != task.Item.Key {
		t.Fatalf("unexpected tagged tasks: %+v", tasks)
	}

	goals, err := app.ListGoals(ctx, core.ListFilter{Tag: ptr("backend"), SortBy: "key"})
	mustNoError(t, err, "list goals by tag")
	if goals.Total != 1 || goals.Items[0].Key != goal.Item.Key {
		t.Fatalf("unexpected tagged goals: %+v", goals)
	}

	board, err := app.Board(ctx, core.ListFilter{Tag: ptr("backend")})
	mustNoError(t, err, "board by tag")
	boardTotal := 0
	for _, column := range board.Cols {
		boardTotal += len(column.Items)
	}
	if boardTotal != 3 {
		t.Fatalf("board tagged items = %d, want 3", boardTotal)
	}

	search, err := app.Search(ctx, "Filtered", core.ListFilter{Tag: ptr("backend"), SortBy: "key"})
	mustNoError(t, err, "search by tag")
	if search.Total != 3 {
		t.Fatalf("search tagged items = %d, want 3", search.Total)
	}

	if _, err := app.ListObjects(ctx, core.ListFilter{Tag: ptr("bad tag")}); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("invalid tag filter error = %v, want ErrInvalidInput", err)
	}
	if _, err := app.Board(ctx, core.ListFilter{Tag: ptr("bad tag")}); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("board invalid tag filter error = %v, want ErrInvalidInput", err)
	}
	if _, err := app.Search(ctx, "Filtered", core.ListFilter{Tag: ptr("bad tag")}); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("search invalid tag filter error = %v, want ErrInvalidInput", err)
	}
}

func TestCommentsLifecycle(t *testing.T) {
	ctx := context.Background()
	store := newStore(t)
	app := newApp(t, store, "alice")
	project := mustCreateProject(t, app)

	issue, err := app.CreateIssue(ctx, core.CreateIssueInput{
		ProjectRef: project.Slug,
		IssueType:  core.IssueFeature,
		Title:      "Commented issue",
	})
	mustNoError(t, err, "create issue")

	if _, err := app.AddComment(ctx, core.AddCommentInput{ObjectKey: issue.Item.Key, Body: "  "}); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("empty comment body error = %v, want ErrInvalidInput", err)
	}
	if _, err := app.AddComment(ctx, core.AddCommentInput{ObjectKey: "ISSUE-999", Body: "hi"}); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("comment on missing object error = %v, want ErrNotFound", err)
	}

	first, err := app.AddComment(ctx, core.AddCommentInput{ObjectKey: issue.Item.Key, Body: "First comment"})
	mustNoError(t, err, "add first comment")
	if first.Key != "COMMENT-001" || first.ObjectKey != issue.Item.Key || first.Author != "alice" {
		t.Fatalf("unexpected first comment: %+v", first)
	}
	second, err := app.AddComment(ctx, core.AddCommentInput{ObjectKey: issue.Item.Key, Body: "Second comment"})
	mustNoError(t, err, "add second comment")
	if second.Key != "COMMENT-002" {
		t.Fatalf("second comment key = %q, want COMMENT-002", second.Key)
	}

	comments, err := app.ListComments(ctx, issue.Item.Key)
	mustNoError(t, err, "list comments")
	if len(comments) != 2 || comments[0].Key != "COMMENT-001" || comments[1].Key != "COMMENT-002" {
		t.Fatalf("unexpected comment order: %+v", comments)
	}

	got, err := app.GetComment(ctx, "COMMENT-001")
	mustNoError(t, err, "get comment")
	if got.Body != "First comment" {
		t.Fatalf("comment body = %q, want First comment", got.Body)
	}
	if _, err := app.GetComment(ctx, "COMMENT-999"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("missing comment error = %v, want ErrNotFound", err)
	}

	if _, err := app.UpdateComment(ctx, "COMMENT-001", "  "); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("empty update body error = %v, want ErrInvalidInput", err)
	}
	if _, err := app.UpdateComment(ctx, "COMMENT-999", "body"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("update missing comment error = %v, want ErrNotFound", err)
	}
	updated, err := app.UpdateComment(ctx, "COMMENT-001", "Updated first comment")
	mustNoError(t, err, "update comment")
	if updated.Body != "Updated first comment" || updated.UpdatedAt == updated.CreatedAt {
		t.Fatalf("unexpected updated comment: %+v", updated)
	}

	if err := app.DeleteComment(ctx, "COMMENT-999"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("delete missing comment error = %v, want ErrNotFound", err)
	}
	if err := app.DeleteComment(ctx, "COMMENT-002"); err != nil {
		t.Fatalf("delete comment: %v", err)
	}
	comments, err = app.ListComments(ctx, issue.Item.Key)
	mustNoError(t, err, "list comments after delete")
	if len(comments) != 1 || comments[0].Key != "COMMENT-001" {
		t.Fatalf("unexpected comments after delete: %+v", comments)
	}

	logEntries, err := app.Log(ctx, &issue.Item.Key, 50)
	mustNoError(t, err, "log issue")
	summaries := make(map[string]bool)
	for _, entry := range logEntries {
		if entry.Action == "comment" && entry.Summary != nil {
			summaries[*entry.Summary] = true
		}
	}
	for _, want := range []string{
		"COMMENT-001 added",
		"COMMENT-002 added",
		"COMMENT-001 updated",
		"COMMENT-002 deleted",
	} {
		if !summaries[want] {
			t.Fatalf("activity log missing %q: %+v", want, logEntries)
		}
	}
}
