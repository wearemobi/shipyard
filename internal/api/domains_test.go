package api_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/wearemobi/shipyard/internal/core"
)

func TestServerQADomainFlow(t *testing.T) {
	server := newAPIServer(t, "alice")
	handler := server.Handler()

	project := requireSuccess[core.Detail[core.Project]](
		t,
		doRequest(t, handler, "POST", "/api/v1/projects", map[string]any{"slug": "acme", "title": "Acme"}, nil),
		http.StatusCreated,
	)
	if project.Item.Key != "PROJ-001" {
		t.Fatalf("project key = %q", project.Item.Key)
	}

	defaultCase := requireSuccess[core.Detail[core.Testcase]](
		t,
		doRequest(t, handler, "POST", "/api/v1/testcases", map[string]any{"title": "Default case", "project_ref": "acme"}, nil),
		http.StatusCreated,
	)
	if defaultCase.Item.Key != "TESTCASE-001" || defaultCase.Item.Mode != core.TestcaseManual {
		t.Fatalf("default testcase = %+v", defaultCase.Item)
	}
	automatedCase := requireSuccess[core.Detail[core.Testcase]](
		t,
		doRequest(t, handler, "POST", "/api/v1/testcases", map[string]any{"title": "Automated case", "mode": "automated", "project_ref": "acme"}, nil),
		http.StatusCreated,
	)
	if automatedCase.Item.Key != "TESTCASE-002" || automatedCase.Item.Mode != core.TestcaseAutomated {
		t.Fatalf("automated testcase = %+v", automatedCase.Item)
	}

	manualList := requireSuccess[core.Page[core.Testcase]](
		t,
		doRequest(t, handler, "GET", "/api/v1/testcases?project=acme&mode=manual", nil, nil),
		http.StatusOK,
	)
	if manualList.Total != 1 || manualList.Items[0].Key != "TESTCASE-001" {
		t.Fatalf("manual testcases = %+v", manualList)
	}

	patchedRec := doRequest(t, handler, "PATCH", "/api/v1/testcases/TESTCASE-001", map[string]any{
		"title": "Default case v2", "mode": "automated",
	}, map[string]string{"If-Match": `"1"`})
	patched := requireSuccess[core.Detail[core.Testcase]](t, patchedRec, http.StatusOK)
	if patched.Item.Mode != core.TestcaseAutomated || patched.Item.Title != "Default case v2" || patched.Item.Version != 2 {
		t.Fatalf("patched testcase = %+v", patched.Item)
	}
	if patchedRec.Header().Get("ETag") != `"2"` {
		t.Fatalf("testcase ETag = %q", patchedRec.Header().Get("ETag"))
	}
	requireFailure(
		t,
		doRequest(t, handler, "PATCH", "/api/v1/testcases/TESTCASE-001", map[string]any{"title": "stale"}, map[string]string{"If-Match": `"1"`}),
		http.StatusConflict,
		"CONFLICT",
	)

	suite := requireSuccess[core.Detail[core.Testsuite]](
		t,
		doRequest(t, handler, "POST", "/api/v1/testsuites", map[string]any{"title": "Smoke suite", "project_ref": "acme"}, nil),
		http.StatusCreated,
	)
	if suite.Item.Key != "TESTSUITE-001" {
		t.Fatalf("testsuite key = %q", suite.Item.Key)
	}
	added := requireSuccess[core.TestsuiteDetail](
		t,
		doRequest(t, handler, "POST", "/api/v1/testsuites/TESTSUITE-001/cases", map[string]any{"case_key": "TESTCASE-001"}, nil),
		http.StatusOK,
	)
	if len(added.Cases) != 1 || added.Cases[0].Key != "TESTCASE-001" {
		t.Fatalf("suite after add = %+v", added)
	}
	requireFailure(
		t,
		doRequest(t, handler, "POST", "/api/v1/testsuites/TESTSUITE-001/cases", map[string]any{"case_key": "TESTCASE-001"}, nil),
		http.StatusConflict,
		"CONFLICT",
	)
	requireFailure(
		t,
		doRequest(t, handler, "POST", "/api/v1/testsuites/TESTSUITE-001/cases", map[string]any{"case_key": "TESTCASE-999"}, nil),
		http.StatusNotFound,
		"NOT_FOUND",
	)
	removed := requireSuccess[core.TestsuiteDetail](
		t,
		doRequest(t, handler, "DELETE", "/api/v1/testsuites/TESTSUITE-001/cases/TESTCASE-001", nil, nil),
		http.StatusOK,
	)
	if len(removed.Cases) != 0 {
		t.Fatalf("suite after remove = %+v", removed)
	}
	requireFailure(
		t,
		doRequest(t, handler, "DELETE", "/api/v1/testsuites/TESTSUITE-001/cases/TESTCASE-001", nil, nil),
		http.StatusNotFound,
		"NOT_FOUND",
	)
	patchedSuite := requireSuccess[core.TestsuiteDetail](
		t,
		doRequest(t, handler, "PATCH", "/api/v1/testsuites/TESTSUITE-001", map[string]any{"title": "Smoke suite v2"}, map[string]string{"If-Match": `"1"`}),
		http.StatusOK,
	)
	if patchedSuite.Item.Title != "Smoke suite v2" || patchedSuite.Item.Version != 2 {
		t.Fatalf("patched suite = %+v", patchedSuite.Item)
	}
	suiteList := requireSuccess[core.Page[core.Testsuite]](
		t,
		doRequest(t, handler, "GET", "/api/v1/testsuites?project=acme", nil, nil),
		http.StatusOK,
	)
	if suiteList.Total != 1 {
		t.Fatalf("testsuite list = %+v", suiteList)
	}

	run := requireSuccess[core.Testrun](
		t,
		doRequest(t, handler, "POST", "/api/v1/testruns", map[string]any{
			"title": "Release run", "suite_key": "TESTSUITE-001", "release": "v1", "commit_sha": "abc123",
			"executor": "nami", "notes": "nightly",
		}, nil),
		http.StatusCreated,
	)
	if run.Key != "TESTRUN-001" || run.Status != core.TestrunRunning || run.Executor != "nami" || run.Notes == nil || *run.Notes != "nightly" {
		t.Fatalf("created testrun = %+v", run)
	}
	runs := requireSuccess[core.Page[core.Testrun]](
		t,
		doRequest(t, handler, "GET", "/api/v1/testruns?suite=TESTSUITE-001&release=v1&status=running&limit=10", nil, nil),
		http.StatusOK,
	)
	if runs.Total != 1 || runs.Items[0].Key != "TESTRUN-001" {
		t.Fatalf("testruns list = %+v", runs)
	}
	runDetail := requireSuccess[core.TestrunDetail](
		t,
		doRequest(t, handler, "GET", "/api/v1/testruns/TESTRUN-001", nil, nil),
		http.StatusOK,
	)
	if runDetail.Item.Key != "TESTRUN-001" || len(runDetail.Results) != 0 {
		t.Fatalf("testrun detail = %+v", runDetail)
	}
	result := requireSuccess[core.TestrunResult](
		t,
		doRequest(t, handler, "POST", "/api/v1/testruns/TESTRUN-001/results", map[string]any{
			"case_key": "TESTCASE-001", "status": "pass", "notes": "looks good",
		}, nil),
		http.StatusCreated,
	)
	if result.Status != core.TestResultPass || result.CaseKey != "TESTCASE-001" {
		t.Fatalf("testrun result = %+v", result)
	}
	completed := requireSuccess[core.TestrunDetail](
		t,
		doRequest(t, handler, "POST", "/api/v1/testruns/TESTRUN-001/complete", map[string]any{"aborted": false}, nil),
		http.StatusOK,
	)
	if completed.Item.Status != core.TestrunPassed || len(completed.Results) != 1 {
		t.Fatalf("completed run = %+v", completed)
	}
	requireFailure(
		t,
		doRequest(t, handler, "POST", "/api/v1/testruns/TESTRUN-001/complete", map[string]any{"aborted": false}, nil),
		http.StatusConflict,
		"CONFLICT",
	)
}

