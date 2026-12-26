package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wearemobi/shipyard/internal/core"
)

func TestCLIQAHumanAndJSONFlow(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	code, stdout, stderr := runCLI(t, "init", "--user", "alice", "--json")
	_ = requireSuccess[initResult](t, code, stdout, stderr)

	code, stdout, stderr = runCLI(t, "project", "create", "shipyard", "--name", "ShipYard", "--json")
	_ = requireSuccess[core.Project](t, code, stdout, stderr)

	// testcase create/list/show/update
	code, stdout, stderr = runCLI(t,
		"testcase", "create",
		"--title", "Manual login",
		"--mode", "manual",
		"--project", "shipyard",
		"--body", "Check login form",
		"--json",
	)
	tc1 := requireSuccess[core.Detail[core.Testcase]](t, code, stdout, stderr)
	if tc1.Item.Key != "TESTCASE-001" || tc1.Item.Mode != core.TestcaseManual {
		t.Fatalf("unexpected testcase create: %+v", tc1.Item)
	}

	code, stdout, stderr = runCLI(t,
		"testcase", "create",
		"--title", "API smoke",
		"--mode", "automated",
		"--project", "shipyard",
		"--json",
	)
	tc2 := requireSuccess[core.Detail[core.Testcase]](t, code, stdout, stderr)
	if tc2.Item.Key != "TESTCASE-002" || tc2.Item.Mode != core.TestcaseAutomated {
		t.Fatalf("unexpected testcase create: %+v", tc2.Item)
	}

	code, stdout, stderr = runCLI(t, "testcase", "list", "--project", "shipyard", "--mode", "manual", "--json")
	list := requireSuccess[core.Page[core.Testcase]](t, code, stdout, stderr)
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].Key != "TESTCASE-001" {
		t.Fatalf("unexpected testcase list: %+v", list)
	}

	code, stdout, stderr = runCLI(t, "testcase", "show", "TESTCASE-001", "--md")
	if code != 0 {
		t.Fatalf("testcase show --md failed: %d stderr=%s", code, stderr)
	}
	if !strings.Contains(stdout, "# TESTCASE-001: Manual login") || !strings.Contains(stdout, "Check login form") {
		t.Fatalf("unexpected testcase markdown output: %q", stdout)
	}

	code, stdout, stderr = runCLI(t,
		"testcase", "update", "TESTCASE-001",
		"--title", "Manual login v2",
		"--status", "approved",
		"--mode", "automated",
		"--body", "Updated body",
		"--if-version", "1",
		"--json",
	)
	updated := requireSuccess[core.Detail[core.Testcase]](t, code, stdout, stderr)
	if updated.Item.Title != "Manual login v2" || updated.Item.Mode != core.TestcaseAutomated || updated.Item.Version != 2 {
		t.Fatalf("unexpected testcase update: %+v", updated.Item)
	}

	// testsuite create/add/remove/show
	code, stdout, stderr = runCLI(t,
		"testsuite", "create",
		"--title", "Smoke suite",
		"--project", "shipyard",
		"--release", "v0.3.0",
		"--json",
	)
	suite := requireSuccess[core.Detail[core.Testsuite]](t, code, stdout, stderr)
	if suite.Item.Key != "TESTSUITE-001" {
		t.Fatalf("unexpected testsuite key: %q", suite.Item.Key)
	}

	code, stdout, stderr = runCLI(t, "testsuite", "add", "TESTSUITE-001", "TESTCASE-001", "--json")
	suiteDetail := requireSuccess[core.TestsuiteDetail](t, code, stdout, stderr)
	if len(suiteDetail.Cases) != 1 || suiteDetail.Cases[0].Key != "TESTCASE-001" {
		t.Fatalf("unexpected suite after add: %+v", suiteDetail.Cases)
	}

	code, stdout, stderr = runCLI(t, "testsuite", "add", "TESTSUITE-001", "TESTCASE-002", "--json")
	suiteDetail = requireSuccess[core.TestsuiteDetail](t, code, stdout, stderr)
	if len(suiteDetail.Cases) != 2 {
		t.Fatalf("expected 2 cases after add: %+v", suiteDetail.Cases)
	}

	code, stdout, stderr = runCLI(t, "testsuite", "show", "TESTSUITE-001")
	if code != 0 {
		t.Fatalf("testsuite show failed: %d stderr=%s", code, stderr)
	}
	if !strings.Contains(stdout, "TESTSUITE-001") || !strings.Contains(stdout, "TESTCASE-001") || !strings.Contains(stdout, "TESTCASE-002") {
		t.Fatalf("unexpected testsuite human output: %q", stdout)
	}

	code, stdout, stderr = runCLI(t, "testsuite", "remove", "TESTSUITE-001", "TESTCASE-002", "--json")
	suiteDetail = requireSuccess[core.TestsuiteDetail](t, code, stdout, stderr)
	if len(suiteDetail.Cases) != 1 || suiteDetail.Cases[0].Key != "TESTCASE-001" {
		t.Fatalf("unexpected suite after remove: %+v", suiteDetail.Cases)
	}

	// testrun create/record/complete/show/list
	code, stdout, stderr = runCLI(t,
		"testrun", "create",
		"--title", "Release run",
		"--suite", "TESTSUITE-001",
		"--release", "v0.3.0",
		"--commit", "abc123",
		"--json",
	)
	run := requireSuccess[core.Testrun](t, code, stdout, stderr)
	if run.Key != "TESTRUN-001" || run.Status != core.TestrunRunning {
		t.Fatalf("unexpected testrun create: %+v", run)
	}

	code, stdout, stderr = runCLI(t,
		"testrun", "record", "TESTRUN-001", "TESTCASE-001",
		"--status", "pass",
		"--notes", "looks good",
		"--json",
	)
	result := requireSuccess[core.TestrunResult](t, code, stdout, stderr)
	if result.Status != core.TestResultPass || result.CaseKey != "TESTCASE-001" {
		t.Fatalf("unexpected testrun record: %+v", result)
	}

	code, stdout, stderr = runCLI(t, "testrun", "complete", "TESTRUN-001", "--status", "passed", "--json")
	completed := requireSuccess[core.TestrunDetail](t, code, stdout, stderr)
	if completed.Item.Status != core.TestrunPassed {
		t.Fatalf("unexpected testrun complete status: %+v", completed.Item)
	}

	code, stdout, stderr = runCLI(t, "testrun", "show", "TESTRUN-001")
	if code != 0 {
		t.Fatalf("testrun show failed: %d stderr=%s", code, stderr)
	}
	if !strings.Contains(stdout, "TESTRUN-001") || !strings.Contains(stdout, "TESTCASE-001") || !strings.Contains(stdout, "pass") {
		t.Fatalf("unexpected testrun show output: %q", stdout)
	}

	code, stdout, stderr = runCLI(t, "testrun", "list", "--suite", "TESTSUITE-001", "--release", "v0.3.0", "--json")
	runs := requireSuccess[core.Page[core.Testrun]](t, code, stdout, stderr)
	if runs.Total != 1 || len(runs.Items) != 1 || runs.Items[0].Key != "TESTRUN-001" {
		t.Fatalf("unexpected testrun list: %+v", runs)
	}
}

