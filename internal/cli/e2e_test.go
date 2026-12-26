package cli

import (
	"strings"
	"testing"

	"github.com/wearemobi/shipyard/internal/core"
)

func TestCLISearchAndLog(t *testing.T) {
	t.Chdir(t.TempDir())

	if code, _, stderr := runCLI(t, "init", "--user", "alice"); code != 0 {
		t.Fatalf("init workspace: exit %d (stderr: %s)", code, stderr)
	}

	code, stdout, stderr := runCLI(t,
		"project", "create", "shipyard",
		"--name", "ShipYard",
		"--namespace", "engineering",
		"--json",
	)
	project := requireSuccess[core.Project](t, code, stdout, stderr)
	if project.Key != "PROJ-001" {
		t.Fatalf("expected project key PROJ-001, got %q", project.Key)
	}

	code, stdout, stderr = runCLI(t,
		"issue", "create",
		"--project", "shipyard",
		"--type", "feature",
		"--title", "Add contact form",
		"--namespace", "engineering",
		"--json",
	)
	issue := requireSuccess[core.Detail[core.Issue]](t, code, stdout, stderr)
	if issue.Item.Key != "ISSUE-001" {
		t.Fatalf("expected issue key ISSUE-001, got %q", issue.Item.Key)
	}

	code, stdout, stderr = runCLI(t,
		"spec", "create",
		"--issue", "ISSUE-001",
		"--title", "Contact form design",
		"--namespace", "design",
		"--json",
	)
	spec := requireSuccess[core.Detail[core.Object]](t, code, stdout, stderr)
	if spec.Item.Key != "SPEC-001" {
		t.Fatalf("expected spec key SPEC-001, got %q", spec.Item.Key)
	}

	code, stdout, stderr = runCLI(t,
		"task", "create",
		"--spec", "SPEC-001",
		"--type", "build",
		"--title", "Implement contact form",
		"--assignee", "bob",
		"--json",
	)
	task := requireSuccess[core.Task](t, code, stdout, stderr)
	if task.Key != "TASK-001" {
		t.Fatalf("expected task key TASK-001, got %q", task.Key)
	}

	code, stdout, stderr = runCLI(t, "task", "update", "TASK-001", "--status", "in_progress", "--json")
	updated := requireSuccess[core.Task](t, code, stdout, stderr)
	if updated.Status != "in_progress" {
		t.Fatalf("expected task status in_progress, got %q", updated.Status)
	}

	// Search matches key, title and metadata across every object type.
	code, stdout, stderr = runCLI(t, "search", "contact", "--json")
	all := requireSuccess[core.Page[core.Object]](t, code, stdout, stderr)
	if all.Total != 3 || len(all.Items) != 3 {
		t.Fatalf("expected 3 search results, got %+v", all)
	}
	found := make(map[string]bool, len(all.Items))
	for _, item := range all.Items {
		found[item.Key] = true
	}
	for _, want := range []string{"ISSUE-001", "SPEC-001", "TASK-001"} {
		if !found[want] {
			t.Fatalf("expected %q in search results, got %+v", want, all.Items)
		}
	}

	// Search filtered by --type.
	code, stdout, stderr = runCLI(t, "search", "contact", "--type", "issue", "--json")
	issues := requireSuccess[core.Page[core.Object]](t, code, stdout, stderr)
	if issues.Total != 1 || len(issues.Items) != 1 || issues.Items[0].Key != "ISSUE-001" {
		t.Fatalf("expected only ISSUE-001 for --type issue, got %+v", issues)
	}

	// Search filtered by --type and --namespace.
	code, stdout, stderr = runCLI(t, "search", "contact", "--type", "spec", "--namespace", "design", "--json")
	specs := requireSuccess[core.Page[core.Object]](t, code, stdout, stderr)
	if specs.Total != 1 || len(specs.Items) != 1 || specs.Items[0].Key != "SPEC-001" {
		t.Fatalf("expected only SPEC-001 for --type spec --namespace design, got %+v", specs)
	}

	// Search filtered by --namespace only.
	code, stdout, stderr = runCLI(t, "search", "contact", "--namespace", "engineering", "--json")
	namespaced := requireSuccess[core.Page[core.Object]](t, code, stdout, stderr)
	if namespaced.Total != 1 || len(namespaced.Items) != 1 || namespaced.Items[0].Key != "ISSUE-001" {
		t.Fatalf("expected only ISSUE-001 for --namespace engineering, got %+v", namespaced)
	}

	// Search pagination flags keep the total and slice the page.
	code, stdout, stderr = runCLI(t, "search", "contact", "--limit", "1", "--offset", "1", "--json")
	page := requireSuccess[core.Page[core.Object]](t, code, stdout, stderr)
	if page.Total != 3 || len(page.Items) != 1 || page.Limit != 1 || page.Offset != 1 {
		t.Fatalf("expected a 1-item page at offset 1 out of 3, got %+v", page)
	}

	// Human search output renders a table with the matched key.
	code, stdout, stderr = runCLI(t, "search", "contact", "--type", "task")
	if code != 0 {
		t.Fatalf("human search: exit %d (stderr: %s)", code, stderr)
	}
	for _, want := range []string{"KEY", "TYPE", "TASK-001", "Implement contact form"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("expected human search to contain %q, got:\n%s", want, stdout)
		}
	}

	// General log exposes every create event with its object key as summary.
	code, stdout, stderr = runCLI(t, "log", "--last", "50", "--json")
	activity := requireSuccess[[]core.Activity](t, code, stdout, stderr)
	if len(activity) == 0 {
		t.Fatalf("expected a non-empty general log")
	}
	summaries := make(map[string]bool, len(activity))
	for _, entry := range activity {
		if entry.Summary != nil {
			summaries[*entry.Summary] = true
			if entry.ObjectKey == nil || *entry.ObjectKey != *entry.Summary {
				t.Fatalf("expected object_key %q for log entry, got %+v", *entry.Summary, entry)
			}
		}
	}
	for _, key := range []string{"PROJ-001", "ISSUE-001", "SPEC-001", "TASK-001"} {
		if !summaries[key] {
			t.Fatalf("expected general log to contain summary %q, got %+v", key, activity)
		}
	}

	// Log scoped to a single key only returns that object's timeline.
	code, stdout, stderr = runCLI(t, "log", "TASK-001", "--last", "5", "--json")
	taskLog := requireSuccess[[]core.Activity](t, code, stdout, stderr)
	if len(taskLog) == 0 {
		t.Fatalf("expected a non-empty task log")
	}
	actions := make(map[string]bool, len(taskLog))
	for _, entry := range taskLog {
		if entry.OID == nil || *entry.OID != task.ID {
			t.Fatalf("expected every task log entry to belong to %q, got %+v", task.ID, entry)
		}
		if entry.ObjectKey == nil || *entry.ObjectKey != "TASK-001" {
			t.Fatalf("expected object_key TASK-001 in task log, got %+v", entry)
		}
		actions[entry.Action] = true
	}
	if !actions["create"] || !actions["update"] {
		t.Fatalf("expected create and update actions in task log, got %+v", taskLog)
	}

	// Human log output renders the timeline table.
	code, stdout, stderr = runCLI(t, "log", "TASK-001", "--last", "5")
	if code != 0 {
		t.Fatalf("human log: exit %d (stderr: %s)", code, stderr)
	}
	for _, want := range []string{"CREATED_AT", "ACTION", "TASK-001", "update"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("expected human log to contain %q, got:\n%s", want, stdout)
		}
	}
}

