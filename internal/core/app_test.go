package core_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/wearemobi/shipyard/internal/core"
	"github.com/wearemobi/shipyard/internal/store/sqlite"
)

func ptr[T any](value T) *T {
	return &value
}

func newStore(t *testing.T) *sqlite.Store {
	t.Helper()

	store, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "shipyard.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	if err := store.Migrate(context.Background()); err != nil {
		t.Fatalf("migrate store: %v", err)
	}
	return store
}

func newApp(t *testing.T, store *sqlite.Store, user string) *core.App {
	t.Helper()

	app, err := core.New(store, core.WithUserContext(core.UserContext{User: user}))
	if err != nil {
		t.Fatalf("new app for %q: %v", user, err)
	}
	return app
}

func mustNoError(t *testing.T, err error, context string) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: unexpected error: %v", context, err)
	}
}

func mustCreateProject(t *testing.T, app *core.App) *core.Project {
	t.Helper()

	project, err := app.CreateProject(context.Background(), core.CreateProjectInput{
		Slug:     "acme-web",
		Title:    "Acme Web",
		Metadata: ptr(`{"team":"core"}`),
	})
	mustNoError(t, err, "create project")
	return project
}

func mustFindAction(t *testing.T, activities []core.Activity, action string) {
	t.Helper()
	for _, activity := range activities {
		if activity.Action == action {
			return
		}
	}
	t.Fatalf("expected action %q in activity log, got %+v", action, activities)
}

