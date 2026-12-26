package core_test

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/wearemobi/shipyard/internal/core"
)

func TestBuildReportSummaryFlowMetricsAndQA(t *testing.T) {
	ctx := context.Background()
	store := newStore(t)
	app := newApp(t, store, "alice")

	project := mustCreateProject(t, app)

	sprintDetail, err := app.CreateSprint(ctx, core.CreateSprintInput{
		Title:   "Sprint 1",
		Goal:    "Ship reports",
		Release: ptr("v0.3.0"),
	})
	mustNoError(t, err, "create sprint")

	issueDone, err := app.CreateIssue(ctx, core.CreateIssueInput{
		ProjectRef: project.Slug,
		IssueType:  core.IssueFeature,
		Title:      "Done issue",
		SprintKey:  ptr(sprintDetail.Item.Key),
	})
	mustNoError(t, err, "create done issue")

	_, err = app.UpdateObject(ctx, core.UpdateObjectInput{Key: issueDone.Item.Key, Status: ptr("open")})
	mustNoError(t, err, "move issue to open")
	_, err = app.UpdateObject(ctx, core.UpdateObjectInput{Key: issueDone.Item.Key, Status: ptr("in_progress")})
	mustNoError(t, err, "move issue to in_progress")
	_, err = app.UpdateObject(ctx, core.UpdateObjectInput{Key: issueDone.Item.Key, Status: ptr("done")})
	mustNoError(t, err, "move issue to done")

	issueWIP, err := app.CreateIssue(ctx, core.CreateIssueInput{
		ProjectRef: project.Slug,
		IssueType:  core.IssueBug,
		Title:      "WIP issue",
		SprintKey:  ptr(sprintDetail.Item.Key),
	})
	mustNoError(t, err, "create wip issue")
	_, err = app.UpdateObject(ctx, core.UpdateObjectInput{Key: issueWIP.Item.Key, Status: ptr("open")})
	mustNoError(t, err, "move wip issue to open")
	_, err = app.UpdateObject(ctx, core.UpdateObjectInput{Key: issueWIP.Item.Key, Status: ptr("in_progress")})
	mustNoError(t, err, "move wip issue to in_progress")

	taskDone, err := app.CreateTask(ctx, core.CreateTaskInput{
		ProjectRef: ptr(project.Key),
		SprintKey:  ptr(sprintDetail.Item.Key),
		TaskType:   core.TaskBuild,
		Title:      "Done task",
	})
	mustNoError(t, err, "create done task")
	_, err = app.UpdateObject(ctx, core.UpdateObjectInput{Key: taskDone.Item.Key, Status: ptr("in_progress")})
	mustNoError(t, err, "move task to in_progress")
	_, err = app.UpdateObject(ctx, core.UpdateObjectInput{Key: taskDone.Item.Key, Status: ptr("done")})
	mustNoError(t, err, "move task to done")

	// QA: one suite/case/run with mixed results.
	suite, err := app.CreateTestsuite(ctx, core.CreateTestsuiteInput{ProjectRef: ptr(project.Key), Title: "Suite"})
	mustNoError(t, err, "create testsuite")
	tc1, err := app.CreateTestcase(ctx, core.CreateTestcaseInput{ProjectRef: ptr(project.Key), Title: "Case 1"})
	mustNoError(t, err, "create testcase 1")
	tc2, err := app.CreateTestcase(ctx, core.CreateTestcaseInput{ProjectRef: ptr(project.Key), Title: "Case 2"})
	mustNoError(t, err, "create testcase 2")
	tc3, err := app.CreateTestcase(ctx, core.CreateTestcaseInput{ProjectRef: ptr(project.Key), Title: "Case 3"})
	mustNoError(t, err, "create testcase 3")
	mustNoError(t, app.AddTestcaseToSuite(ctx, suite.Item.Key, tc1.Item.Key), "add case 1")
	mustNoError(t, app.AddTestcaseToSuite(ctx, suite.Item.Key, tc2.Item.Key), "add case 2")
	mustNoError(t, app.AddTestcaseToSuite(ctx, suite.Item.Key, tc3.Item.Key), "add case 3")

	run, err := app.CreateTestrun(ctx, core.CreateTestrunInput{
		Title:     "Sprint 1 QA",
		SuiteKey:  ptr(suite.Item.Key),
		SprintKey: ptr(sprintDetail.Item.Key),
		Release:   ptr("v0.3.0"),
	})
	mustNoError(t, err, "create testrun")
	_, err = app.RecordTestrunResult(ctx, core.RecordTestrunResultInput{RunKey: run.Key, CaseKey: tc1.Item.Key, Status: core.TestResultPass})
	mustNoError(t, err, "record pass")
	_, err = app.RecordTestrunResult(ctx, core.RecordTestrunResultInput{RunKey: run.Key, CaseKey: tc2.Item.Key, Status: core.TestResultFail})
	mustNoError(t, err, "record fail")
	_, err = app.RecordTestrunResult(ctx, core.RecordTestrunResultInput{RunKey: run.Key, CaseKey: tc3.Item.Key, Status: core.TestResultSkip})
	mustNoError(t, err, "record skip")
	_, err = app.CompleteTestrun(ctx, run.Key, false)
	mustNoError(t, err, "complete testrun")

	report, err := app.BuildReport(ctx, core.ReportInput{SprintKey: sprintDetail.Item.Key, ProjectRef: project.Key})
	mustNoError(t, err, "build report")

	if report.Sprint == nil || report.Sprint.Key != sprintDetail.Item.Key {
		t.Fatalf("expected sprint %s, got %+v", sprintDetail.Item.Key, report.Sprint)
	}
	if report.Project == nil || report.Project.Key != project.Key {
		t.Fatalf("expected project %s, got %+v", project.Key, report.Project)
	}
	if report.GeneratedAt == "" {
		t.Fatalf("expected generated_at")
	}
	if _, err := time.Parse(time.RFC3339Nano, report.GeneratedAt); err != nil {
		t.Fatalf("generated_at not RFC3339Nano: %v", err)
	}

	// Summary: 3 scoped objects (2 issues + 1 task) linked to sprint+project.
	if report.Summary.Total != 3 {
		t.Fatalf("expected total 3, got %d", report.Summary.Total)
	}
	if report.Summary.ByType["issue"] != 2 {
		t.Fatalf("expected 2 issues, got %+v", report.Summary.ByType)
	}
	if report.Summary.ByType["task"] != 1 {
		t.Fatalf("expected 1 task, got %+v", report.Summary.ByType)
	}
	if report.Summary.ByStatus["done"] != 2 {
		t.Fatalf("expected 2 done, got %+v", report.Summary.ByStatus)
	}
	if report.Summary.ByStatus["in_progress"] != 1 {
		t.Fatalf("expected 1 in_progress, got %+v", report.Summary.ByStatus)
	}
	if report.Summary.TerminalCount != 2 {
		t.Fatalf("expected terminal count 2, got %d", report.Summary.TerminalCount)
	}
	wantPct := (2.0 * 100.0) / 3.0
	if math.Abs(report.Summary.TerminalPct-wantPct) > 0.0001 {
		t.Fatalf("expected terminal pct %.4f, got %.4f", wantPct, report.Summary.TerminalPct)
	}

	// Flow metrics (exact, computed from actual stored timestamps).
	wantLead, wantCycle := expectedFlowMetrics(t, ctx, app, []string{issueDone.Item.Key, taskDone.Item.Key})
	if report.FlowMetrics.AvgLeadTimeHours == nil || math.Abs(*report.FlowMetrics.AvgLeadTimeHours-wantLead) > 0.000001 {
		t.Fatalf("expected avg lead %.6f, got %+v", wantLead, report.FlowMetrics.AvgLeadTimeHours)
	}
	if report.FlowMetrics.AvgCycleTimeHours == nil || math.Abs(*report.FlowMetrics.AvgCycleTimeHours-wantCycle) > 0.000001 {
		t.Fatalf("expected avg cycle %.6f, got %+v", wantCycle, report.FlowMetrics.AvgCycleTimeHours)
	}

	// QA.
	if report.QA.Totals.Runs != 1 || report.QA.Totals.Passed != 1 || report.QA.Totals.Failed != 1 || report.QA.Totals.Skipped != 1 {
		t.Fatalf("unexpected QA totals: %+v", report.QA.Totals)
	}
	if len(report.QA.Runs) != 1 {
		t.Fatalf("expected 1 QA run, got %d", len(report.QA.Runs))
	}
	if report.QA.Runs[0].Item.Key != run.Key {
		t.Fatalf("expected QA run %s, got %s", run.Key, report.QA.Runs[0].Item.Key)
	}
	if len(report.QA.Runs[0].Results) != 3 {
		t.Fatalf("expected 3 QA results, got %d", len(report.QA.Runs[0].Results))
	}

	// Recent activity should be scoped and capped.
	if len(report.RecentActivity) == 0 {
		t.Fatalf("expected recent activity")
	}
	if len(report.RecentActivity) > 20 {
		t.Fatalf("expected at most 20 recent activities, got %d", len(report.RecentActivity))
	}
}