func TestCLIQuickLookEndToEnd(t *testing.T) {
	t.Run("json", func(t *testing.T) {
		runQuickLook(t, true)
	})
	t.Run("human", func(t *testing.T) {
		runQuickLook(t, false)
	})
}

// runQuickLook ejecuta el flujo completo del Quick look de README.md en un
// workspace limpio, en modo --json o humano.
func runQuickLook(t *testing.T, jsonMode bool) {
	t.Helper()
	t.Chdir(t.TempDir())

	run := func(args ...string) (int, string, string) {
		if jsonMode {
			args = append(args, "--json")
		}
		return runCLI(t, args...)
	}
	mustRun := func(args ...string) (int, string, string) {
		code, stdout, stderr := run(args...)
		if code != 0 {
			t.Fatalf("%q: exit %d (stdout: %s, stderr: %s)", args, code, stdout, stderr)
		}
		return code, stdout, stderr
	}
	contains := func(output string, wants ...string) {
		t.Helper()
		for _, want := range wants {
			if !strings.Contains(output, want) {
				t.Fatalf("expected output to contain %q, got:\n%s", want, output)
			}
		}
	}

	_, stdout, _ := mustRun("init", "--user", "alice")
	if !jsonMode {
		contains(stdout, "WORKSPACE")
	}

	code, stdout, stderr := mustRun("project", "create", "acme-web", "--name", "Acme Web")
	if jsonMode {
		project := requireSuccess[core.Project](t, code, stdout, stderr)
		if project.Key != "PROJ-001" {
			t.Fatalf("expected project key PROJ-001, got %q", project.Key)
		}
	} else {
		contains(stdout, "PROJ-001", "Acme Web")
	}

	code, stdout, stderr = mustRun("issue", "create", "--project", "acme-web", "--type", "feature", "--title", "Add contact form")
	if jsonMode {
		issue := requireSuccess[core.Detail[core.Issue]](t, code, stdout, stderr)
		if issue.Item.Key != "ISSUE-001" {
			t.Fatalf("expected issue key ISSUE-001, got %q", issue.Item.Key)
		}
	} else {
		contains(stdout, "ISSUE-001", "Add contact form")
	}

	code, stdout, stderr = mustRun("spec", "create", "--issue", "ISSUE-001", "--title", "Contact form design")
	if jsonMode {
		spec := requireSuccess[core.Detail[core.Object]](t, code, stdout, stderr)
		if spec.Item.Key != "SPEC-001" {
			t.Fatalf("expected spec key SPEC-001, got %q", spec.Item.Key)
		}
	} else {
		contains(stdout, "SPEC-001", "Contact form design")
	}

	code, stdout, stderr = mustRun("task", "create", "--spec", "SPEC-001", "--type", "build", "--title", "Implement contact form")
	if jsonMode {
		task := requireSuccess[core.Task](t, code, stdout, stderr)
		if task.Key != "TASK-001" {
			t.Fatalf("expected task key TASK-001, got %q", task.Key)
		}
	} else {
		contains(stdout, "TASK-001", "Implement contact form")
	}

	code, stdout, stderr = mustRun("task", "update", "TASK-001", "--status", "done")
	if jsonMode {
		task := requireSuccess[core.Task](t, code, stdout, stderr)
		if task.Status != "done" {
			t.Fatalf("expected task status done, got %q", task.Status)
		}
	} else {
		contains(stdout, "TASK-001", "done")
	}

	code, stdout, stderr = mustRun("board", "--project", "acme-web")
	if jsonMode {
		view := requireSuccess[core.BoardView](t, code, stdout, stderr)
		keys := make(map[string]bool, len(view.Cols))
		for _, column := range view.Cols {
			for _, item := range column.Items {
				keys[item.Key] = true
			}
		}
		if !keys["ISSUE-001"] {
			t.Fatalf("expected board to list the issue, got %+v", view.Cols)
		}
	} else {
		contains(stdout, "[triage]", "ISSUE-001")
	}

	code, stdout, stderr = mustRun("log", "--last", "5")
	if jsonMode {
		activity := requireSuccess[[]core.Activity](t, code, stdout, stderr)
		if len(activity) == 0 {
			t.Fatalf("expected a non-empty log")
		}
	} else {
		contains(stdout, "CREATED_AT", "ACTION")
		if len(strings.Split(strings.TrimSpace(stdout), "\n")) < 2 {
			t.Fatalf("expected at least one log row, got:\n%s", stdout)
		}
	}
}