func TestEndToEndSDDFlow(t *testing.T) {
	ctx := context.Background()
	store := newStore(t)
	app := newApp(t, store, "alice")

	project := mustCreateProject(t, app)
	if project.Key != "PROJ-001" {
		t.Fatalf("expected PROJ-001, got %s", project.Key)
	}
	if project.Status != "active" || project.Version != 1 {
		t.Fatalf("unexpected project state: %+v", project.Object)
	}

	issueDetail, err := app.CreateIssue(ctx, core.CreateIssueInput{
		ProjectRef: "acme-web",
		IssueType:  core.IssueFeature,
		Title:      "Add contact form",
		Body:       ptr("# Add contact form\n\nInitial request."),
		Assignee:   ptr("bob"),
	})
	mustNoError(t, err, "create issue")
	issue := issueDetail.Item
	if issue.Key != "ISSUE-001" || issue.IssueType != core.IssueFeature {
		t.Fatalf("unexpected issue: %+v", issue)
	}
	if issue.Status != "triage" {
		t.Fatalf("expected triage status, got %q", issue.Status)
	}
	if issueDetail.Content == nil || issueDetail.Content.Version != 1 || issueDetail.Content.ContentType != core.ContentMarkdown {
		t.Fatalf("expected markdown content v1, got %+v", issueDetail.Content)
	}
	if issue.Assignee == nil || *issue.Assignee != "bob" {
		t.Fatalf("expected assignee bob, got %+v", issue.Assignee)
	}
	if !hasLink(issueDetail.Links, project.ID, core.LinkLinksTo) {
		t.Fatalf("expected issue linked to project, got %+v", issueDetail.Links)
	}

	specDetail, err := app.CreateSpec(ctx, core.CreateSpecInput{
		IssueKey:   ptr(issue.Key),
		ProjectRef: ptr("acme-web"),
		Title:      "Contact form design",
		Body:       ptr("# SPEC-001: Contact form design\n\nDraft body."),
	})
	mustNoError(t, err, "create spec")
	spec := specDetail.Item
	if spec.Key != "SPEC-001" || spec.Status != "draft" || spec.Version != 1 {
		t.Fatalf("unexpected spec: %+v", spec)
	}
	if specDetail.Content == nil || specDetail.Content.Version != 1 {
		t.Fatalf("expected content v1, got %+v", specDetail.Content)
	}
	if !hasLink(specDetail.Links, issue.ID, core.LinkLinksTo) || !hasLink(specDetail.Links, project.ID, core.LinkLinksTo) {
		t.Fatalf("expected spec linked to issue and project, got %+v", specDetail.Links)
	}

	sprintDetail, err := app.CreateSprint(ctx, core.CreateSprintInput{
		Title:      "Sprint 1",
		Goal:       "Launch contact page",
		Acceptance: ptr("Form works on mobile"),
		StartsAt:   ptr("2026-01-05"),
		EndsAt:     ptr("2026-01-19"),
	})
	mustNoError(t, err, "create sprint")
	sprint := sprintDetail.Item
	if sprint.Key != "SPRINT-001" || sprint.Status != "planned" {
		t.Fatalf("unexpected sprint: %+v", sprint)
	}
	if sprint.Goal != "Launch contact page" || sprint.Acceptance == nil {
		t.Fatalf("unexpected sprint fields: %+v", sprint)
	}

	updatedSpec, err := app.UpdateObject(ctx, core.UpdateObjectInput{
		Key:             spec.Key,
		Title:           ptr("Contact form design v2"),
		Status:          ptr("approved"),
		Body:            ptr("# SPEC-001: Contact form design\n\nApproved body."),
		ExpectedVersion: ptr(1),
	})
	mustNoError(t, err, "update spec")
	if updatedSpec.Item.Version != 2 {
		t.Fatalf("expected object version 2, got %d", updatedSpec.Item.Version)
	}
	if updatedSpec.Item.Status != "approved" || updatedSpec.Item.Title != "Contact form design v2" {
		t.Fatalf("unexpected updated spec: %+v", updatedSpec.Item)
	}
	if updatedSpec.Content == nil || updatedSpec.Content.Version != 2 {
		t.Fatalf("expected content v2, got %+v", updatedSpec.Content)
	}

	oldContent, err := app.GetObject(ctx, spec.Key, ptr(1))
	mustNoError(t, err, "get spec v1")
	if oldContent.Content == nil || oldContent.Content.Version != 1 || oldContent.Content.Body == updatedSpec.Content.Body {
		t.Fatalf("expected immutable content v1, got %+v", oldContent.Content)
	}

	taskDetail, err := app.CreateTask(ctx, core.CreateTaskInput{
		SpecKey:     ptr(spec.Key),
		IssueKey:    ptr(issue.Key),
		ProjectRef:  ptr("acme-web"),
		TaskType:    core.TaskBuild,
		Title:       "Implement contact form",
		ExternalRef: ptr("https://github.com/acme/web/pull/42"),
		SprintKey:   ptr(sprint.Key),
	})
	mustNoError(t, err, "create task")
	task := taskDetail.Item
	if task.Key != "TASK-001" || task.TaskType != core.TaskBuild || task.Status != "open" {
		t.Fatalf("unexpected task: %+v", task)
	}
	if task.ExternalRef == nil || *task.ExternalRef != "https://github.com/acme/web/pull/42" {
		t.Fatalf("expected external ref, got %+v", task.ExternalRef)
	}
	if !hasLink(taskDetail.Links, spec.ID, core.LinkLinksTo) || !hasLink(taskDetail.Links, sprint.ID, core.LinkLinksTo) {
		t.Fatalf("expected task linked to spec and sprint, got %+v", taskDetail.Links)
	}

	gotIssue, err := app.GetIssue(ctx, issue.Key, nil)
	mustNoError(t, err, "get issue")
	if gotIssue.Item.Key != issue.Key || gotIssue.Content == nil {
		t.Fatalf("unexpected issue detail: %+v", gotIssue)
	}

	gotTask, err := app.GetTask(ctx, task.Key, nil)
	mustNoError(t, err, "get task")
	if gotTask.Item.Key != task.Key || gotTask.Content != nil {
		t.Fatalf("unexpected task detail: %+v", gotTask)
	}

	gotSprint, err := app.GetSprint(ctx, sprint.Key)
	mustNoError(t, err, "get sprint")
	if gotSprint.Item.Goal != "Launch contact page" || gotSprint.Item.Key != sprint.Key {
		t.Fatalf("unexpected sprint detail: %+v", gotSprint.Item)
	}

	projectBySlug, err := app.GetProject(ctx, "acme-web")
	mustNoError(t, err, "get project by slug")
	if projectBySlug.Item.ID != project.ID {
		t.Fatalf("expected project %s, got %s", project.ID, projectBySlug.Item.ID)
	}

	taskType := core.TypeTask
	board, err := app.Board(ctx, core.ListFilter{Type: &taskType, SprintID: &sprint.ID})
	mustNoError(t, err, "board")
	if board.Sprint == nil || board.Sprint.Key != sprint.Key {
		t.Fatalf("expected sprint in board, got %+v", board.Sprint)
	}
	if len(board.Cols) != 1 || board.Cols[0].Status != "open" || len(board.Cols[0].Items) != 1 {
		t.Fatalf("unexpected board columns: %+v", board.Cols)
	}

	reviewTaskDetail, err := app.CreateTask(ctx, core.CreateTaskInput{
		SpecKey:  ptr(spec.Key),
		TaskType: core.TaskReview,
		Title:    "Review contact form PR",
	})
	mustNoError(t, err, "create review task")

	queue, err := app.ReviewQueue(ctx, nil)
	mustNoError(t, err, "review queue")
	if len(queue) != 1 || queue[0].Key != reviewTaskDetail.Item.Key {
		t.Fatalf("expected open review task in queue, got %+v", queue)
	}

	_, err = app.UpdateObject(ctx, core.UpdateObjectInput{
		Key:             task.Key,
		Status:          ptr("in_review"),
		ExpectedVersion: ptr(1),
	})
	mustNoError(t, err, "mark task in review")

	queue, err = app.ReviewQueue(ctx, nil)
	mustNoError(t, err, "review queue after update")
	if len(queue) != 2 {
		t.Fatalf("expected two tasks in review queue, got %+v", queue)
	}

	board, err = app.Board(ctx, core.ListFilter{Type: &taskType})
	mustNoError(t, err, "board after review")
	if len(board.Cols) != 2 {
		t.Fatalf("expected open and in_review columns, got %+v", board.Cols)
	}

	searchPage, err := app.Search(ctx, "contact", core.ListFilter{Limit: 10})
	mustNoError(t, err, "search")
	if searchPage.Total < 2 {
		t.Fatalf("expected at least two contact matches, got %+v", searchPage)
	}
	foundSpec := false
	for _, object := range searchPage.Items {
		if object.Key == spec.Key {
			foundSpec = true
		}
	}
	if !foundSpec {
		t.Fatalf("expected spec in search results, got %+v", searchPage.Items)
	}

	metadataPage, err := app.Search(ctx, "core", core.ListFilter{Limit: 10})
	mustNoError(t, err, "search metadata")
	if metadataPage.Total == 0 {
		t.Fatalf("expected metadata match, got %+v", metadataPage)
	}

	globalLog, err := app.Log(ctx, nil, 100)
	mustNoError(t, err, "log")
	if len(globalLog) == 0 {
		t.Fatal("expected activity log entries")
	}
	mustFindAction(t, globalLog, "create")
	mustFindAction(t, globalLog, "update")

	taskLog, err := app.Log(ctx, &task.Key, 100)
	mustNoError(t, err, "task log")
	if len(taskLog) == 0 {
		t.Fatal("expected task activity entries")
	}
	for _, activity := range taskLog {
		if activity.OID == nil || *activity.OID != task.ID {
			t.Fatalf("expected task-only log, got %+v", activity)
		}
	}

	projects, err := app.ListProjects(ctx)
	mustNoError(t, err, "list projects")
	if len(projects) != 1 || projects[0].Key != project.Key {
		t.Fatalf("unexpected projects: %+v", projects)
	}

	issueType := core.TypeIssue
	objectsPage, err := app.ListObjects(ctx, core.ListFilter{Type: &issueType})
	mustNoError(t, err, "list objects")
	if objectsPage.Total != 1 || objectsPage.Items[0].Key != issue.Key {
		t.Fatalf("unexpected objects page: %+v", objectsPage)
	}

	tasksPage, err := app.ListTasks(ctx, core.ListFilter{Limit: 10}, ptr(core.TaskBuild))
	mustNoError(t, err, "list tasks")
	if tasksPage.Total != 1 || tasksPage.Items[0].Key != task.Key {
		t.Fatalf("unexpected tasks page: %+v", tasksPage)
	}

	sprints, err := app.ListSprints(ctx)
	mustNoError(t, err, "list sprints")
	if len(sprints) != 1 || sprints[0].Key != sprint.Key {
		t.Fatalf("unexpected sprints: %+v", sprints)
	}
}

