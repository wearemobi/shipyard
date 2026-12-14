package core

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

// ReportInput defines the scope for BuildReport.
// At least one of SprintKey or ProjectRef must be provided.
type ReportInput struct {
	SprintKey  string
	ProjectRef string
}

// ReportSummary aggregates object counts for the report scope.
type ReportSummary struct {
	Total          int            `json:"total"`
	ByType         map[string]int `json:"by_type"`
	ByStatus       map[string]int `json:"by_status"`
	TerminalPct    float64        `json:"terminal_pct"`
	TerminalCount  int            `json:"terminal_count"`
	NonTerminal    int            `json:"non_terminal_count"`
}

// FlowMetrics captures lead/cycle time averages in hours.
// Nil values mean there were no completed items to measure.
type FlowMetrics struct {
	AvgLeadTimeHours  *float64 `json:"avg_lead_time_hours,omitempty"`
	AvgCycleTimeHours *float64 `json:"avg_cycle_time_hours,omitempty"`
}

// QATotals aggregates testrun outcomes across the report scope.
type QATotals struct {
	Runs    int `json:"runs"`
	Passed  int `json:"passed"`
	Failed  int `json:"failed"`
	Skipped int `json:"skipped"`
}

// ReportQA groups testruns and their aggregated totals.
type ReportQA struct {
	Runs   []TestrunDetail `json:"runs"`
	Totals QATotals        `json:"totals"`
}

// Report is the self-contained snapshot returned by BuildReport.
type Report struct {
	GeneratedAt    string              `json:"generated_at"`
	Sprint         *Sprint             `json:"sprint,omitempty"`
	Project        *Project            `json:"project,omitempty"`
	Summary        ReportSummary       `json:"summary"`
	FlowMetrics    FlowMetrics         `json:"flow_metrics"`
	Columns        []BoardColumn       `json:"columns"`
	BlockedBy      map[string][]string `json:"blocked_by,omitempty"`
	QA             ReportQA            `json:"qa"`
	RecentActivity []Activity          `json:"recent_activity"`
}

// BuildReport aggregates a self-contained sprint/project report from SQLite.
// It requires at least one scope selector (sprint or project).
func (a *App) BuildReport(ctx context.Context, input ReportInput) (*Report, error) {
	sprintKey := strings.TrimSpace(input.SprintKey)
	projectRef := strings.TrimSpace(input.ProjectRef)
	if sprintKey == "" && projectRef == "" {
		return nil, fmt.Errorf("build report: at least one of --sprint or --project is required: %w", ErrInvalidInput)
	}

	report := &Report{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Summary: ReportSummary{
			ByType:   map[string]int{},
			ByStatus: map[string]int{},
		},
		QA: ReportQA{Runs: []TestrunDetail{}},
	}

	filter := ListFilter{Limit: 500}
	if projectRef != "" {
		project, err := a.store.GetProjectByKeyOrSlug(ctx, projectRef)
		if err != nil {
			return nil, fmt.Errorf("build report: resolve project %q: %w", projectRef, err)
		}
		report.Project = project
		filter.ProjectID = &project.ID
	}
	if sprintKey != "" {
		sprint, err := a.store.GetSprintByKey(ctx, sprintKey)
		if err != nil {
			return nil, fmt.Errorf("build report: resolve sprint %q: %w", sprintKey, err)
		}
		report.Sprint = sprint
		filter.SprintID = &sprint.ID
	}

	board, err := a.Board(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("build report: %w", err)
	}
	report.Columns = board.Cols
	report.BlockedBy = board.BlockedBy

	objects := flattenBoardObjects(board.Cols)
	report.Summary = buildReportSummary(objects)
	report.FlowMetrics, err = a.buildFlowMetrics(ctx, objects)
	if err != nil {
		return nil, err
	}

	report.QA, err = a.buildReportQA(ctx, report.Sprint, report.Project)
	if err != nil {
		return nil, err
	}

	report.RecentActivity, err = a.buildRecentActivity(ctx, report.Sprint, report.Project, objects)
	if err != nil {
		return nil, err
	}

	return report, nil
}