func TestCLILogLimitFlag(t *testing.T) {
	t.Chdir(t.TempDir())

	if code, _, stderr := runCLI(t, "init", "--user", "alice"); code != 0 {
		t.Fatalf("init workspace: exit %d (stderr: %s)", code, stderr)
	}
	if code, _, stderr := runCLI(t, "project", "create", "shipyard", "--name", "ShipYard"); code != 0 {
		t.Fatalf("create project: exit %d (stderr: %s)", code, stderr)
	}
	if code, _, stderr := runCLI(t, "issue", "create", "--project", "shipyard", "--type", "feature", "--title", "Add contact form"); code != 0 {
		t.Fatalf("create issue: exit %d (stderr: %s)", code, stderr)
	}

	code, stdout, stderr := runCLI(t, "log", "--limit", "1", "--json")
	activity := requireSuccess[[]core.Activity](t, code, stdout, stderr)
	if len(activity) != 1 {
		t.Fatalf("expected 1 log entry with --limit 1, got %d: %+v", len(activity), activity)
	}

	code, stdout, _ = runCLI(t, "log", "--limit", "1", "--last", "2", "--json")
	if code != 2 {
		t.Fatalf("expected exit code 2 for conflicting --limit/--last, got %d (stdout: %s)", code, stdout)
	}
	conflict := decodeResponse[struct{}](t, stdout)
	if conflict.OK || conflict.Error == nil || conflict.Error.Code != "INVALID_INPUT" {
		t.Fatalf("expected INVALID_INPUT conflict response, got %s", stdout)
	}

	code, stdout, _ = runCLI(t, "log", "--limit=-1", "--json")
	if code != 2 {
		t.Fatalf("expected exit code 2 for negative --limit, got %d (stdout: %s)", code, stdout)
	}
	negative := decodeResponse[struct{}](t, stdout)
	if negative.OK || negative.Error == nil || negative.Error.Code != "INVALID_INPUT" {
		t.Fatalf("expected INVALID_INPUT negative limit response, got %s", stdout)
	}
}