func TestListIssuesTypedFilters(t *testing.T) {
	ctx := context.Background()
	store := newStore(t)
	app := newApp(t, store, "alice")

	p1, err := app.CreateProject(ctx, core.CreateProjectInput{Slug: "p1", Title: "P1"})
	mustNoError(t, err, "create p1")
	p2, err := app.CreateProject(ctx, core.CreateProjectInput{Slug: "p2", Title: "P2"})
	mustNoError(t, err, "create p2")
	sprint, err := app.CreateSprint(ctx, core.CreateSprintInput{Title: "S1", Goal: "G1"})
	mustNoError(t, err, "create sprint")

	issue1, err := app.CreateIssue(ctx, core.CreateIssueInput{
		ProjectRef: p1.Key,
		IssueType:  core.IssueFeature,
		Title:      "Feature one",
		SprintKey:  ptr(sprint.Item.Key),
	})
	mustNoError(t, err, "create issue1")
	_, err = app.CreateIssue(ctx, core.CreateIssueInput{
		ProjectRef: p2.Key,
		IssueType:  core.IssueBug,
		Title:      "Bug two",
	})
	mustNoError(t, err, "create issue2")
	_, err = app.AddTags(ctx, issue1.Item.Key, []string{"backend"})
	mustNoError(t, err, "tag issue1")

	page, err := app.ListIssues(ctx, core.ListFilter{ProjectID: &p1.ID})
	mustNoError(t, err, "list issues by project")
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].IssueType != core.IssueFeature {
		t.Fatalf("project issues = %+v", page)
	}
	tag := "backend"
	page, err = app.ListIssues(ctx, core.ListFilter{Tag: &tag})
	mustNoError(t, err, "list issues by tag")
	if page.Total != 1 || page.Items[0].Key != issue1.Item.Key {
		t.Fatalf("tag issues = %+v", page)
	}
	page, err = app.ListIssues(ctx, core.ListFilter{SprintID: &sprint.Item.ID})
	mustNoError(t, err, "list issues by sprint")
	if page.Total != 1 || page.Items[0].Key != issue1.Item.Key {
		t.Fatalf("sprint issues = %+v", page)
	}
	page, err = app.ListIssues(ctx, core.ListFilter{SortBy: "key", Limit: 1, Offset: 1})
	mustNoError(t, err, "list issues paginated")
	if page.Total != 2 || len(page.Items) != 1 || page.Items[0].Key != "ISSUE-002" {
		t.Fatalf("paginated issues = %+v", page)
	}
}

