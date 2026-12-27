package core_test

import (
	"context"
	"errors"
	"testing"

	"github.com/wearemobi/shipyard/internal/core"
)

func TestTestcaseAndTestsuiteLifecycle(t *testing.T) {
	ctx := context.Background()
	store := newStore(t)
	app := newApp(t, store, "alice")

	project := mustCreateProject(t, app)
	specDetail, err := app.CreateSpec(ctx, core.CreateSpecInput{
		ProjectRef: ptr("acme-web"),
		Title:      "Contact form design",
		Body:       ptr("# SPEC-001: Contact form design"),
	})
	mustNoError(t, err, "create spec")
	spec := specDetail.Item

	manual, err := app.CreateTestcase(ctx, core.CreateTestcaseInput{
		SpecKey:    ptr(spec.Key),
		ProjectRef: ptr("acme-web"),
		Title:      "Submit contact form",
		Mode:       core.TestcaseManual,
		Body:       ptr("Manual check on mobile"),
	})
	mustNoError(t, err, "create manual testcase")
	if manual.Item.Key != "TESTCASE-001" || manual.Item.Status != "draft" || manual.Item.Version != 1 {
		t.Fatalf("unexpected testcase: %+v", manual.Item)
	}
	if manual.Item.Mode != core.TestcaseManual {
		t.Fatalf("mode = %q, want manual", manual.Item.Mode)
	}
	if manual.Content == nil || manual.Content.Version != 1 {
		t.Fatalf("expected content v1, got %+v", manual.Content)
	}
	if !hasLink(manual.Links, spec.ID, core.LinkLinksTo) || !hasLink(manual.Links, project.ID, core.LinkLinksTo) {
		t.Fatalf("expected testcase linked to spec and project, got %+v", manual.Links)
	}

	automated, err := app.CreateTestcase(ctx, core.CreateTestcaseInput{
		Title: "Automated form validation",
		Mode:  core.TestcaseAutomated,
	})
	mustNoError(t, err, "create automated testcase")
	if automated.Item.Key != "TESTCASE-002" || automated.Item.Mode != core.TestcaseAutomated {
		t.Fatalf("unexpected automated testcase: %+v", automated.Item)
	}

	defaultMode, err := app.CreateTestcase(ctx, core.CreateTestcaseInput{Title: "Default mode case"})
	mustNoError(t, err, "create default-mode testcase")
	if defaultMode.Item.Mode != core.TestcaseManual {
		t.Fatalf("default mode = %q, want manual", defaultMode.Item.Mode)
	}

	if _, err := app.CreateTestcase(ctx, core.CreateTestcaseInput{Title: "Bad mode", Mode: "magic"}); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("invalid mode error = %v, want ErrInvalidInput", err)
	}

	gotCase, err := app.GetTestcase(ctx, "TESTCASE-001")
	mustNoError(t, err, "get testcase")
	if gotCase.Item.Title != "Submit contact form" || gotCase.Content == nil {
		t.Fatalf("unexpected testcase detail: %+v", gotCase)
	}

	updated, err := app.UpdateTestcase(ctx, core.UpdateTestcaseInput{
		Key:             "TESTCASE-001",
		Title:           ptr("Submit contact form v2"),
		Status:          ptr("approved"),
		Mode:            ptr(core.TestcaseAutomated),
		Body:            ptr("Automated on desktop and mobile"),
		ExpectedVersion: ptr(1),
	})
	mustNoError(t, err, "update testcase")
	if updated.Item.Version != 2 || updated.Item.Status != "approved" || updated.Item.Mode != core.TestcaseAutomated {
		t.Fatalf("unexpected updated testcase: %+v", updated.Item)
	}
	if updated.Content == nil || updated.Content.Version != 2 {
		t.Fatalf("expected content v2, got %+v", updated.Content)
	}

	if _, err := app.UpdateTestcase(ctx, core.UpdateTestcaseInput{
		Key:             "TESTCASE-001",
		Title:           ptr("Stale"),
		ExpectedVersion: ptr(1),
	}); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("stale update error = %v, want ErrConflict", err)
	}
	if _, err := app.UpdateTestcase(ctx, core.UpdateTestcaseInput{
		Key:    "TESTCASE-001",
		Status: ptr("bogus"),
	}); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("invalid status error = %v, want ErrInvalidInput", err)
	}
	if _, err := app.UpdateTestcase(ctx, core.UpdateTestcaseInput{
		Key:  "TESTCASE-001",
		Mode: ptr(core.TestcaseMode("bogus")),
	}); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("invalid mode error = %v, want ErrInvalidInput", err)
	}

	casesPage, err := app.ListTestcases(ctx, core.ListFilter{SortBy: "key"})
	mustNoError(t, err, "list testcases")
	if casesPage.Total != 3 || casesPage.Items[0].Key != "TESTCASE-001" {
		t.Fatalf("unexpected testcases page: %+v", casesPage)
	}

	suiteDetail, err := app.CreateTestsuite(ctx, core.CreateTestsuiteInput{
		SpecKey:    ptr(spec.Key),
		ProjectRef: ptr("acme-web"),
		Title:      "Contact form suite",
		Body:       ptr("Regression suite"),
	})
	mustNoError(t, err, "create testsuite")
	suite := suiteDetail.Item
	if suite.Key != "TESTSUITE-001" || suite.Status != "draft" || suiteDetail.Content == nil {
		t.Fatalf("unexpected testsuite: %+v", suiteDetail)
	}
	if !hasLink(suiteDetail.Links, spec.ID, core.LinkLinksTo) || !hasLink(suiteDetail.Links, project.ID, core.LinkLinksTo) {
		t.Fatalf("expected testsuite linked to spec and project, got %+v", suiteDetail.Links)
	}

	mustNoError(t, app.AddTestcaseToSuite(ctx, suite.Key, "TESTCASE-002"), "add case 2")
	mustNoError(t, app.AddTestcaseToSuite(ctx, suite.Key, "TESTCASE-001"), "add case 1")
	if err := app.AddTestcaseToSuite(ctx, suite.Key, "TESTCASE-002"); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("duplicate add error = %v, want ErrConflict", err)
	}
	if err := app.AddTestcaseToSuite(ctx, suite.Key, "TESTCASE-999"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("missing case add error = %v, want ErrNotFound", err)
	}

	gotSuite, err := app.GetTestsuite(ctx, suite.Key)
	mustNoError(t, err, "get testsuite")
	if len(gotSuite.Cases) != 2 || gotSuite.Cases[0].Key != "TESTCASE-002" || gotSuite.Cases[1].Key != "TESTCASE-001" {
		t.Fatalf("suite cases order = %+v, want TESTCASE-002 then TESTCASE-001", gotSuite.Cases)
	}

	mustNoError(t, app.RemoveTestcaseFromSuite(ctx, suite.Key, "TESTCASE-002"), "remove case 2")
	gotSuite, err = app.GetTestsuite(ctx, suite.Key)
	mustNoError(t, err, "get testsuite after remove")
	if len(gotSuite.Cases) != 1 || gotSuite.Cases[0].Key != "TESTCASE-001" {
		t.Fatalf("suite cases after remove = %+v, want TESTCASE-001", gotSuite.Cases)
	}
	if err := app.RemoveTestcaseFromSuite(ctx, suite.Key, "TESTCASE-002"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("second remove error = %v, want ErrNotFound", err)
	}

	suitePage, err := app.ListTestsuites(ctx, core.ListFilter{SortBy: "key"})
	mustNoError(t, err, "list testsuites")
	if suitePage.Total != 1 || suitePage.Items[0].Key != suite.Key {
		t.Fatalf("unexpected testsuites page: %+v", suitePage)
	}

	suiteLog, err := app.Log(ctx, &suite.Key, 50)
	mustNoError(t, err, "suite log")
	mustFindAction(t, suiteLog, "add_case")
	mustFindAction(t, suiteLog, "remove_case")
}