func expectedFlowMetrics(t *testing.T, ctx context.Context, app *core.App, keys []string) (float64, float64) {
	t.Helper()

	var leadTotal, cycleTotal float64
	var leadCount, cycleCount int
	for _, key := range keys {
		// Use Log to get activity; Log returns newest-first.
		activities, err := app.Log(ctx, &key, 1000)
		mustNoError(t, err, "log for "+key)

		// Find done (latest chronological) and in_progress (earliest chronological).
		var doneAt, inProgressAt time.Time
		var hasDone, hasInProgress bool
		for _, a := range activities {
			if a.Field == nil || a.NewVal == nil || *a.Field != "status" {
				continue
			}
			ts, err := time.Parse(time.RFC3339Nano, a.CreatedAt)
			if err != nil {
				ts, err = time.Parse(time.RFC3339, a.CreatedAt)
			}
			mustNoError(t, err, "parse activity time")
			switch *a.NewVal {
			case "done":
				if !hasDone || ts.After(doneAt) {
					doneAt = ts
					hasDone = true
				}
			case "in_progress":
				if !hasInProgress || ts.Before(inProgressAt) {
					inProgressAt = ts
					hasInProgress = true
				}
			}
		}
		if !hasDone {
			continue
		}

		// CreatedAt: get from object detail via List/Log? Easier: Search/Expand not needed.
		// We can use app.Log doesn't give created_at; use app.GetTask/GetIssue by key type.
		createdAt := objectCreatedAt(t, ctx, app, key)
		lead := doneAt.Sub(createdAt).Hours()
		if lead < 0 {
			lead = 0
		}
		leadTotal += lead
		leadCount++
		if hasInProgress {
			cycle := doneAt.Sub(inProgressAt).Hours()
			if cycle < 0 {
				cycle = 0
			}
			cycleTotal += cycle
			cycleCount++
		}
	}

	if leadCount == 0 {
		t.Fatalf("expected completed items for lead time")
	}
	leadAvg := leadTotal / float64(leadCount)
	cycleAvg := 0.0
	if cycleCount > 0 {
		cycleAvg = cycleTotal / float64(cycleCount)
	}
	return leadAvg, cycleAvg
}