func TestProjectsAndSprintsPages(t *testing.T) {
	ctx := context.Background()
	store := newStore(t)
	app := newApp(t, store, "alice")

	p1, err := app.CreateProject(ctx, core.CreateProjectInput{Slug: "p1", Title: "P1"})
	mustNoError(t, err, "create p1")
	p2, err := app.CreateProject(ctx, core.CreateProjectInput{Slug: "p2", Title: "P2"})
	mustNoError(t, err, "create p2")
	_, err = app.UpdateObject(ctx, core.UpdateObjectInput{Key: p2.Key, Status: ptr("paused")})
	mustNoError(t, err, "pause p2")

	s1, err := app.CreateSprint(ctx, core.CreateSprintInput{Title: "S1", Goal: "G1", Release: ptr("v1")})
	mustNoError(t, err, "create s1")
	s2, err := app.CreateSprint(ctx, core.CreateSprintInput{Title: "S2", Goal: "G2", Release: ptr("v2")})
	mustNoError(t, err, "create s2")
	_, err = app.AddTags(ctx, s1.Item.Key, []string{"backend"})
	mustNoError(t, err, "tag s1")
	_, err = app.AddTags(ctx, p1.Key, []string{"backend"})
	mustNoError(t, err, "tag p1")

	active := "active"
	projectsPage, err := app.ListProjectsPage(ctx, core.ListFilter{Status: &active})
	mustNoError(t, err, "list active projects")
	if projectsPage.Total != 1 || len(projectsPage.Items) != 1 || projectsPage.Items[0].Key != p1.Key {
		t.Fatalf("active projects page = %+v, want %s", projectsPage, p1.Key)
	}
	projectsPage, err = app.ListProjectsPage(ctx, core.ListFilter{SortBy: "key", Limit: 1, Offset: 1})
	mustNoError(t, err, "list projects paginated")
	if projectsPage.Total != 2 || len(projectsPage.Items) != 1 || projectsPage.Items[0].Key != p2.Key {
		t.Fatalf("paginated projects = %+v, want %s", projectsPage, p2.Key)
	}
	tag := "backend"
	projectsPage, err = app.ListProjectsPage(ctx, core.ListFilter{Tag: &tag})
	mustNoError(t, err, "list projects by tag")
	if projectsPage.Total != 1 || projectsPage.Items[0].Key != p1.Key {
		t.Fatalf("projects by tag = %+v, want %s", projectsPage, p1.Key)
	}

	sprintsPage, err := app.ListSprintsPage(ctx, core.ListFilter{Tag: &tag})
	mustNoError(t, err, "list sprints by tag")
	if sprintsPage.Total != 1 || sprintsPage.Items[0].Key != s1.Item.Key {
		t.Fatalf("sprints by tag = %+v, want %s", sprintsPage, s1.Item.Key)
	}
	v2 := "v2"
	sprintsPage, err = app.ListSprintsPage(ctx, core.ListFilter{Release: &v2})
	mustNoError(t, err, "list sprints by release")
	if sprintsPage.Total != 1 || sprintsPage.Items[0].Key != s2.Item.Key {
		t.Fatalf("sprints by release = %+v, want %s", sprintsPage, s2.Item.Key)
	}
	sprintsPage, err = app.ListSprintsPage(ctx, core.ListFilter{SortBy: "key", Limit: 1, Offset: 1})
	mustNoError(t, err, "list sprints paginated")
	if sprintsPage.Total != 2 || len(sprintsPage.Items) != 1 || sprintsPage.Items[0].Key != s2.Item.Key {
		t.Fatalf("paginated sprints = %+v, want %s", sprintsPage, s2.Item.Key)
	}

	projects, err := app.ListProjects(ctx)
	mustNoError(t, err, "compat list projects")
	if len(projects) != 2 || projects[0].Key != p1.Key || projects[1].Key != p2.Key {
		t.Fatalf("compat projects = %+v, want key order p1,p2", projects)
	}
	sprints, err := app.ListSprints(ctx)
	mustNoError(t, err, "compat list sprints")
	if len(sprints) != 2 || sprints[0].Key != s1.Item.Key || sprints[1].Key != s2.Item.Key {
		t.Fatalf("compat sprints = %+v, want key order s1,s2", sprints)
	}

	badTag := "Bad Tag"
	if _, err := app.ListProjectsPage(ctx, core.ListFilter{Tag: &badTag}); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("invalid tag filter error = %v, want ErrInvalidInput", err)
	}
}