func TestTestrunLifecycle(t *testing.T) {
	ctx := context.Background()
	store := newStore(t)
	app := newApp(t, store, "alice")

	mustCreateProject(t, app)
	specDetail, err := app.CreateSpec(ctx, core.CreateSpecInput{
		ProjectRef: ptr("acme-web"),
		Title:      "QA run spec",
	})
	mustNoError(t, err, "create spec")
	spec := specDetail.Item

	sprintDetail, err := app.CreateSprint(ctx, core.CreateSprintInput{
		Title: "Sprint QA",
		Goal:  "Validate contact form",
	})
	mustNoError(t, err, "create sprint")
	sprint := sprintDetail.Item

	suiteDetail, err := app.CreateTestsuite(ctx, core.CreateTestsuiteInput{
		SpecKey: ptr(spec.Key),
		Title:   "Contact form suite",
	})
	mustNoError(t, err, "create testsuite")
	suite := suiteDetail.Item

	for _, input := range []core.CreateTestcaseInput{
		{Title: "Case one", Mode: core.TestcaseManual},
		{Title: "Case two", Mode: core.TestcaseAutomated},
		{Title: "Case three", Mode: core.TestcaseAutomated},
	} {
		_, err := app.CreateTestcase(ctx, input)
		mustNoError(t, err, "create testcase")
	}

	run, err := app.CreateTestrun(ctx, core.CreateTestrunInput{
		Title:     "Contact form run",
		SuiteKey:  ptr(suite.Key),
		SprintKey: ptr(sprint.Key),
		Release:   ptr("v0.3.0"),
		CommitSHA: ptr("abcdef123456"),
	})
	mustNoError(t, err, "create testrun")
	if run.Key != "TESTRUN-001" || run.Status != core.TestrunRunning {
		t.Fatalf("unexpected testrun: %+v", run)
	}
	if run.Executor != "alice" {
		t.Fatalf("executor = %q, want alice", run.Executor)
	}
	if run.SuiteOID == nil || *run.SuiteOID != suite.ID {
		t.Fatalf("suite oid = %v, want %s", run.SuiteOID, suite.ID)
	}
	if run.SprintOID == nil || *run.SprintOID != sprint.ID {
		t.Fatalf("sprint oid = %v, want %s", run.SprintOID, sprint.ID)
	}

	if _, err := app.CreateTestrun(ctx, core.CreateTestrunInput{Title: "Bad suite", SuiteKey: ptr("TESTCASE-001")}); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("suite type mismatch error = %v, want ErrNotFound", err)
	}

	first, err := app.RecordTestrunResult(ctx, core.RecordTestrunResultInput{
		RunKey:  run.Key,
		CaseKey: "TESTCASE-001",
		Status:  core.TestResultPass,
	})
	mustNoError(t, err, "record pass")
	if first.CaseKey != "TESTCASE-001" || first.CaseTitle != "Case one" || first.Status != core.TestResultPass {
		t.Fatalf("unexpected result: %+v", first)
	}

	_, err = app.RecordTestrunResult(ctx, core.RecordTestrunResultInput{
		RunKey:  run.Key,
		CaseKey: "TESTCASE-002",
		Status:  core.TestResultFail,
		Notes:   ptr("broken validation"),
	})
	mustNoError(t, err, "record fail")

	// Upserting the same case replaces the previous outcome.
	upserted, err := app.RecordTestrunResult(ctx, core.RecordTestrunResultInput{
		RunKey:  run.Key,
		CaseKey: "TESTCASE-001",
		Status:  core.TestResultSkip,
	})
	mustNoError(t, err, "record skip (upsert)")
	if upserted.CaseKey != "TESTCASE-001" {
		t.Fatalf("upserted result = %+v, want TESTCASE-001", upserted)
	}

	if _, err := app.RecordTestrunResult(ctx, core.RecordTestrunResultInput{
		RunKey:  run.Key,
		CaseKey: "TESTCASE-999",
		Status:  core.TestResultPass,
	}); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("missing case error = %v, want ErrNotFound", err)
	}
	if _, err := app.RecordTestrunResult(ctx, core.RecordTestrunResultInput{
		RunKey:  run.Key,
		CaseKey: "TESTCASE-001",
		Status:  core.TestResultStatus("bogus"),
	}); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("invalid result status error = %v, want ErrInvalidInput", err)
	}

	detail, err := app.GetTestrun(ctx, run.Key)
	mustNoError(t, err, "get testrun")
	if len(detail.Results) != 2 {
		t.Fatalf("results = %d, want 2", len(detail.Results))
	}
	if detail.Results[0].CaseKey != "TESTCASE-001" || detail.Results[0].Status != core.TestResultSkip {
		t.Fatalf("first result = %+v, want TESTCASE-001 skip", detail.Results[0])
	}

	completed, err := app.CompleteTestrun(ctx, run.Key, false)
	mustNoError(t, err, "complete failed run")
	if completed.Item.Status != core.TestrunFailed {
		t.Fatalf("derived status = %q, want failed", completed.Item.Status)
	}
	if completed.Item.CompletedAt == nil || completed.Item.Verdict == nil {
		t.Fatalf("completed run missing verdict/completed_at: %+v", completed.Item)
	}
	if *completed.Item.Verdict != "0 passed, 1 failed, 1 skipped" {
		t.Fatalf("verdict = %q, want 0 passed, 1 failed, 1 skipped", *completed.Item.Verdict)
	}

	if _, err := app.CompleteTestrun(ctx, run.Key, false); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("second complete error = %v, want ErrConflict", err)
	}
	if _, err := app.RecordTestrunResult(ctx, core.RecordTestrunResultInput{
		RunKey:  run.Key,
		CaseKey: "TESTCASE-003",
		Status:  core.TestResultPass,
	}); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("record on completed run error = %v, want ErrConflict", err)
	}

	// A run with only passing/skipped cases derives passed.
	passingRun, err := app.CreateTestrun(ctx, core.CreateTestrunInput{
		Title:    "Passing run",
		SuiteKey: ptr(suite.Key),
		Release:  ptr("v0.3.0"),
		Executor: ptr("bob"),
	})
	mustNoError(t, err, "create passing testrun")
	if passingRun.Key != "TESTRUN-002" || passingRun.Executor != "bob" {
		t.Fatalf("unexpected passing run: %+v", passingRun)
	}
	_, err = app.RecordTestrunResult(ctx, core.RecordTestrunResultInput{
		RunKey:  passingRun.Key,
		CaseKey: "TESTCASE-003",
		Status:  core.TestResultPass,
	})
	mustNoError(t, err, "record passing result")
	passedDetail, err := app.CompleteTestrun(ctx, passingRun.Key, false)
	mustNoError(t, err, "complete passing run")
	if passedDetail.Item.Status != core.TestrunPassed {
		t.Fatalf("passing status = %q, want passed", passedDetail.Item.Status)
	}

	// Forced abort overrides result derivation.
	abortedRun, err := app.CreateTestrun(ctx, core.CreateTestrunInput{
		Title:     "Aborted run",
		SprintKey: ptr(sprint.Key),
	})
	mustNoError(t, err, "create aborted testrun")
	if abortedRun.Key != "TESTRUN-003" {
		t.Fatalf("aborted run key = %q, want TESTRUN-003", abortedRun.Key)
	}
	_, err = app.RecordTestrunResult(ctx, core.RecordTestrunResultInput{
		RunKey:  abortedRun.Key,
		CaseKey: "TESTCASE-001",
		Status:  core.TestResultPass,
	})
	mustNoError(t, err, "record result before abort")
	abortedDetail, err := app.CompleteTestrun(ctx, abortedRun.Key, true)
	mustNoError(t, err, "complete aborted run")
	if abortedDetail.Item.Status != core.TestrunAborted {
		t.Fatalf("aborted status = %q, want aborted", abortedDetail.Item.Status)
	}

	// A completed run with no results cannot pass.
	emptyRun, err := app.CreateTestrun(ctx, core.CreateTestrunInput{Title: "Empty run"})
	mustNoError(t, err, "create empty testrun")
	emptyDetail, err := app.CompleteTestrun(ctx, emptyRun.Key, false)
	mustNoError(t, err, "complete empty run")
	if emptyDetail.Item.Status != core.TestrunFailed {
		t.Fatalf("empty run status = %q, want failed", emptyDetail.Item.Status)
	}

	// Filters.
	release := "v0.3.0"
	byRelease, err := app.ListTestruns(ctx, core.TestrunFilter{Release: &release})
	mustNoError(t, err, "list by release")
	if byRelease.Total != 2 {
		t.Fatalf("runs for release = %d, want 2", byRelease.Total)
	}
	bySuite, err := app.ListTestruns(ctx, core.TestrunFilter{SuiteOID: ptr(suite.ID)})
	mustNoError(t, err, "list by suite")
	if bySuite.Total != 2 {
		t.Fatalf("runs for suite = %d, want 2", bySuite.Total)
	}
	bySprint, err := app.ListTestruns(ctx, core.TestrunFilter{SprintOID: ptr(sprint.ID)})
	mustNoError(t, err, "list by sprint")
	if bySprint.Total != 2 {
		t.Fatalf("runs for sprint = %d, want 2", bySprint.Total)
	}
	failed := core.TestrunFailed
	byStatus, err := app.ListTestruns(ctx, core.TestrunFilter{Status: &failed})
	mustNoError(t, err, "list by status")
	if byStatus.Total != 2 {
		t.Fatalf("failed runs = %d, want 2", byStatus.Total)
	}
	if _, err := app.ListTestruns(ctx, core.TestrunFilter{Status: ptr(core.TestrunStatus("bogus"))}); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("invalid status filter error = %v, want ErrInvalidInput", err)
	}

	activities, err := app.Log(ctx, nil, 100)
	mustNoError(t, err, "log")
	mustFindAction(t, activities, "result")
	mustFindAction(t, activities, "complete")
}