func TestCLIQAErrors(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	code, stdout, stderr := runCLI(t, "init", "--user", "alice", "--json")
	_ = requireSuccess[initResult](t, code, stdout, stderr)

	code, stdout, stderr = runCLI(t, "project", "create", "shipyard", "--name", "ShipYard", "--json")
	_ = requireSuccess[core.Project](t, code, stdout, stderr)

	// INVALID_INPUT
	code, stdout, _ = runCLI(t, "testcase", "create", "--mode", "manual", "--json")
	if code != 2 {
		t.Fatalf("expected invalid input exit code 2, got %d", code)
	}
	resp := decodeResponse[any](t, stdout)
	if resp.Error == nil || resp.Error.Code != "INVALID_INPUT" {
		t.Fatalf("expected INVALID_INPUT, got %+v", resp.Error)
	}

	// NOT_FOUND
	code, stdout, _ = runCLI(t, "testcase", "show", "TESTCASE-999", "--json")
	if code != 3 {
		t.Fatalf("expected not found exit code 3, got %d", code)
	}
	resp = decodeResponse[any](t, stdout)
	if resp.Error == nil || resp.Error.Code != "NOT_FOUND" {
		t.Fatalf("expected NOT_FOUND, got %+v", resp.Error)
	}

	// setup for conflict
	code, stdout, stderr = runCLI(t, "testcase", "create", "--title", "Case", "--mode", "manual", "--project", "shipyard", "--json")
	tc := requireSuccess[core.Detail[core.Testcase]](t, code, stdout, stderr)
	code, stdout, stderr = runCLI(t, "testsuite", "create", "--title", "Suite", "--project", "shipyard", "--json")
	suite := requireSuccess[core.Detail[core.Testsuite]](t, code, stdout, stderr)
	code, stdout, stderr = runCLI(t, "testsuite", "add", suite.Item.Key, tc.Item.Key, "--json")
	_ = requireSuccess[core.TestsuiteDetail](t, code, stdout, stderr)
	code, stdout, stderr = runCLI(t, "testrun", "create", "--title", "Run", "--suite", suite.Item.Key, "--json")
	run := requireSuccess[core.Testrun](t, code, stdout, stderr)
	code, stdout, stderr = runCLI(t, "testrun", "record", run.Key, tc.Item.Key, "--status", "pass", "--json")
	_ = requireSuccess[core.TestrunResult](t, code, stdout, stderr)
	code, stdout, stderr = runCLI(t, "testrun", "complete", run.Key, "--json")
	_ = requireSuccess[core.TestrunDetail](t, code, stdout, stderr)

	// CONFLICT: record on completed run
	code, stdout, _ = runCLI(t, "testrun", "record", run.Key, tc.Item.Key, "--status", "fail", "--json")
	if code != 4 {
		t.Fatalf("expected conflict exit code 4, got %d", code)
	}
	resp = decodeResponse[any](t, stdout)
	if resp.Error == nil || resp.Error.Code != "CONFLICT" {
		t.Fatalf("expected CONFLICT, got %+v", resp.Error)
	}

	// CONFLICT: complete twice
	code, stdout, _ = runCLI(t, "testrun", "complete", run.Key, "--json")
	if code != 4 {
		t.Fatalf("expected conflict exit code 4, got %d", code)
	}
	resp = decodeResponse[any](t, stdout)
	if resp.Error == nil || resp.Error.Code != "CONFLICT" {
		t.Fatalf("expected CONFLICT, got %+v", resp.Error)
	}

	// CONFLICT: wrong if-version on testcase update
	code, stdout, _ = runCLI(t, "testcase", "update", tc.Item.Key, "--title", "X", "--if-version", "999", "--json")
	if code != 4 {
		t.Fatalf("expected conflict exit code 4, got %d", code)
	}
	resp = decodeResponse[any](t, stdout)
	if resp.Error == nil || resp.Error.Code != "CONFLICT" {
		t.Fatalf("expected CONFLICT, got %+v", resp.Error)
	}

	// NOT_FOUND: missing testsuite
	code, stdout, _ = runCLI(t, "testsuite", "show", "TESTSUITE-999", "--json")
	if code != 3 {
		t.Fatalf("expected not found exit code 3, got %d", code)
	}
	resp = decodeResponse[any](t, stdout)
	if resp.Error == nil || resp.Error.Code != "NOT_FOUND" {
		t.Fatalf("expected NOT_FOUND, got %+v", resp.Error)
	}
}