func TestUserContextValidation(t *testing.T) {
	ctx := context.Background()
	store := newStore(t)

	if _, err := core.New(store, core.WithUserContext(core.UserContext{User: "  "})); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for empty user, got %v", err)
	}
	if _, err := core.New(nil); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for nil store, got %v", err)
	}
	if _, err := core.New(store, nil); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for nil option, got %v", err)
	}

	app, err := core.New(store, core.WithUserContext(core.UserContext{User: "  alice  "}))
	mustNoError(t, err, "new app")
	if _, err := app.CreateProject(ctx, core.CreateProjectInput{Slug: "acme", Title: "Acme"}); err != nil {
		t.Fatalf("expected trimmed user to work: %v", err)
	}

	anonymous, err := core.New(store)
	mustNoError(t, err, "new anonymous app")
	if _, err := anonymous.CreateProject(ctx, core.CreateProjectInput{Slug: "other", Title: "Other"}); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput without user context, got %v", err)
	}
}

func TestKeyGenerationAtomic(t *testing.T) {
	ctx := context.Background()
	store := newStore(t)
	app := newApp(t, store, "alice")
	mustCreateProject(t, app)

	const workers = 8
	keys := make([]string, workers)
	errs := make([]error, workers)

	var waitGroup sync.WaitGroup
	for index := 0; index < workers; index++ {
		waitGroup.Add(1)
		go func(position int) {
			defer waitGroup.Done()
			detail, err := app.CreateIssue(ctx, core.CreateIssueInput{
				ProjectRef: "acme-web",
				IssueType:  core.IssueFeature,
				Title:      fmt.Sprintf("Concurrent issue %d", position),
			})
			if err != nil {
				errs[position] = err
				return
			}
			keys[position] = detail.Item.Key
		}(index)
	}
	waitGroup.Wait()

	for index, err := range errs {
		if err != nil {
			t.Fatalf("worker %d: create issue: %v", index, err)
		}
	}

	sort.Strings(keys)
	for index, key := range keys {
		expected := fmt.Sprintf("ISSUE-%03d", index+1)
		if key != expected {
			t.Fatalf("expected %s at position %d, got %s (all: %v)", expected, index, key, keys)
		}
	}

	unique := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		if _, ok := unique[key]; ok {
			t.Fatalf("duplicated key %s", key)
		}
		unique[key] = struct{}{}
	}

	issueType := core.TypeIssue
	page, err := app.ListObjects(ctx, core.ListFilter{Type: &issueType, Limit: 100})
	mustNoError(t, err, "list issues")
	if page.Total != workers {
		t.Fatalf("expected %d issues, got %d", workers, page.Total)
	}
}

func TestClaimAndReleaseTask(t *testing.T) {
	ctx := context.Background()
	store := newStore(t)
	alice := newApp(t, store, "alice")
	bob := newApp(t, store, "bob")

	detail, err := alice.CreateTask(ctx, core.CreateTaskInput{
		TaskType: core.TaskBuild,
		Title:    "Implement contact form",
	})
	mustNoError(t, err, "create task")
	key := detail.Item.Key
	if detail.Item.Assignee != nil {
		t.Fatalf("expected unassigned task, got %+v", detail.Item.Assignee)
	}

	claimed, err := bob.ClaimTask(ctx, key)
	mustNoError(t, err, "bob claims task")
	if claimed.Assignee == nil || *claimed.Assignee != "bob" {
		t.Fatalf("expected bob as assignee, got %+v", claimed.Assignee)
	}

	if _, err := alice.ClaimTask(ctx, key); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("expected ErrConflict on second claim, got %v", err)
	}

	released, err := bob.ReleaseTask(ctx, key)
	mustNoError(t, err, "bob releases task")
	if released.Assignee != nil {
		t.Fatalf("expected released assignee, got %+v", released.Assignee)
	}

	reclaimed, err := alice.ClaimTask(ctx, key)
	mustNoError(t, err, "alice claims task")
	if reclaimed.Assignee == nil || *reclaimed.Assignee != "alice" {
		t.Fatalf("expected alice as assignee, got %+v", reclaimed.Assignee)
	}

	if _, err := alice.ReleaseTask(ctx, key); err != nil {
		t.Fatalf("release assigned task: %v", err)
	}
	if _, err := alice.ReleaseTask(ctx, key); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("expected ErrConflict releasing an unclaimed task, got %v", err)
	}

	activities, err := alice.Log(ctx, &key, 50)
	mustNoError(t, err, "task log")
	mustFindAction(t, activities, "claim")
	mustFindAction(t, activities, "release")

	claimedCount := 0
	for _, activity := range activities {
		if activity.Action == "claim" {
			claimedCount++
			if activity.Actor != "bob" && activity.Actor != "alice" {
				t.Fatalf("unexpected claim actor: %+v", activity)
			}
		}
	}
	if claimedCount != 2 {
		t.Fatalf("expected two claim events, got %d: %+v", claimedCount, activities)
	}
}