func objectCreatedAt(t *testing.T, ctx context.Context, app *core.App, key string) time.Time {
	t.Helper()
	// Try task then issue.
	if task, err := app.GetTask(ctx, key, nil); err == nil {
		ts, perr := time.Parse(time.RFC3339Nano, task.Item.CreatedAt)
		if perr != nil {
			ts, perr = time.Parse(time.RFC3339, task.Item.CreatedAt)
		}
		mustNoError(t, perr, "parse task created_at")
		return ts
	}
	issue, err := app.GetIssue(ctx, key, nil)
	mustNoError(t, err, "get issue "+key)
	ts, perr := time.Parse(time.RFC3339Nano, issue.Item.CreatedAt)
	if perr != nil {
		ts, perr = time.Parse(time.RFC3339, issue.Item.CreatedAt)
	}
	mustNoError(t, perr, "parse issue created_at")
	return ts
}

func TestBuildReportRequiresScope(t *testing.T) {
	ctx := context.Background()
	store := newStore(t)
	app := newApp(t, store, "alice")

	_, err := app.BuildReport(ctx, core.ReportInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
	if !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestBuildReportRecentActivityDeterministicTieBreak(t *testing.T) {
	ctx := context.Background()
	store := newStore(t)
	app := newApp(t, store, "alice")
	project := mustCreateProject(t, app)

	const tieTimestamp = "2099-01-01T00:00:00Z"
	projectOID := project.ID
	err := store.Write(ctx, func(tx core.Transaction) error {
		for _, id := range []string{"act-a", "act-c", "act-b"} {
			if err := tx.InsertActivity(ctx, core.Activity{
				ID:        id,
				OID:       &projectOID,
				Actor:     "alice",
				Action:    "update",
				Field:     ptr("status"),
				NewVal:    ptr("active"),
				CreatedAt: tieTimestamp,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	mustNoError(t, err, "seed tie activities")

	report, err := app.BuildReport(ctx, core.ReportInput{ProjectRef: project.Slug})
	mustNoError(t, err, "build report")
	if len(report.RecentActivity) < 3 {
		t.Fatalf("recent activity = %+v, want at least 3 entries", report.RecentActivity)
	}
	want := []string{"act-b", "act-c", "act-a"}
	for i, id := range want {
		if report.RecentActivity[i].ID != id {
			t.Fatalf("recent activity[%d].ID = %q, want %q", i, report.RecentActivity[i].ID, id)
		}
	}
}