func TestCLITestsuiteUpdate(t *testing.T) {
	initWorkspace(t)

	code, stdout, stderr := runCLI(t,
		"testsuite", "create",
		"--title", "Smoke suite",
		"--project", "shipyard",
		"--release", "v0.5.1",
		"--body", "v1 body",
		"--json",
	)
	created := requireSuccess[core.Detail[core.Testsuite]](t, code, stdout, stderr)
	if created.Item.Key != "TESTSUITE-001" || created.Item.Status != "draft" || created.Item.Version != 1 {
		t.Fatalf("unexpected testsuite create: %+v", created.Item)
	}

	code, stdout, stderr = runCLI(t,
		"testsuite", "update", "TESTSUITE-001",
		"--title", "Smoke suite v2",
		"--status", "approved",
		"--body", "v2 body",
		"--if-version", "1",
		"--json",
	)
	updated := requireSuccess[core.TestsuiteDetail](t, code, stdout, stderr)
	if updated.Item.Title != "Smoke suite v2" || updated.Item.Status != "approved" || updated.Item.Version != 2 {
		t.Fatalf("unexpected testsuite update: %+v", updated.Item)
	}
	if updated.Content == nil || updated.Content.Version != 2 || updated.Content.Body != "v2 body" {
		t.Fatalf("unexpected testsuite updated content: %+v", updated.Content)
	}

	bodyPath := filepath.Join(t.TempDir(), "suite-v3.md")
	if err := os.WriteFile(bodyPath, []byte("v3 body from file"), 0o600); err != nil {
		t.Fatalf("write suite body file: %v", err)
	}
	code, stdout, stderr = runCLI(t,
		"testsuite", "update", "TESTSUITE-001",
		"--status", "archived",
		"--body-file", bodyPath,
	)
	if code != 0 {
		t.Fatalf("human testsuite update exit %d stdout=%s stderr=%s", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "KEY:") || !strings.Contains(stdout, "TESTSUITE-001") || !strings.Contains(stdout, "STATUS:") || !strings.Contains(stdout, "archived") || !strings.Contains(stdout, "v3 body from file") {
		t.Fatalf("unexpected human testsuite update output: %q", stdout)
	}

	code, stdout, stderr = runCLI(t, "testsuite", "show", "TESTSUITE-001", "--md")
	if code != 0 || !strings.Contains(stdout, "# TESTSUITE-001: Smoke suite v2") || !strings.Contains(stdout, "v3 body from file") {
		t.Fatalf("testsuite show --md after update failed: code=%d stdout=%q stderr=%s", code, stdout, stderr)
	}

	code, stdout, _ = runCLI(t, "testsuite", "update", "TESTSUITE-001", "--status", "bogus", "--json")
	if code != 2 {
		t.Fatalf("invalid testsuite status exit = %d, want 2", code)
	}
	if resp := decodeResponse[struct{}](t, stdout); resp.Error == nil || resp.Error.Code != "INVALID_INPUT" {
		t.Fatalf("invalid testsuite status response = %+v", resp.Error)
	}

	code, stdout, _ = runCLI(t, "testsuite", "update", "TESTSUITE-001", "--title", "Stale", "--if-version", "1", "--json")
	if code != 4 {
		t.Fatalf("stale testsuite update exit = %d, want 4", code)
	}
	if resp := decodeResponse[struct{}](t, stdout); resp.Error == nil || resp.Error.Code != "CONFLICT" {
		t.Fatalf("stale testsuite update response = %+v", resp.Error)
	}

	code, stdout, _ = runCLI(t, "testsuite", "update", "TESTSUITE-999", "--title", "Missing", "--json")
	if code != 3 {
		t.Fatalf("missing testsuite update exit = %d, want 3", code)
	}
	if resp := decodeResponse[struct{}](t, stdout); resp.Error == nil || resp.Error.Code != "NOT_FOUND" {
		t.Fatalf("missing testsuite update response = %+v", resp.Error)
	}

	code, stdout, stderr = runCLI(t, "log", "TESTSUITE-001", "--json")
	activities := requireSuccess[[]core.Activity](t, code, stdout, stderr)
	fields := map[string]bool{}
	for _, activity := range activities {
		if activity.Action == "update" && activity.Field != nil {
			fields[*activity.Field] = true
		}
	}
	for _, want := range []string{"title", "status", "body"} {
		if !fields[want] {
			t.Fatalf("activity log missing update field %q: %+v", want, activities)
		}
	}
}

func TestCLIQAProjectAndModeFilters(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	code, stdout, stderr := runCLI(t, "init", "--user", "alice", "--json")
	_ = requireSuccess[initResult](t, code, stdout, stderr)

	code, stdout, stderr = runCLI(t, "project", "create", "p1", "--name", "P1", "--json")
	_ = requireSuccess[core.Project](t, code, stdout, stderr)
	code, stdout, stderr = runCLI(t, "project", "create", "p2", "--name", "P2", "--json")
	_ = requireSuccess[core.Project](t, code, stdout, stderr)

	for _, tc := range []struct {
		title   string
		mode    string
		project string
	}{
		{"Manual 1", "manual", "p1"},
		{"Automated 1", "automated", "p1"},
		{"Manual P2", "manual", "p2"},
	} {
		code, stdout, stderr = runCLI(t, "testcase", "create", "--title", tc.title, "--mode", tc.mode, "--project", tc.project, "--json")
		_ = requireSuccess[core.Detail[core.Testcase]](t, code, stdout, stderr)
	}
	for _, tc := range []struct{ title, project string }{
		{"Suite P1", "p1"},
		{"Suite P2", "p2"},
	} {
		code, stdout, stderr = runCLI(t, "testsuite", "create", "--title", tc.title, "--project", tc.project, "--json")
		_ = requireSuccess[core.Detail[core.Testsuite]](t, code, stdout, stderr)
	}

	code, stdout, stderr = runCLI(t, "testcase", "list", "--project", "p1", "--json")
	cases := requireSuccess[core.Page[core.Object]](t, code, stdout, stderr)
	if cases.Total != 2 || len(cases.Items) != 2 {
		t.Fatalf("testcase list --project p1 = %+v, want 2", cases)
	}

	code, stdout, stderr = runCLI(t, "testcase", "list", "--project", "p1", "--mode", "manual", "--json")
	manual := requireSuccess[core.Page[core.Object]](t, code, stdout, stderr)
	if manual.Total != 1 || len(manual.Items) != 1 || manual.Items[0].Key != "TESTCASE-001" {
		t.Fatalf("testcase list --project p1 --mode manual = %+v, want TESTCASE-001", manual)
	}

	code, stdout, stderr = runCLI(t, "testcase", "list", "--project", "p2", "--mode", "automated", "--json")
	none := requireSuccess[core.Page[core.Object]](t, code, stdout, stderr)
	if none.Total != 0 {
		t.Fatalf("testcase list --project p2 --mode automated total = %d, want 0", none.Total)
	}

	code, stdout, stderr = runCLI(t, "testcase", "list", "--project", "p2", "--json")
	p2Cases := requireSuccess[core.Page[core.Object]](t, code, stdout, stderr)
	if p2Cases.Total != 1 || p2Cases.Items[0].Key != "TESTCASE-003" {
		t.Fatalf("testcase list --project p2 = %+v, want TESTCASE-003", p2Cases)
	}

	code, stdout, _ = runCLI(t, "testcase", "list", "--mode", "bogus", "--json")
	if code != 2 {
		t.Fatalf("invalid testcase mode exit = %d, want 2", code)
	}
	if resp := decodeResponse[struct{}](t, stdout); resp.Error == nil || resp.Error.Code != "INVALID_INPUT" {
		t.Fatalf("invalid testcase mode response = %+v, want INVALID_INPUT", resp.Error)
	}

	code, stdout, stderr = runCLI(t, "testsuite", "list", "--project", "p1", "--json")
	suites := requireSuccess[core.Page[core.Object]](t, code, stdout, stderr)
	if suites.Total != 1 || suites.Items[0].Key != "TESTSUITE-001" {
		t.Fatalf("testsuite list --project p1 = %+v, want TESTSUITE-001", suites)
	}
	code, stdout, stderr = runCLI(t, "testsuite", "list", "--project", "p2", "--json")
	suites = requireSuccess[core.Page[core.Object]](t, code, stdout, stderr)
	if suites.Total != 1 || suites.Items[0].Key != "TESTSUITE-002" {
		t.Fatalf("testsuite list --project p2 = %+v, want TESTSUITE-002", suites)
	}
}
