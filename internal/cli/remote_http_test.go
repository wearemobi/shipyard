package cli

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wearemobi/shipyard/internal/api"
	"github.com/wearemobi/shipyard/internal/core"
	"github.com/wearemobi/shipyard/internal/store/sqlite"
)

func newHTTPRemoteURL(t *testing.T) string {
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
	server, err := api.New(store, api.NoAuth{DefaultActor: "alice"})
	if err != nil {
		t.Fatalf("new api server: %v", err)
	}
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)
	return ts.URL
}

func remoteCLI(t *testing.T, remoteURL string, args ...string) (int, string, string) {
	t.Helper()
	all := append([]string{"--remote", remoteURL, "--user", "alice"}, args...)
	return runCLI(t, all...)
}

func TestCLIHTTPRemoteWorkFlow(t *testing.T) {
	url := newHTTPRemoteURL(t)
	t.Chdir(t.TempDir())

	code, stdout, stderr := remoteCLI(t, url, "project", "create", "acme", "--name", "Acme Web", "--json")
	project := requireSuccess[core.Project](t, code, stdout, stderr)
	if project.Key != "PROJ-001" || project.Slug != "acme" {
		t.Fatalf("project = %+v", project)
	}
	code, stdout, stderr = remoteCLI(t, url, "project", "list", "--json")
	projects := requireSuccess[[]core.Project](t, code, stdout, stderr)
	if len(projects) != 1 || projects[0].Key != "PROJ-001" {
		t.Fatalf("projects = %+v", projects)
	}

	code, stdout, stderr = remoteCLI(t, url, "issue", "create", "--project", "acme", "--type", "feature", "--title", "Add form", "--body", "v1", "--json")
	issue := requireSuccess[core.Detail[core.Issue]](t, code, stdout, stderr)
	if issue.Item.Key != "ISSUE-001" || issue.Item.IssueType != core.IssueFeature {
		t.Fatalf("issue = %+v", issue.Item)
	}
	code, stdout, stderr = remoteCLI(t, url, "issue", "list", "--project", "acme", "--json")
	issues := requireSuccess[core.Page[core.Object]](t, code, stdout, stderr)
	if issues.Total != 1 || issues.Items[0].Key != "ISSUE-001" {
		t.Fatalf("issue list = %+v", issues)
	}
	code, stdout, stderr = remoteCLI(t, url, "issue", "update", "ISSUE-001", "--title", "Add form v2", "--status", "open", "--if-version", "1", "--json")
	updated := requireSuccess[core.Detail[core.Issue]](t, code, stdout, stderr)
	if updated.Item.Title != "Add form v2" || updated.Item.Version != 2 {
		t.Fatalf("updated issue = %+v", updated.Item)
	}
	code, stdout, _ = remoteCLI(t, url, "issue", "update", "ISSUE-001", "--title", "Stale", "--if-version", "1", "--json")
	if code != 4 {
		t.Fatalf("stale update exit = %d, want 4 (stdout: %s)", code, stdout)
	}
	if resp := decodeResponse[struct{}](t, stdout); resp.Error == nil || resp.Error.Code != "CONFLICT" {
		t.Fatalf("stale update response = %+v", resp.Error)
	}
	code, stdout, stderr = remoteCLI(t, url, "issue", "show", "ISSUE-001", "--version", "1", "--json")
	oldIssue := requireSuccess[core.Detail[core.Issue]](t, code, stdout, stderr)
	if oldIssue.Content == nil || oldIssue.Content.Body != "v1" {
		t.Fatalf("versioned issue content = %+v", oldIssue.Content)
	}
	code, stdout, stderr = remoteCLI(t, url, "issue", "show", "ISSUE-001", "--md")
	if code != 0 || !strings.Contains(stdout, "# ISSUE-001: Add form v2") {
		t.Fatalf("human issue show = %d %q (stderr: %s)", code, stdout, stderr)
	}

	code, stdout, stderr = remoteCLI(t, url, "spec", "create", "--issue", "ISSUE-001", "--project", "acme", "--title", "Spec", "--body", "spec v1", "--json")
	spec := requireSuccess[core.Detail[core.Object]](t, code, stdout, stderr)
	if spec.Item.Key != "SPEC-001" {
		t.Fatalf("spec = %+v", spec.Item)
	}
	code, stdout, stderr = remoteCLI(t, url, "spec", "show", "SPEC-001", "--version", "1", "--json")
	specVersion := requireSuccess[core.Detail[core.Object]](t, code, stdout, stderr)
	if specVersion.Item.Key != "SPEC-001" || specVersion.Content == nil || specVersion.Content.Body != "spec v1" {
		t.Fatalf("spec version = %+v content=%+v", specVersion.Item, specVersion.Content)
	}

	code, stdout, stderr = remoteCLI(t, url, "task", "create", "--spec", "SPEC-001", "--project", "acme", "--type", "build", "--title", "Build it", "--json")
	task := requireSuccess[core.Task](t, code, stdout, stderr)
	if task.Key != "TASK-001" || task.TaskType != core.TaskBuild {
		t.Fatalf("task = %+v", task)
	}
	code, stdout, stderr = remoteCLI(t, url, "task", "claim", "TASK-001", "--json")
	claimed := requireSuccess[core.Task](t, code, stdout, stderr)
	if claimed.Assignee == nil || *claimed.Assignee != "alice" {
		t.Fatalf("claimed = %+v", claimed)
	}
	code, stdout, stderr = remoteCLI(t, url, "task", "release", "TASK-001", "--json")
	released := requireSuccess[core.Task](t, code, stdout, stderr)
	if released.Assignee != nil {
		t.Fatalf("released = %+v", released)
	}
	code, stdout, stderr = remoteCLI(t, url, "task", "update", "TASK-001", "--ref", "https://example.com/pr/1", "--json")
	updatedTask := requireSuccess[core.Task](t, code, stdout, stderr)
	if updatedTask.ExternalRef == nil || *updatedTask.ExternalRef != "https://example.com/pr/1" {
		t.Fatalf("updated task = %+v", updatedTask)
	}
	code, stdout, stderr = remoteCLI(t, url, "task", "list", "--project", "acme", "--type", "build", "--json")
	tasks := requireSuccess[core.Page[core.Task]](t, code, stdout, stderr)
	if tasks.Total != 1 || tasks.Items[0].Key != "TASK-001" {
		t.Fatalf("tasks = %+v", tasks)
	}

	code, stdout, stderr = remoteCLI(t, url, "sprint", "create", "--title", "Sprint 1", "--goal", "Ship API", "--json")
	sprint := requireSuccess[core.Sprint](t, code, stdout, stderr)
	if sprint.Key != "SPRINT-001" {
		t.Fatalf("sprint = %+v", sprint)
	}
	code, stdout, stderr = remoteCLI(t, url, "sprint", "list", "--json")
	sprints := requireSuccess[[]core.Sprint](t, code, stdout, stderr)
	if len(sprints) != 1 || sprints[0].Key != "SPRINT-001" {
		t.Fatalf("sprints = %+v", sprints)
	}
	code, stdout, stderr = remoteCLI(t, url, "board", "--project", "acme", "--json")
	board := requireSuccess[core.BoardView](t, code, stdout, stderr)
	if len(board.Cols) == 0 {
		t.Fatalf("board = %+v", board)
	}
	code, stdout, stderr = remoteCLI(t, url, "search", "Add form", "--json")
	search := requireSuccess[core.Page[core.Object]](t, code, stdout, stderr)
	if search.Total == 0 {
		t.Fatalf("search = %+v", search)
	}
	code, stdout, stderr = remoteCLI(t, url, "log", "ISSUE-001", "--last", "5", "--json")
	activities := requireSuccess[[]core.Activity](t, code, stdout, stderr)
	if len(activities) == 0 {
		t.Fatalf("log = %+v", activities)
	}
	code, stdout, stderr = remoteCLI(t, url, "review", "--json")
	_ = requireSuccess[[]core.Task](t, code, stdout, stderr)

	code, stdout, stderr = remoteCLI(t, url, "link", "ISSUE-001", "blocks", "TASK-001", "--json")
	link := requireSuccess[linkResult](t, code, stdout, stderr)
	if link.LinkType != core.LinkBlocks {
		t.Fatalf("link = %+v", link)
	}
	code, stdout, stderr = remoteCLI(t, url, "unlink", "ISSUE-001", "blocks", "TASK-001", "--json")
	unlink := requireSuccess[linkResult](t, code, stdout, stderr)
	if !unlink.Removed {
		t.Fatalf("unlink = %+v", unlink)
	}
}

