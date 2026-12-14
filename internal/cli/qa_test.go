package cli

import (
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