func TestServerKnowledgeDomainFlow(t *testing.T) {
	server := newAPIServer(t, "alice")
	handler := server.Handler()

	createProject := func(slug string) {
		requireSuccess[core.Detail[core.Project]](
			t,
			doRequest(t, handler, "POST", "/api/v1/projects", map[string]any{"slug": slug, "title": strings.ToUpper(slug)}, nil),
			http.StatusCreated,
		)
	}
	createProject("p1")
	createProject("p2")

	wiki1 := requireSuccess[core.Detail[core.Wiki]](
		t,
		doRequest(t, handler, "POST", "/api/v1/wiki", map[string]any{
			"slug": "w1", "title": "Wiki 1", "project_ref": "p1", "body": "v1",
		}, nil),
		http.StatusCreated,
	)
	if wiki1.Item.Key != "WIKI-001" || len(wiki1.Links) == 0 {
		t.Fatalf("created wiki = %+v", wiki1)
	}
	requireSuccess[core.Detail[core.Wiki]](
		t,
		doRequest(t, handler, "POST", "/api/v1/wiki", map[string]any{"slug": "w2", "title": "Wiki 2", "project_ref": "p2"}, nil),
		http.StatusCreated,
	)

	wikisP1 := requireSuccess[core.Page[core.Wiki]](
		t,
		doRequest(t, handler, "GET", "/api/v1/wiki?project=p1", nil, nil),
		http.StatusOK,
	)
	if wikisP1.Total != 1 || wikisP1.Items[0].Key != "WIKI-001" {
		t.Fatalf("wiki list p1 = %+v", wikisP1)
	}
	requireSuccess[core.Detail[core.Wiki]](
		t,
		doRequest(t, handler, "GET", "/api/v1/wiki/WIKI-001", nil, nil),
		http.StatusOK,
	)
	patchedWikiRec := doRequest(t, handler, "PATCH", "/api/v1/wiki/WIKI-001", map[string]any{"title": "Wiki 1 v2", "body": "v2"}, map[string]string{"If-Match": `"1"`})
	patchedWiki := requireSuccess[core.Detail[core.Wiki]](t, patchedWikiRec, http.StatusOK)
	if patchedWiki.Item.Title != "Wiki 1 v2" || patchedWiki.Content == nil || patchedWiki.Content.Body != "v2" {
		t.Fatalf("patched wiki = %+v content=%+v", patchedWiki.Item, patchedWiki.Content)
	}
	if patchedWikiRec.Header().Get("ETag") != `"2"` {
		t.Fatalf("wiki ETag = %q", patchedWikiRec.Header().Get("ETag"))
	}

	skill := requireSuccess[core.Detail[core.Skill]](
		t,
		doRequest(t, handler, "POST", "/api/v1/skills", map[string]any{"slug": "s1", "title": "Skill 1", "project_ref": "p1"}, nil),
		http.StatusCreated,
	)
	if skill.Item.Key != "SKILL-001" {
		t.Fatalf("skill = %+v", skill.Item)
	}
	skillsP1 := requireSuccess[core.Page[core.Skill]](
		t,
		doRequest(t, handler, "GET", "/api/v1/skills?project=p1", nil, nil),
		http.StatusOK,
	)
	if skillsP1.Total != 1 {
		t.Fatalf("skills list = %+v", skillsP1)
	}

	profile := requireSuccess[core.ProfileDetail](
		t,
		doRequest(t, handler, "POST", "/api/v1/profiles", map[string]any{
			"slug": "pr1", "title": "Profile 1", "role": "builder", "project_ref": "p1", "body": "instructions",
		}, nil),
		http.StatusCreated,
	)
	if profile.Item.Key != "PROFILE-001" || profile.Item.Role == nil || *profile.Item.Role != "builder" {
		t.Fatalf("profile = %+v", profile.Item)
	}
	withSkill := requireSuccess[core.ProfileDetail](
		t,
		doRequest(t, handler, "POST", "/api/v1/profiles/PROFILE-001/skills", map[string]any{"skill_ref": "SKILL-001"}, nil),
		http.StatusOK,
	)
	if len(withSkill.Skills) != 1 || withSkill.Skills[0].Key != "SKILL-001" {
		t.Fatalf("profile with skill = %+v", withSkill)
	}
	withoutSkill := requireSuccess[core.ProfileDetail](
		t,
		doRequest(t, handler, "DELETE", "/api/v1/profiles/PROFILE-001/skills/SKILL-001", nil, nil),
		http.StatusOK,
	)
	if len(withoutSkill.Skills) != 0 {
		t.Fatalf("profile after skill removal = %+v", withoutSkill)
	}
	bundle := requireSuccess[map[string]string](
		t,
		doRequest(t, handler, "GET", "/api/v1/profiles/PROFILE-001/bundle", nil, nil),
		http.StatusOK,
	)
	if bundle["profile_key"] != "PROFILE-001" || !strings.Contains(bundle["bundle"], "Profile 1") {
		t.Fatalf("bundle = %+v", bundle)
	}
	clearedProfile := requireSuccess[core.ProfileDetail](
		t,
		doRequest(t, handler, "PATCH", "/api/v1/profiles/PROFILE-001", map[string]any{"role": nil}, nil),
		http.StatusOK,
	)
	if clearedProfile.Item.Role != nil {
		t.Fatalf("cleared profile role = %+v", clearedProfile.Item)
	}

	memory1 := requireSuccess[core.Detail[core.Memory]](
		t,
		doRequest(t, handler, "POST", "/api/v1/memories", map[string]any{
			"title": "Memory 1", "scope": "team", "project_ref": "p1", "body": "use sqlite",
		}, nil),
		http.StatusCreated,
	)
	if memory1.Item.Key != "MEMORY-001" || memory1.Item.Scope != "team" {
		t.Fatalf("memory = %+v", memory1.Item)
	}
	requireSuccess[core.Detail[core.Memory]](
		t,
		doRequest(t, handler, "POST", "/api/v1/memories", map[string]any{"title": "Memory 2", "project_ref": "p2"}, nil),
		http.StatusCreated,
	)
	memories := requireSuccess[core.Page[core.Memory]](
		t,
		doRequest(t, handler, "GET", "/api/v1/memories?project=p1&scope=team", nil, nil),
		http.StatusOK,
	)
	if memories.Total != 1 || memories.Items[0].Key != "MEMORY-001" {
		t.Fatalf("memories list = %+v", memories)
	}
	patchedMemory := requireSuccess[core.Detail[core.Memory]](
		t,
		doRequest(t, handler, "PATCH", "/api/v1/memories/MEMORY-001", map[string]any{"scope": "workspace"}, nil),
		http.StatusOK,
	)
	if patchedMemory.Item.Scope != "workspace" {
		t.Fatalf("patched memory = %+v", patchedMemory.Item)
	}
}