func TestOptimisticLockConflict(t *testing.T) {
	ctx := context.Background()
	store := newStore(t)
	app := newApp(t, store, "alice")
	project := mustCreateProject(t, app)

	updated, err := app.UpdateObject(ctx, core.UpdateObjectInput{
		Key:             project.Key,
		Title:           ptr("Acme Web v2"),
		ExpectedVersion: ptr(1),
	})
	mustNoError(t, err, "update with current version")
	if updated.Item.Version != 2 {
		t.Fatalf("expected version 2, got %d", updated.Item.Version)
	}

	if _, err := app.UpdateObject(ctx, core.UpdateObjectInput{
		Key:             project.Key,
		Title:           ptr("Stale title"),
		ExpectedVersion: ptr(1),
	}); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("expected ErrConflict with stale version, got %v", err)
	}

	current, err := app.GetProject(ctx, project.Key)
	mustNoError(t, err, "get project")
	if current.Item.Title != "Acme Web v2" || current.Item.Version != 2 {
		t.Fatalf("stale update must not be applied: %+v", current.Item)
	}

	noVersion, err := app.UpdateObject(ctx, core.UpdateObjectInput{Key: project.Key, Status: ptr("paused")})
	mustNoError(t, err, "update without expected version")
	if noVersion.Item.Version != 3 || noVersion.Item.Status != "paused" {
		t.Fatalf("unexpected update result: %+v", noVersion.Item)
	}

	if _, err := app.UpdateObject(ctx, core.UpdateObjectInput{
		Key:    project.Key,
		Status: ptr("not-a-status"),
	}); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for invalid status, got %v", err)
	}
}

func TestLinkValidation(t *testing.T) {
	ctx := context.Background()
	store := newStore(t)
	app := newApp(t, store, "alice")
	project := mustCreateProject(t, app)

	mustIssue := func(title string) *core.Detail[core.Issue] {
		t.Helper()
		detail, err := app.CreateIssue(ctx, core.CreateIssueInput{
			ProjectRef: project.Key,
			IssueType:  core.IssueBug,
			Title:      title,
		})
		mustNoError(t, err, "create issue")
		return detail
	}
	issueOne := mustIssue("First bug")
	issueTwo := mustIssue("Second bug")

	mustSpec := func(title string) *core.Detail[core.Object] {
		t.Helper()
		detail, err := app.CreateSpec(ctx, core.CreateSpecInput{
			IssueKey: ptr(issueOne.Item.Key),
			Title:    title,
		})
		mustNoError(t, err, "create spec")
		return detail
	}
	specOne := mustSpec("First spec")
	specTwo := mustSpec("Second spec")

	mustTask := func(title string) *core.Detail[core.Task] {
		t.Helper()
		detail, err := app.CreateTask(ctx, core.CreateTaskInput{
			TaskType: core.TaskBuild,
			Title:    title,
		})
		mustNoError(t, err, "create task")
		return detail
	}
	taskOne := mustTask("Build form")
	taskTwo := mustTask("Build API")

	sprintOne, err := app.CreateSprint(ctx, core.CreateSprintInput{Title: "Sprint 1", Goal: "Ship"})
	mustNoError(t, err, "create sprint 1")
	sprintTwo, err := app.CreateSprint(ctx, core.CreateSprintInput{Title: "Sprint 2", Goal: "Cleanup"})
	mustNoError(t, err, "create sprint 2")

	if _, err := app.Link(ctx, specOne.Item.Key, core.LinkLinksTo, project.Key); err != nil {
		t.Fatalf("links_to project: %v", err)
	}

	if _, err := app.Link(ctx, taskOne.Item.Key, core.LinkLinksTo, sprintOne.Item.Key); err != nil {
		t.Fatalf("links_to sprint 1: %v", err)
	}
	if _, err := app.Link(ctx, taskOne.Item.Key, core.LinkLinksTo, sprintTwo.Item.Key); err != nil {
		t.Fatalf("links_to sprint 2: %v", err)
	}

	taskDetail, err := app.GetTask(ctx, taskOne.Item.Key, nil)
	mustNoError(t, err, "get task after sprint move")
	sprintLinks := 0
	for _, link := range taskDetail.Links {
		if link.SrcOID != taskOne.Item.ID || link.LinkType != core.LinkLinksTo {
			continue
		}
		if link.DstOID == sprintOne.Item.ID {
			t.Fatalf("expected sprint 1 link to be replaced, got %+v", taskDetail.Links)
		}
		if link.DstOID == sprintTwo.Item.ID {
			sprintLinks++
		}
	}
	if sprintLinks != 1 {
		t.Fatalf("expected exactly one sprint link, got %d: %+v", sprintLinks, taskDetail.Links)
	}

	if _, err := app.Link(ctx, taskOne.Item.Key, core.LinkBlocks, taskTwo.Item.Key); err != nil {
		t.Fatalf("blocks: %v", err)
	}
	if _, err := app.Link(ctx, taskOne.Item.Key, core.LinkBlocks, taskOne.Item.Key); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for self blocks, got %v", err)
	}

	if _, err := app.Link(ctx, issueTwo.Item.Key, core.LinkDuplicates, issueOne.Item.Key); err != nil {
		t.Fatalf("duplicates: %v", err)
	}
	if _, err := app.Link(ctx, issueTwo.Item.Key, core.LinkDuplicates, issueTwo.Item.Key); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for self duplicates, got %v", err)
	}

	if _, err := app.Link(ctx, specTwo.Item.Key, core.LinkSupersedes, specOne.Item.Key); err != nil {
		t.Fatalf("supersedes: %v", err)
	}
	if _, err := app.Link(ctx, specTwo.Item.Key, core.LinkSupersedes, issueOne.Item.Key); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for supersedes across types, got %v", err)
	}
	if _, err := app.Link(ctx, specOne.Item.Key, core.LinkSupersedes, specOne.Item.Key); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for self supersedes, got %v", err)
	}

	if _, err := app.Link(ctx, issueOne.Item.Key, core.LinkType("depends_on"), project.Key); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for invalid link type, got %v", err)
	}

	if err := app.Unlink(ctx, taskOne.Item.Key, core.LinkLinksTo, sprintTwo.Item.Key); err != nil {
		t.Fatalf("unlink sprint: %v", err)
	}
	taskDetail, err = app.GetTask(ctx, taskOne.Item.Key, nil)
	mustNoError(t, err, "get task after unlink")
	for _, link := range taskDetail.Links {
		if link.SrcOID == taskOne.Item.ID && link.LinkType == core.LinkLinksTo {
			t.Fatalf("expected sprint link removed, got %+v", taskDetail.Links)
		}
	}
	if err := app.Unlink(ctx, taskOne.Item.Key, core.LinkLinksTo, sprintTwo.Item.Key); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("expected ErrNotFound on repeated unlink, got %v", err)
	}

	activities, err := app.Log(ctx, &taskOne.Item.Key, 100)
	mustNoError(t, err, "task log")
	mustFindAction(t, activities, "link")
	mustFindAction(t, activities, "unlink")
}

