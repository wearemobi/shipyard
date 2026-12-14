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

func seedReportWorkspace(t *testing.T) string {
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
	t.Cleanup(func() { _ = store.Close() })

	app, err := core.New(store, core.WithUserContext(core.UserContext{User: "alice"}))
	if err != nil {
		t.Fatalf("build fixture app: %v", err)
	}

	project, err := app.CreateProject(ctx, core.CreateProjectInput{
		Slug:  "acme",
		Title: "Acme <script>alert(1)</script>",
	})
	if err != nil {
		t.Fatalf("seed project: %v", err)
	}

	sprint, err := app.CreateSprint(ctx, core.CreateSprintInput{
		Title:   "Sprint 1",
		Goal:    "Ship reports",
		Release: stringRef("v0.3.0"),
	})
	if err != nil {
		t.Fatalf("seed sprint: %v", err)
	}

	issue, err := app.CreateIssue(ctx, core.CreateIssueInput{
		ProjectRef: project.Key,
		IssueType:  core.IssueFeature,
		Title:      "Fix <script>xss</script>",
		SprintKey:  stringRef(sprint.Item.Key),
	})
	if err != nil {
		t.Fatalf("seed issue: %v", err)
	}
	if _, err := app.UpdateObject(ctx, core.UpdateObjectInput{Key: issue.Item.Key, Status: stringRef("open")}); err != nil {
		t.Fatalf("issue open: %v", err)
	}
	if _, err := app.UpdateObject(ctx, core.UpdateObjectInput{Key: issue.Item.Key, Status: stringRef("in_progress")}); err != nil {
		t.Fatalf("issue in_progress: %v", err)
	}
	if _, err := app.UpdateObject(ctx, core.UpdateObjectInput{Key: issue.Item.Key, Status: stringRef("done")}); err != nil {
		t.Fatalf("issue done: %v", err)
	}

	suite, err := app.CreateTestsuite(ctx, core.CreateTestsuiteInput{ProjectRef: stringRef(project.Key), Title: "Suite"})
	if err != nil {
		t.Fatalf("seed suite: %v", err)
	}
	tc, err := app.CreateTestcase(ctx, core.CreateTestcaseInput{ProjectRef: stringRef(project.Key), Title: "Case"})
	if err != nil {
		t.Fatalf("seed case: %v", err)
	}
	if err := app.AddTestcaseToSuite(ctx, suite.Item.Key, tc.Item.Key); err != nil {
		t.Fatalf("add case: %v", err)
	}
	run, err := app.CreateTestrun(ctx, core.CreateTestrunInput{
		Title:     "Run",
		SuiteKey:  stringRef(suite.Item.Key),
		SprintKey: stringRef(sprint.Item.Key),
		Release:   stringRef("v0.3.0"),
	})
	if err != nil {
		t.Fatalf("seed run: %v", err)
	}
	if _, err := app.RecordTestrunResult(ctx, core.RecordTestrunResultInput{RunKey: run.Key, CaseKey: tc.Item.Key, Status: core.TestResultPass}); err != nil {
		t.Fatalf("record result: %v", err)
	}
	if _, err := app.CompleteTestrun(ctx, run.Key, false); err != nil {
		t.Fatalf("complete run: %v", err)
	}

	if err := store.Close(); err != nil {
		t.Fatalf("close fixture store: %v", err)
	}
	return sprint.Item.Key
}

func TestReportMarkdownHTMLJSONAndOut(t *testing.T) {
	sprintKey := seedReportWorkspace(t)

	// Markdown to stdout (default format).
	code, stdout, stderr := runCLI(t, "report", "--sprint", sprintKey)
	if code != 0 {
		t.Fatalf("report md: exit %d (stderr: %s)", code, stderr)
	}
	if !strings.Contains(stdout, "# ShipYard Report") {
		t.Fatalf("expected markdown heading, got: %s", stdout)
	}
	if !strings.Contains(stdout, "## Summary") || !strings.Contains(stdout, "## QA") || !strings.Contains(stdout, "## Recent Activity") {
		t.Fatalf("expected markdown sections, got: %s", stdout)
	}

	// HTML to stdout, XSS-safe.
	code, stdout, stderr = runCLI(t, "report", "--sprint", sprintKey, "--format", "html")
	if code != 0 {
		t.Fatalf("report html: exit %d (stderr: %s)", code, stderr)
	}
	lower := strings.ToLower(stdout)
	if !strings.Contains(lower, "<!doctype html>") || !strings.Contains(lower, "<html") || !strings.Contains(lower, "</html>") {
		t.Fatalf("expected html document, got: %s", stdout)
	}
	if strings.Contains(stdout, "<script>xss</script>") || strings.Contains(stdout, "<script>alert(1)</script>") {
		t.Fatalf("expected escaped HTML, raw script tag found: %s", stdout)
	}
	if !strings.Contains(stdout, "&lt;script&gt;xss&lt;/script&gt;") {
		t.Fatalf("expected escaped title in HTML, got: %s", stdout)
	}

	// Global JSON mode forces Response[core.Report] envelope.
	code, stdout, stderr = runCLI(t, "--json", "report", "--sprint", sprintKey)
	if code != 0 {
		t.Fatalf("report json: exit %d (stderr: %s)", code, stderr)
	}
	resp := decodeResponse[core.Report](t, stdout)
	if !resp.OK || resp.Data == nil {
		t.Fatalf("expected ok json report response, got: %s", stdout)
	}
	if resp.Data.Sprint == nil || resp.Data.Sprint.Key != sprintKey {
		t.Fatalf("expected sprint %s in report, got: %+v", sprintKey, resp.Data.Sprint)
	}
	if resp.Data.Summary.Total != 1 {
		t.Fatalf("expected total 1, got: %d", resp.Data.Summary.Total)
	}
	if resp.Data.QA.Totals.Runs != 1 || resp.Data.QA.Totals.Passed != 1 {
		t.Fatalf("unexpected QA totals: %+v", resp.Data.QA.Totals)
	}

	// --out writes file and prints path.
	outPath := filepath.Join(t.TempDir(), "nested", "report.html")
	code, stdout, stderr = runCLI(t, "report", "--sprint", sprintKey, "--format", "html", "--out", outPath)
	if code != 0 {
		t.Fatalf("report out: exit %d (stderr: %s)", code, stderr)
	}
	if strings.TrimSpace(stdout) != outPath {
		t.Fatalf("expected output path %q, got %q", outPath, stdout)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read out file: %v", err)
	}
	if !strings.Contains(strings.ToLower(string(raw)), "<!doctype html>") {
		t.Fatalf("expected html in out file, got: %s", string(raw))
	}
	if strings.Contains(string(raw), "<script>xss</script>") {
		t.Fatalf("expected escaped HTML in out file")
	}
}

func TestReportRejectsMissingScopeAndInvalidFormat(t *testing.T) {
	seedReportWorkspace(t)

	code, _, _ := runCLI(t, "report")
	if code != 2 {
		t.Fatalf("expected exit 2 for missing scope, got %d", code)
	}

	code, _, _ = runCLI(t, "report", "--sprint", "SPRINT-001", "--format", "xml")
	if code != 2 {
		t.Fatalf("expected exit 2 for invalid format, got %d", code)
	}
}