func TestCLIHTTPRemoteDomainsFlow(t *testing.T) {
	url := newHTTPRemoteURL(t)
	t.Chdir(t.TempDir())

	code, stdout, stderr := remoteCLI(t, url, "project", "create", "acme", "--name", "Acme", "--json")
	_ = requireSuccess[core.Project](t, code, stdout, stderr)

	// QA
	code, stdout, stderr = remoteCLI(t, url, "testcase", "create", "--project", "acme", "--title", "Manual case", "--mode", "manual", "--json")
	tc := requireSuccess[core.Detail[core.Testcase]](t, code, stdout, stderr)
	if tc.Item.Key != "TESTCASE-001" || tc.Item.Mode != core.TestcaseManual {
		t.Fatalf("testcase = %+v", tc.Item)
	}
	code, stdout, stderr = remoteCLI(t, url, "testcase", "update", "TESTCASE-001", "--mode", "automated", "--title", "Case v2", "--if-version", "1", "--json")
	updatedTC := requireSuccess[core.Detail[core.Testcase]](t, code, stdout, stderr)
	if updatedTC.Item.Mode != core.TestcaseAutomated || updatedTC.Item.Version != 2 {
		t.Fatalf("updated testcase = %+v", updatedTC.Item)
	}
	code, stdout, stderr = remoteCLI(t, url, "testcase", "list", "--project", "acme", "--mode", "automated", "--json")
	tcList := requireSuccess[core.Page[core.Testcase]](t, code, stdout, stderr)
	if tcList.Total != 1 {
		t.Fatalf("testcases = %+v", tcList)
	}
	code, stdout, stderr = remoteCLI(t, url, "testsuite", "create", "--project", "acme", "--title", "Suite", "--json")
	_ = requireSuccess[core.Detail[core.Testsuite]](t, code, stdout, stderr)
	code, stdout, stderr = remoteCLI(t, url, "testsuite", "add", "TESTSUITE-001", "TESTCASE-001", "--json")
	suite := requireSuccess[core.TestsuiteDetail](t, code, stdout, stderr)
	if len(suite.Cases) != 1 {
		t.Fatalf("suite = %+v", suite)
	}
	code, stdout, stderr = remoteCLI(t, url, "testsuite", "show", "TESTSUITE-001", "--json")
	suite = requireSuccess[core.TestsuiteDetail](t, code, stdout, stderr)
	if len(suite.Cases) != 1 {
		t.Fatalf("suite show = %+v", suite)
	}
	code, stdout, stderr = remoteCLI(t, url, "testsuite", "remove", "TESTSUITE-001", "TESTCASE-001", "--json")
	suite = requireSuccess[core.TestsuiteDetail](t, code, stdout, stderr)
	if len(suite.Cases) != 0 {
		t.Fatalf("suite after remove = %+v", suite)
	}
	code, stdout, stderr = remoteCLI(t, url, "testrun", "create", "--title", "Run", "--suite", "TESTSUITE-001", "--release", "v1", "--json")
	run := requireSuccess[core.Testrun](t, code, stdout, stderr)
	if run.Key != "TESTRUN-001" {
		t.Fatalf("run = %+v", run)
	}
	code, stdout, stderr = remoteCLI(t, url, "testrun", "record", "TESTRUN-001", "TESTCASE-001", "--status", "pass", "--json")
	result := requireSuccess[core.TestrunResult](t, code, stdout, stderr)
	if result.Status != core.TestResultPass {
		t.Fatalf("result = %+v", result)
	}
	code, stdout, stderr = remoteCLI(t, url, "testrun", "complete", "TESTRUN-001", "--status", "passed", "--json")
	completed := requireSuccess[core.TestrunDetail](t, code, stdout, stderr)
	if completed.Item.Status != core.TestrunPassed {
		t.Fatalf("completed run = %+v", completed)
	}
	code, stdout, stderr = remoteCLI(t, url, "testrun", "list", "--suite", "TESTSUITE-001", "--json")
	runs := requireSuccess[core.Page[core.Testrun]](t, code, stdout, stderr)
	if runs.Total != 1 {
		t.Fatalf("runs = %+v", runs)
	}

	// Knowledge
	code, stdout, stderr = remoteCLI(t, url, "wiki", "create", "arch", "--title", "Architecture", "--project", "acme", "--body", "v1", "--json")
	wiki := requireSuccess[core.Detail[core.Wiki]](t, code, stdout, stderr)
	if wiki.Item.Key != "WIKI-001" {
		t.Fatalf("wiki = %+v", wiki.Item)
	}
	code, stdout, stderr = remoteCLI(t, url, "wiki", "show", "WIKI-001", "--version", "1", "--json")
	versionedWiki := requireSuccess[core.Detail[core.Wiki]](t, code, stdout, stderr)
	if versionedWiki.Content == nil || versionedWiki.Content.Body != "v1" {
		t.Fatalf("versioned wiki = %+v", versionedWiki.Content)
	}
	code, stdout, stderr = remoteCLI(t, url, "wiki", "update", "WIKI-001", "--title", "Arch v2", "--body", "v2", "--json")
	updatedWiki := requireSuccess[core.Detail[core.Wiki]](t, code, stdout, stderr)
	if updatedWiki.Item.Title != "Arch v2" || updatedWiki.Item.Version != 2 {
		t.Fatalf("updated wiki = %+v", updatedWiki.Item)
	}
	code, stdout, stderr = remoteCLI(t, url, "skill", "create", "builder", "--title", "Builder", "--body", "Build", "--json")
	skill := requireSuccess[core.Detail[core.Skill]](t, code, stdout, stderr)
	if skill.Item.Key != "SKILL-001" {
		t.Fatalf("skill = %+v", skill.Item)
	}
	code, stdout, stderr = remoteCLI(t, url, "profile", "create", "shipwright", "--title", "Shipwright", "--role", "builder", "--body", "Do it", "--json")
	profile := requireSuccess[core.ProfileDetail](t, code, stdout, stderr)
	if profile.Item.Key != "PROFILE-001" {
		t.Fatalf("profile = %+v", profile.Item)
	}
	code, stdout, stderr = remoteCLI(t, url, "profile", "add-skill", "shipwright", "builder", "--json")
	profile = requireSuccess[core.ProfileDetail](t, code, stdout, stderr)
	if len(profile.Skills) != 1 {
		t.Fatalf("profile skills = %+v", profile.Skills)
	}
	code, stdout, stderr = remoteCLI(t, url, "profile", "show", "shipwright", "--bundle")
	if code != 0 || !strings.Contains(stdout, "# Profile: Shipwright") || !strings.Contains(stdout, "Do it") {
		t.Fatalf("profile bundle = %d %q (stderr: %s)", code, stdout, stderr)
	}
	code, stdout, stderr = remoteCLI(t, url, "profile", "remove-skill", "shipwright", "builder", "--json")
	profile = requireSuccess[core.ProfileDetail](t, code, stdout, stderr)
	if len(profile.Skills) != 0 {
		t.Fatalf("profile after remove = %+v", profile)
	}
	code, stdout, stderr = remoteCLI(t, url, "memory", "create", "--title", "Decision", "--scope", "team", "--project", "acme", "--json")
	memory := requireSuccess[core.Detail[core.Memory]](t, code, stdout, stderr)
	if memory.Item.Key != "MEMORY-001" || memory.Item.Scope != "team" {
		t.Fatalf("memory = %+v", memory.Item)
	}
	code, stdout, stderr = remoteCLI(t, url, "memory", "list", "--project", "acme", "--scope", "team", "--json")
	memories := requireSuccess[core.Page[core.Memory]](t, code, stdout, stderr)
	if memories.Total != 1 {
		t.Fatalf("memories = %+v", memories)
	}

	// Enrichment + Report
	code, stdout, stderr = remoteCLI(t, url, "goal", "create", "--title", "Goal", "--body", "g", "--json")
	goal := requireSuccess[core.Detail[core.Goal]](t, code, stdout, stderr)
	if goal.Item.Key != "GOAL-001" {
		t.Fatalf("goal = %+v", goal.Item)
	}
	code, stdout, stderr = remoteCLI(t, url, "issue", "create", "--project", "acme", "--type", "feature", "--title", "Email", "--json")
	_ = requireSuccess[core.Detail[core.Issue]](t, code, stdout, stderr)
	code, stdout, stderr = remoteCLI(t, url, "tag", "add", "ISSUE-001", "backend", "urgent", "--json")
	tags := requireSuccess[core.ObjectTags](t, code, stdout, stderr)
	if len(tags.Tags) != 2 {
		t.Fatalf("tags = %+v", tags)
	}
	code, stdout, stderr = remoteCLI(t, url, "tag", "list", "--json")
	usage := requireSuccess[[]core.TagUsage](t, code, stdout, stderr)
	if len(usage) != 2 {
		t.Fatalf("tag usage = %+v", usage)
	}
	code, stdout, stderr = remoteCLI(t, url, "tag", "remove", "ISSUE-001", "urgent", "--json")
	tags = requireSuccess[core.ObjectTags](t, code, stdout, stderr)
	if len(tags.Tags) != 1 {
		t.Fatalf("tags after remove = %+v", tags)
	}
	code, stdout, stderr = remoteCLI(t, url, "comment", "add", "ISSUE-001", "--body", "first", "--json")
	comment := requireSuccess[core.Comment](t, code, stdout, stderr)
	if comment.Key != "COMMENT-001" {
		t.Fatalf("comment = %+v", comment)
	}
	code, stdout, stderr = remoteCLI(t, url, "comment", "update", "COMMENT-001", "--body", "edited", "--json")
	comment = requireSuccess[core.Comment](t, code, stdout, stderr)
	if comment.Body != "edited" {
		t.Fatalf("updated comment = %+v", comment)
	}
	code, _, stderr = remoteCLI(t, url, "comment", "delete", "COMMENT-001", "--json")
	if code != 0 {
		t.Fatalf("delete comment = %d (stderr: %s)", code, stderr)
	}
	code, stdout, stderr = remoteCLI(t, url, "report", "--project", "acme", "--json")
	report := requireSuccess[core.Report](t, code, stdout, stderr)
	if report.Project == nil || report.Project.Slug != "acme" {
		t.Fatalf("report = %+v", report.Project)
	}
}

func TestCLIHTTPRemoteInitConfigOnlyAndBackupError(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	code, stdout, stderr := runCLI(t, "init", "--remote", "https://api.example.com/ws", "--user", "alice", "--json")
	init := requireSuccess[initResult](t, code, stdout, stderr)
	if init.Remote != "https://api.example.com/ws" || init.Database != "" {
		t.Fatalf("init = %+v", init)
	}
	if _, err := os.Stat(filepath.Join(dir, ".shipyard", "shipyard.db")); !os.IsNotExist(err) {
		t.Fatalf("expected no local database, got %v", err)
	}

	url := newHTTPRemoteURL(t)
	code, stdout, _ = remoteCLI(t, url, "backup", "--json")
	if code == 0 {
		t.Fatalf("expected backup over HTTP to fail, stdout: %s", stdout)
	}
}