func TestCLILogDeterministicMultiFieldOrder(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	if code, _, stderr := runCLI(t, "init", "--user", "alice"); code != 0 {
		t.Fatalf("init workspace: exit %d (stderr: %s)", code, stderr)
	}
	if code, _, stderr := runCLI(t, "project", "create", "acme-web", "--name", "Acme Web"); code != 0 {
		t.Fatalf("create project: exit %d (stderr: %s)", code, stderr)
	}
	if code, _, stderr := runCLI(t,
		"issue", "create",
		"--project", "acme-web",
		"--type", "feature",
		"--title", "Original title",
		"--body", "v1",
	); code != 0 {
		t.Fatalf("create issue: exit %d (stderr: %s)", code, stderr)
	}
	if code, _, stderr := runCLI(t,
		"issue", "update", "ISSUE-001",
		"--title", "Updated title",
		"--status", "open",
		"--body", "v2",
	); code != 0 {
		t.Fatalf("update issue: exit %d (stderr: %s)", code, stderr)
	}

	code, firstRaw, stderr := runCLI(t, "log", "ISSUE-001", "--json")
	first := requireSuccess[[]core.Activity](t, code, firstRaw, stderr)
	code, secondRaw, stderr := runCLI(t, "log", "ISSUE-001", "--json")
	second := requireSuccess[[]core.Activity](t, code, secondRaw, stderr)

	if strings.Contains(firstRaw, `"seq"`) {
		t.Fatalf("log JSON must not expose internal seq field: %s", firstRaw)
	}
	if len(first) != len(second) {
		t.Fatalf("log lengths differ: %d vs %d", len(first), len(second))
	}
	for i := range first {
		if first[i].ID != second[i].ID {
			t.Fatalf("log order differs at %d: %s vs %s", i, first[i].ID, second[i].ID)
		}
	}

	var fields []string
	for _, activity := range first {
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
}