func TestActivityLogTrail(t *testing.T) {
	ctx := context.Background()
	store := newStore(t)
	app := newApp(t, store, "alice")
	project := mustCreateProject(t, app)

	projectLog, err := app.Log(ctx, &project.Key, 100)
	mustNoError(t, err, "project log")
	if len(projectLog) != 1 {
		t.Fatalf("expected one create event, got %+v", projectLog)
	}
	createEvent := projectLog[0]
	if createEvent.Action != "create" || createEvent.Actor != "alice" || createEvent.OID == nil || *createEvent.OID != project.ID {
		t.Fatalf("unexpected create event: %+v", createEvent)
	}

	_, err = app.UpdateObject(ctx, core.UpdateObjectInput{
		Key:       project.Key,
		Title:     ptr("Acme Web v2"),
		Status:    ptr("paused"),
		Namespace: ptr("engineering"),
		Metadata:  ptr(`{"team":"platform"}`),
	})
	mustNoError(t, err, "update project")

	projectLog, err = app.Log(ctx, &project.Key, 100)
	mustNoError(t, err, "project log after update")
	if len(projectLog) != 5 {
		t.Fatalf("expected 1 create + 4 field updates, got %d: %+v", len(projectLog), projectLog)
	}

	updatedFields := make(map[string]core.Activity)
	updates := 0
	for _, activity := range projectLog {
		if activity.Action != "update" {
			continue
		}
		updates++
		if activity.Actor != "alice" || activity.OID == nil || *activity.OID != project.ID {
			t.Fatalf("unexpected update event: %+v", activity)
		}
		if activity.Field == nil {
			t.Fatalf("expected field on update event: %+v", activity)
		}
		updatedFields[*activity.Field] = activity
	}
	if updates != 4 {
		t.Fatalf("expected one row per changed field (4), got %d: %+v", updates, projectLog)
	}
	for _, field := range []string{"title", "status", "namespace", "metadata"} {
		if _, ok := updatedFields[field]; !ok {
			t.Fatalf("missing activity row for %q: %+v", field, projectLog)
		}
	}
	if old := updatedFields["title"].OldVal; old == nil || *old != "Acme Web" {
		t.Fatalf("unexpected title old value: %+v", updatedFields["title"])
	}
	if next := updatedFields["title"].NewVal; next == nil || *next != "Acme Web v2" {
		t.Fatalf("unexpected title new value: %+v", updatedFields["title"])
	}

	issueDetail, err := app.CreateIssue(ctx, core.CreateIssueInput{
		ProjectRef: project.Key,
		IssueType:  core.IssueFeature,
		Title:      "Contact form",
		Body:       ptr("draft"),
	})
	mustNoError(t, err, "create issue")

	_, err = app.UpdateObject(ctx, core.UpdateObjectInput{
		Key:   issueDetail.Item.Key,
		Title: ptr("Contact form v2"),
		Body:  ptr("approved body"),
	})
	mustNoError(t, err, "update issue body")

	issueLog, err := app.Log(ctx, &issueDetail.Item.Key, 100)
	mustNoError(t, err, "issue log")
	if len(issueLog) != 3 {
		t.Fatalf("expected 1 create + title + body, got %d: %+v", len(issueLog), issueLog)
	}
	bodyField := false
	for _, activity := range issueLog {
		if activity.Action == "update" && activity.Field != nil && *activity.Field == "body" {
			bodyField = true
		}
	}
	if !bodyField {
		t.Fatalf("expected body activity row, got %+v", issueLog)
	}

	taskDetail, err := app.CreateTask(ctx, core.CreateTaskInput{
		TaskType: core.TaskBuild,
		Title:    "Build form",
	})
	mustNoError(t, err, "create task")

	if _, err := app.ClaimTask(ctx, taskDetail.Item.Key); err != nil {
		t.Fatalf("claim task: %v", err)
	}
	if _, err := app.ReleaseTask(ctx, taskDetail.Item.Key); err != nil {
		t.Fatalf("release task: %v", err)
	}
	if _, err := app.Link(ctx, taskDetail.Item.Key, core.LinkLinksTo, project.Key); err != nil {
		t.Fatalf("link task: %v", err)
	}
	if err := app.Unlink(ctx, taskDetail.Item.Key, core.LinkLinksTo, project.Key); err != nil {
		t.Fatalf("unlink task: %v", err)
	}

	taskLog, err := app.Log(ctx, &taskDetail.Item.Key, 100)
	mustNoError(t, err, "task log")
	for _, action := range []string{"create", "claim", "release", "link", "unlink"} {
		mustFindAction(t, taskLog, action)
	}
	for _, activity := range taskLog {
		if activity.Actor != "alice" {
			t.Fatalf("expected actor alice, got %+v", activity)
		}
		if activity.OID == nil || *activity.OID != taskDetail.Item.ID {
			t.Fatalf("expected task oid, got %+v", activity)
		}
	}

	globalLog, err := app.Log(ctx, nil, 100)
	mustNoError(t, err, "global log")
	if len(globalLog) < len(projectLog)+len(issueLog)+len(taskLog) {
		t.Fatalf("expected aggregated log, got %d entries", len(globalLog))
	}
}