func TestServerEnrichmentDomainFlow(t *testing.T) {
	server := newAPIServer(t, "alice")
	handler := server.Handler()

	requireSuccess[core.Detail[core.Project]](
		t,
		doRequest(t, handler, "POST", "/api/v1/projects", map[string]any{"slug": "acme", "title": "Acme"}, nil),
		http.StatusCreated,
	)
	requireSuccess[core.Detail[core.Issue]](
		t,
		doRequest(t, handler, "POST", "/api/v1/issues", map[string]any{
			"project_ref": "acme", "issue_type": "feature", "title": "Issue with enrichment",
		}, nil),
		http.StatusCreated,
	)

	goal := requireSuccess[core.Detail[core.Goal]](
		t,
		doRequest(t, handler, "POST", "/api/v1/goals", map[string]any{"title": "Goal 1", "body": "g1"}, nil),
		http.StatusCreated,
	)
	if goal.Item.Key != "GOAL-001" {
		t.Fatalf("goal = %+v", goal.Item)
	}
	patchedGoal := requireSuccess[core.Detail[core.Goal]](
		t,
		doRequest(t, handler, "PATCH", "/api/v1/goals/GOAL-001", map[string]any{"title": "Goal 2", "status": "achieved"}, nil),
		http.StatusOK,
	)
	if patchedGoal.Item.Title != "Goal 2" || patchedGoal.Item.Status != "achieved" {
		t.Fatalf("patched goal = %+v", patchedGoal.Item)
	}
	goals := requireSuccess[core.Page[core.Goal]](
		t,
		doRequest(t, handler, "GET", "/api/v1/goals", nil, nil),
		http.StatusOK,
	)
	if goals.Total != 1 {
		t.Fatalf("goals = %+v", goals)
	}

	tags := requireSuccess[core.ObjectTags](
		t,
		doRequest(t, handler, "POST", "/api/v1/objects/ISSUE-001/tags", map[string]any{"names": []string{"backend", "urgent"}}, nil),
		http.StatusOK,
	)
	if len(tags.Tags) != 2 || tags.Tags[0] != "backend" || tags.Tags[1] != "urgent" {
		t.Fatalf("added tags = %+v", tags)
	}
	requireSuccess[core.ObjectTags](
		t,
		doRequest(t, handler, "GET", "/api/v1/objects/ISSUE-001/tags", nil, nil),
		http.StatusOK,
	)
	usage := requireSuccess[[]core.TagUsage](
		t,
		doRequest(t, handler, "GET", "/api/v1/tags", nil, nil),
		http.StatusOK,
	)
	if len(usage) != 2 {
		t.Fatalf("tag usage = %+v", usage)
	}
	remaining := requireSuccess[core.ObjectTags](
		t,
		doRequest(t, handler, "DELETE", "/api/v1/objects/ISSUE-001/tags/backend", nil, nil),
		http.StatusOK,
	)
	if len(remaining.Tags) != 1 || remaining.Tags[0] != "urgent" {
		t.Fatalf("remaining tags = %+v", remaining)
	}
	requireFailure(
		t,
		doRequest(t, handler, "DELETE", "/api/v1/objects/ISSUE-001/tags/backend", nil, nil),
		http.StatusNotFound,
		"NOT_FOUND",
	)
	requireFailure(
		t,
		doRequest(t, handler, "POST", "/api/v1/objects/ISSUE-001/tags", map[string]any{"names": []string{"Bad Tag"}}, nil),
		http.StatusBadRequest,
		"INVALID_INPUT",
	)

	comment := requireSuccess[core.Comment](
		t,
		doRequest(t, handler, "POST", "/api/v1/objects/ISSUE-001/comments", map[string]any{"body": "first comment"}, nil),
		http.StatusCreated,
	)
	if comment.Key != "COMMENT-001" || comment.ObjectKey != "ISSUE-001" || comment.Body != "first comment" {
		t.Fatalf("comment = %+v", comment)
	}
	comments := requireSuccess[[]core.Comment](
		t,
		doRequest(t, handler, "GET", "/api/v1/objects/ISSUE-001/comments", nil, nil),
		http.StatusOK,
	)
	if len(comments) != 1 || comments[0].Key != "COMMENT-001" {
		t.Fatalf("comments = %+v", comments)
	}
	requireSuccess[core.Comment](
		t,
		doRequest(t, handler, "GET", "/api/v1/comments/COMMENT-001", nil, nil),
		http.StatusOK,
	)
	updatedComment := requireSuccess[core.Comment](
		t,
		doRequest(t, handler, "PATCH", "/api/v1/comments/COMMENT-001", map[string]any{"body": "edited"}, nil),
		http.StatusOK,
	)
	if updatedComment.Body != "edited" {
		t.Fatalf("updated comment = %+v", updatedComment)
	}
	deleted := requireSuccess[map[string]any](
		t,
		doRequest(t, handler, "DELETE", "/api/v1/comments/COMMENT-001", nil, nil),
		http.StatusOK,
	)
	if deleted["deleted"] != true || deleted["key"] != "COMMENT-001" {
		t.Fatalf("deleted comment = %+v", deleted)
	}
	requireFailure(
		t,
		doRequest(t, handler, "DELETE", "/api/v1/comments/COMMENT-001", nil, nil),
		http.StatusNotFound,
		"NOT_FOUND",
	)
	requireFailure(
		t,
		doRequest(t, handler, "POST", "/api/v1/objects/ISSUE-001/comments", map[string]any{"body": ""}, nil),
		http.StatusBadRequest,
		"INVALID_INPUT",
	)
}