func flattenBoardObjects(cols []BoardColumn) []Object {
	total := 0
	for _, col := range cols {
		total += len(col.Items)
	}
	objects := make([]Object, 0, total)
	for _, col := range cols {
		objects = append(objects, col.Items...)
	}
	return objects
}

func buildReportSummary(objects []Object) ReportSummary {
	summary := ReportSummary{
		Total:    len(objects),
		ByType:   map[string]int{},
		ByStatus: map[string]int{},
	}
	for _, object := range objects {
		summary.ByType[string(object.Type)]++
		summary.ByStatus[object.Status]++
		if object.Status == "done" || object.Status == "closed" {
			summary.TerminalCount++
		}
	}
	summary.NonTerminal = summary.Total - summary.TerminalCount
	if summary.Total > 0 {
		summary.TerminalPct = (float64(summary.TerminalCount) * 100) / float64(summary.Total)
	}
	return summary
}

func (a *App) buildFlowMetrics(ctx context.Context, objects []Object) (FlowMetrics, error) {
	metrics := FlowMetrics{}
	var leadTotalHours float64
	var cycleTotalHours float64
	var leadCount int
	var cycleCount int

	for _, object := range objects {
		if object.Status != "done" {
			continue
		}

		activities, err := a.store.ListActivity(ctx, &object.ID, 1000)
		if err != nil {
			return FlowMetrics{}, fmt.Errorf("build report: list activity for %q: %w", object.Key, err)
		}

		doneAt, hasDone := findStatusTransitionAt(activities, "done", true)
		if !hasDone {
			continue
		}

		createdAt, err := parseReportTime(object.CreatedAt)
		if err != nil {
			return FlowMetrics{}, fmt.Errorf("build report: parse created_at for %q: %w", object.Key, err)
		}
		leadHours := doneAt.Sub(createdAt).Hours()
		if leadHours < 0 {
			leadHours = 0
		}
		leadTotalHours += leadHours
		leadCount++

		inProgressAt, hasInProgress := findStatusTransitionAt(activities, "in_progress", false)
		if !hasInProgress {
			continue
		}
		cycleHours := doneAt.Sub(inProgressAt).Hours()
		if cycleHours < 0 {
			cycleHours = 0
		}
		cycleTotalHours += cycleHours
		cycleCount++
	}

	if leadCount > 0 {
		avg := leadTotalHours / float64(leadCount)
		metrics.AvgLeadTimeHours = &avg
	}
	if cycleCount > 0 {
		avg := cycleTotalHours / float64(cycleCount)
		metrics.AvgCycleTimeHours = &avg
	}
	return metrics, nil
}

// findStatusTransitionAt returns the timestamp of a status transition to target.
// Activities are returned newest-first by the store. When wantLatestChronological
// is true it returns the latest chronological match; otherwise it returns the
// earliest chronological match (used for the first transition to in_progress).
func findStatusTransitionAt(activities []Activity, target string, wantLatestChronological bool) (time.Time, bool) {
	var (
		found bool
		best  time.Time
	)

	for _, activity := range activities {
		if activity.Field == nil || activity.NewVal == nil {
			continue
		}
		if *activity.Field != "status" || *activity.NewVal != target {
			continue
		}
		ts, err := parseReportTime(activity.CreatedAt)
		if err != nil {
			continue
		}
		if !found {
			best = ts
			found = true
			continue
		}
		if wantLatestChronological {
			if ts.After(best) {
				best = ts
			}
		} else {
			if ts.Before(best) {
				best = ts
			}
		}
	}
	return best, found
}

func parseReportTime(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, fmt.Errorf("empty timestamp")
	}
	if ts, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return ts, nil
	}
	ts, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse time %q: %w", value, err)
	}
	return ts, nil
}