func TestTestcaseListFilters(t *testing.T) {
	ctx := context.Background()
	store := newStore(t)
	app := newApp(t, store, "alice")

	p1, err := app.CreateProject(ctx, core.CreateProjectInput{Slug: "p1", Title: "P1"})
	mustNoError(t, err, "create p1")
	p2, err := app.CreateProject(ctx, core.CreateProjectInput{Slug: "p2", Title: "P2"})
	mustNoError(t, err, "create p2")

	for _, input := range []core.CreateTestcaseInput{
		{ProjectRef: ptr("p1"), Title: "Manual 1", Mode: core.TestcaseManual},
		{ProjectRef: ptr("p1"), Title: "Manual 2", Mode: core.TestcaseManual},
		{ProjectRef: ptr("p1"), Title: "Manual 3", Mode: core.TestcaseManual},
		{ProjectRef: ptr("p1"), Title: "Automated 1", Mode: core.TestcaseAutomated},
		{ProjectRef: ptr("p2"), Title: "Manual P2", Mode: core.TestcaseManual},
	} {
		if _, err := app.CreateTestcase(ctx, input); err != nil {
			t.Fatalf("create testcase %q: %v", input.Title, err)
		}
	}

	page, err := app.ListTestcases(ctx, core.ListFilter{ProjectID: &p1.ID})
	mustNoError(t, err, "list p1 testcases")
	if page.Total != 4 || len(page.Items) != 4 {
		t.Fatalf("p1 testcases = %+v, want Total=4", page)
	}

	manual := core.TestcaseManual
	page, err = app.ListTestcases(ctx, core.ListFilter{ProjectID: &p1.ID, Mode: &manual, Limit: 1})
	mustNoError(t, err, "list p1 manual testcases with limit")
	if page.Total != 3 || len(page.Items) != 1 || page.Limit != 1 {
		t.Fatalf("manual p1 page = %+v, want Total=3 len=1 Limit=1", page)
	}

	page, err = app.ListTestcases(ctx, core.ListFilter{ProjectID: &p2.ID})
	mustNoError(t, err, "list p2 testcases")
	if page.Total != 1 || page.Items[0].Key != "TESTCASE-005" {
		t.Fatalf("p2 testcases = %+v, want TESTCASE-005", page)
	}

	automated := core.TestcaseAutomated
	page, err = app.ListTestcases(ctx, core.ListFilter{ProjectID: &p2.ID, Mode: &automated})
	mustNoError(t, err, "list p2 automated testcases")
	if page.Total != 0 {
		t.Fatalf("p2 automated total = %d, want 0", page.Total)
	}

	invalid := core.TestcaseMode("bogus")
	if _, err := app.ListTestcases(ctx, core.ListFilter{Mode: &invalid}); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("invalid mode error = %v, want ErrInvalidInput", err)
	}
}