func TestServerReportsDomainFlow(t *testing.T) {
	server := newAPIServer(t, "alice")
	handler := server.Handler()

	requireSuccess[core.Detail[core.Project]](
		t,
		doRequest(t, handler, "POST", "/api/v1/projects", map[string]any{"slug": "acme", "title": "Acme"}, nil),
		http.StatusCreated,
	)
	requireSuccess[core.Detail[core.Sprint]](
		t,
		doRequest(t, handler, "POST", "/api/v1/sprints", map[string]any{"title": "Sprint 1", "goal": "Ship"}, nil),
		http.StatusCreated,
	)

	report := requireSuccess[core.Report](
		t,
		doRequest(t, handler, "GET", "/api/v1/reports?project=acme", nil, nil),
		http.StatusOK,
	)
	if report.Project == nil || report.Project.Slug != "acme" {
		t.Fatalf("project report = %+v", report.Project)
	}
	sprintReport := requireSuccess[core.Report](
		t,
		doRequest(t, handler, "GET", "/api/v1/reports?sprint=SPRINT-001", nil, nil),
		http.StatusOK,
	)
	if sprintReport.Sprint == nil || sprintReport.Sprint.Key != "SPRINT-001" {
		t.Fatalf("sprint report = %+v", sprintReport.Sprint)
	}
	requireFailure(
		t,
		doRequest(t, handler, "GET", "/api/v1/reports", nil, nil),
		http.StatusBadRequest,
		"INVALID_INPUT",
	)
	requireFailure(
		t,
		doRequest(t, handler, "GET", "/api/v1/reports?project=missing", nil, nil),
		http.StatusNotFound,
		"NOT_FOUND",
	)
}