func (a *App) buildReportQA(ctx context.Context, sprint *Sprint, project *Project) (ReportQA, error) {
	qa := ReportQA{Runs: []TestrunDetail{}}

	seenRuns := make(map[string]struct{})
	var runs []Testrun

	appendRuns := func(page Page[Testrun]) {
		for _, run := range page.Items {
			if _, ok := seenRuns[run.ID]; ok {
				continue
			}
			seenRuns[run.ID] = struct{}{}
			runs = append(runs, run)
		}
	}

	// Prefer sprint association; also include release-scoped runs when a release
	// is known (sprint release or project context has no release field).
	if sprint != nil {
		page, err := a.store.ListTestruns(ctx, TestrunFilter{SprintOID: &sprint.ID})
		if err != nil {
			return ReportQA{}, fmt.Errorf("build report: list testruns for sprint %q: %w", sprint.Key, err)
		}
		appendRuns(page)

		if sprint.Release != nil && strings.TrimSpace(*sprint.Release) != "" {
			release := strings.TrimSpace(*sprint.Release)
			page, err := a.store.ListTestruns(ctx, TestrunFilter{Release: &release})
			if err != nil {
				return ReportQA{}, fmt.Errorf("build report: list testruns for release %q: %w", release, err)
			}
			appendRuns(page)
		}
	}

	// When only project is provided (no sprint), there is no project-level
	// release field in the model; report QA runs cannot be inferred safely, so
	// we return an empty QA section rather than leaking unrelated runs.
	_ = project

	sort.Slice(runs, func(i, j int) bool {
		if runs[i].CreatedAt == runs[j].CreatedAt {
			return runs[i].Key > runs[j].Key
		}
		return runs[i].CreatedAt > runs[j].CreatedAt
	})

	for _, run := range runs {
		results, err := a.store.ListTestrunResults(ctx, run.ID)
		if err != nil {
			return ReportQA{}, fmt.Errorf("build report: list results for testrun %q: %w", run.Key, err)
		}
		if results == nil {
			results = []TestrunResult{}
		}
		qa.Runs = append(qa.Runs, TestrunDetail{Item: run, Results: results})
		qa.Totals.Runs++
		for _, result := range results {
			switch result.Status {
			case TestResultPass:
				qa.Totals.Passed++
			case TestResultFail:
				qa.Totals.Failed++
			case TestResultSkip:
				qa.Totals.Skipped++
			}
		}
	}

	return qa, nil
}

func (a *App) buildRecentActivity(ctx context.Context, sprint *Sprint, project *Project, objects []Object) ([]Activity, error) {
	seenObjectIDs := make(map[string]struct{}, len(objects)+2)
	objectIDs := make([]string, 0, len(objects)+2)
	addID := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		if _, ok := seenObjectIDs[id]; ok {
			return
		}
		seenObjectIDs[id] = struct{}{}
		objectIDs = append(objectIDs, id)
	}

	if sprint != nil {
		addID(sprint.ID)
	}
	if project != nil {
		addID(project.ID)
	}
	for _, object := range objects {
		addID(object.ID)
	}

	seenActivity := make(map[string]struct{})
	merged := make([]Activity, 0, len(objectIDs))
	for _, id := range objectIDs {
		oid := id
		activities, err := a.store.ListActivity(ctx, &oid, 20)
		if err != nil {
			return nil, fmt.Errorf("build report: list recent activity for %q: %w", id, err)
		}
		for _, activity := range activities {
			if _, ok := seenActivity[activity.ID]; ok {
				continue
			}
			seenActivity[activity.ID] = struct{}{}
			merged = append(merged, activity)
		}
	}

	sort.Slice(merged, func(i, j int) bool {
		if merged[i].CreatedAt == merged[j].CreatedAt {
			return merged[i].ID > merged[j].ID
		}
		return merged[i].CreatedAt > merged[j].CreatedAt
	})
	if len(merged) > 20 {
		merged = merged[:20]
	}
	if merged == nil {
		merged = []Activity{}
	}
	return merged, nil
}