func TestUnifiedTestcaseUpdate(t *testing.T) {
	ctx := context.Background()
	store := newStore(t)
	app := newApp(t, store, "alice")

	project := mustCreateProject(t, app)
	caseDetail, err := app.CreateTestcase(ctx, core.CreateTestcaseInput{
		ProjectRef: ptr(project.Key),
		Title:      "Login case",
		Mode:       core.TestcaseManual,
		Body:       ptr("v1"),
	})
	mustNoError(t, err, "create testcase")

	updated, err := app.UpdateTestcase(ctx, core.UpdateTestcaseInput{
		Key:             caseDetail.Item.Key,
		Title:           ptr("Login case v2"),
		Status:          ptr("approved"),
		Mode:            ptr(core.TestcaseAutomated),
		Body:            ptr("v2"),
		ExpectedVersion: ptr(1),
	})
	mustNoError(t, err, "update testcase via unified flow")
	if updated.Item.Version != 2 || updated.Item.Mode != core.TestcaseAutomated || updated.Item.Title != "Login case v2" {
		t.Fatalf("updated testcase = %+v", updated.Item)
	}
	if updated.Content == nil || updated.Content.Version != 2 || updated.Content.Body != "v2" {
		t.Fatalf("updated testcase content = %+v", updated.Content)
	}

	detail, err := app.UpdateObject(ctx, core.UpdateObjectInput{
		Key:             caseDetail.Item.Key,
		Title:           ptr("Login case v3"),
		Mode:            ptr(core.TestcaseManual),
		Assignee:        ptr("bob"),
		Metadata:        ptr(`{"owner":"qa"}`),
		ExpectedVersion: ptr(2),
	})
	mustNoError(t, err, "update testcase via UpdateObject")
	if detail.Item.Version != 3 || detail.Item.Assignee == nil || *detail.Item.Assignee != "bob" {
		t.Fatalf("UpdateObject testcase detail = %+v", detail.Item)
	}
	got, err := app.GetTestcase(ctx, caseDetail.Item.Key)
	mustNoError(t, err, "get testcase after update")
	if got.Item.Mode != core.TestcaseManual || got.Item.Metadata == nil || *got.Item.Metadata != `{"owner":"qa"}` {
		t.Fatalf("testcase after UpdateObject = %+v", got.Item)
	}

	key := caseDetail.Item.Key
	activities, err := app.Log(ctx, &key, 100)
	mustNoError(t, err, "testcase log")
	modeChanges := 0
	for _, activity := range activities {
		if activity.Action == "update" && activity.Field != nil && *activity.Field == "mode" {
			modeChanges++
			if activity.OldVal == nil || activity.NewVal == nil {
				t.Fatalf("mode activity without old/new: %+v", activity)
			}
		}
	}
	if modeChanges != 2 {
		t.Fatalf("mode update activities = %d, want 2", modeChanges)
	}

	if _, err := app.UpdateObject(ctx, core.UpdateObjectInput{
		Key:  caseDetail.Item.Key,
		Mode: ptr(core.TestcaseMode("bogus")),
	}); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("invalid unified mode error = %v, want ErrInvalidInput", err)
	}

	issue, err := app.CreateIssue(ctx, core.CreateIssueInput{
		ProjectRef: project.Key,
		IssueType:  core.IssueBug,
		Title:      "Not a testcase",
	})
	mustNoError(t, err, "create issue")
	if _, err := app.UpdateObject(ctx, core.UpdateObjectInput{
		Key:  issue.Item.Key,
		Mode: ptr(core.TestcaseManual),
	}); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("mode on issue error = %v, want ErrInvalidInput", err)
	}
	if _, err := app.UpdateTestcase(ctx, core.UpdateTestcaseInput{
		Key:   issue.Item.Key,
		Title: ptr("Wrong type"),
	}); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("UpdateTestcase on issue error = %v, want ErrNotFound", err)
	}
}