func hasLink(links []core.Link, dstOID string, linkType core.LinkType) bool {
	for _, link := range links {
		if link.DstOID == dstOID && link.LinkType == linkType {
			return true
		}
	}
	return false
}

func TestInvalidStatusErrorIncludesValidStatuses(t *testing.T) {
	ctx := context.Background()
	store := newStore(t)
	app := newApp(t, store, "alice")
	project := mustCreateProject(t, app)

	_, err := app.UpdateObject(ctx, core.UpdateObjectInput{
		Key:    project.Key,
		Status: ptr("bogus"),
	})
	if !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
	if err == nil || !strings.Contains(err.Error(), "(valid: active, paused, archived)") {
		t.Fatalf("expected error to list valid project statuses, got %v", err)
	}

	issue, err := app.CreateIssue(ctx, core.CreateIssueInput{
		ProjectRef: project.Key,
		IssueType:  core.IssueBug,
		Title:      "Bug",
	})
	mustNoError(t, err, "create issue")

	_, err = app.UpdateObject(ctx, core.UpdateObjectInput{
		Key:    issue.Item.Key,
		Status: ptr("nope"),
	})
	if !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
	if err == nil || !strings.Contains(err.Error(), "(valid: triage, open, in_progress, done, canceled)") {
		t.Fatalf("expected error to list valid issue statuses, got %v", err)
	}
}

func TestActivityOrderDeterministicOnMultiFieldUpdate(t *testing.T) {
	ctx := context.Background()
	store := newStore(t)
	app := newApp(t, store, "alice")

	project := mustCreateProject(t, app)
	issue, err := app.CreateIssue(ctx, core.CreateIssueInput{
		ProjectRef: project.Key,
		IssueType:  core.IssueFeature,
		Title:      "Original title",
		Body:       ptr("v1"),
	})
	mustNoError(t, err, "create issue")

	_, err = app.UpdateObject(ctx, core.UpdateObjectInput{
		Key:    issue.Item.Key,
		Title:  ptr("Updated title"),
		Status: ptr("open"),
		Body:   ptr("v2"),
	})
	mustNoError(t, err, "update issue with multiple fields")

	key := issue.Item.Key
	firstLog, err := app.Log(ctx, &key, 100)
	mustNoError(t, err, "log first read")
	secondLog, err := app.Log(ctx, &key, 100)
	mustNoError(t, err, "log second read")

	var fields []string
	for _, activity := range firstLog {
		if activity.Action == "update" && activity.Field != nil {
			fields = append(fields, *activity.Field)
		}
	}
	want := []string{"body", "status", "title"}
	if len(fields) != len(want) {
		t.Fatalf("update fields = %v, want %v", fields, want)
	}
	for i, field := range want {
		if fields[i] != field {
			t.Fatalf("update fields = %v, want %v", fields, want)
		}
	}
	if len(firstLog) != len(secondLog) {
		t.Fatalf("log lengths differ: %d vs %d", len(firstLog), len(secondLog))
	}
	for i := range firstLog {
		if firstLog[i].ID != secondLog[i].ID {
			t.Fatalf("log order differs at %d: %s vs %s", i, firstLog[i].ID, secondLog[i].ID)
		}
	}
}
