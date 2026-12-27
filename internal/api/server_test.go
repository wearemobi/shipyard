package api_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wearemobi/shipyard/internal/api"
	"github.com/wearemobi/shipyard/internal/core"
	"github.com/wearemobi/shipyard/internal/store/sqlite"
	"github.com/wearemobi/shipyard/internal/wire"
)

type envelope[T any] struct {
	OK    bool            `json:"ok"`
	Data  *T              `json:"data"`
	Error *wire.ErrorBody `json:"error"`
}

func newAPIServer(t *testing.T, actor string, opts ...api.Option) *api.Server {
	t.Helper()

	store, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "shipyard.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("close store: %v", err)
		}
	})
	if err := store.Migrate(t.Context()); err != nil {
		t.Fatalf("migrate store: %v", err)
	}

	server, err := api.New(store, api.NoAuth{DefaultActor: actor}, opts...)
	if err != nil {
		t.Fatalf("new api server: %v", err)
	}
	return server
}

func doRequest(t *testing.T, handler http.Handler, method, target string, body any, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()

	var reader io.Reader
	if body != nil {
		switch value := body.(type) {
		case string:
			reader = strings.NewReader(value)
		default:
			raw, err := json.Marshal(value)
			if err != nil {
				t.Fatalf("marshal request body: %v", err)
			}
			reader = bytes.NewReader(raw)
		}
	}
	req := httptest.NewRequest(method, target, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	return recorder
}

func requireSuccess[T any](t *testing.T, recorder *httptest.ResponseRecorder, wantStatus int) T {
	t.Helper()

	if recorder.Code != wantStatus {
		t.Fatalf("status = %d, want %d (body: %s)", recorder.Code, wantStatus, recorder.Body.String())
	}
	var env envelope[T]
	if err := json.Unmarshal(recorder.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode response %q: %v", recorder.Body.String(), err)
	}
	if !env.OK || env.Data == nil {
		t.Fatalf("expected ok response, got %s", recorder.Body.String())
	}
	return *env.Data
}

func requireFailure(t *testing.T, recorder *httptest.ResponseRecorder, wantStatus int, wantCode string) {
	t.Helper()

	if recorder.Code != wantStatus {
		t.Fatalf("status = %d, want %d (body: %s)", recorder.Code, wantStatus, recorder.Body.String())
	}
	var env envelope[struct{}]
	if err := json.Unmarshal(recorder.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode error response %q: %v", recorder.Body.String(), err)
	}
	if env.OK || env.Error == nil {
		t.Fatalf("expected error envelope, got %s", recorder.Body.String())
	}
	if env.Error.Code != wantCode {
		t.Fatalf("error code = %q, want %q (body: %s)", env.Error.Code, wantCode, recorder.Body.String())
	}
}

func TestServerHealthAndNotFound(t *testing.T) {
	server := newAPIServer(t, "alice")
	handler := server.Handler()

	type status struct {
		Status string `json:"status"`
	}
	health := requireSuccess[status](t, doRequest(t, handler, "GET", "/healthz", nil, nil), http.StatusOK)
	if health.Status != "ok" {
		t.Fatalf("health status = %q", health.Status)
	}
	ready := requireSuccess[status](t, doRequest(t, handler, "GET", "/readyz", nil, nil), http.StatusOK)
	if ready.Status != "ready" {
		t.Fatalf("ready status = %q", ready.Status)
	}
	info := requireSuccess[map[string]string](t, doRequest(t, handler, "GET", "/api/v1/info", nil, nil), http.StatusOK)
	if info["name"] != "shipyard" || info["api_version"] != "v1" {
		t.Fatalf("info = %+v", info)
	}
	requireFailure(t, doRequest(t, handler, "GET", "/api/v1/nope", nil, nil), http.StatusNotFound, "NOT_FOUND")
}

func TestServerWorkResourcesFlow(t *testing.T) {
	server := newAPIServer(t, "alice")
	handler := server.Handler()

	// Projects
	projectRec := doRequest(t, handler, "POST", "/api/v1/projects", map[string]any{
		"slug": "acme", "title": "Acme Web",
	}, nil)
	project := requireSuccess[core.Detail[core.Project]](t, projectRec, http.StatusCreated)
	if project.Item.Key != "PROJ-001" || project.Item.Slug != "acme" || project.Item.Author != "alice" {
		t.Fatalf("created project = %+v", project.Item)
	}
	if got := projectRec.Header().Get("ETag"); got != `"1"` {
		t.Fatalf("project ETag = %q, want %q", got, `"1"`)
	}
	gotProject := requireSuccess[core.Detail[core.Project]](
		t,
		doRequest(t, handler, "GET", "/api/v1/projects/PROJ-001", nil, nil),
		http.StatusOK,
	)
	if gotProject.Item.Slug != "acme" {
		t.Fatalf("got project = %+v", gotProject.Item)
	}
	projectsPage := requireSuccess[core.Page[core.Project]](
		t,
		doRequest(t, handler, "GET", "/api/v1/projects?status=active&sort=key&limit=1", nil, nil),
		http.StatusOK,
	)
	if projectsPage.Total != 1 || len(projectsPage.Items) != 1 {
		t.Fatalf("projects page = %+v", projectsPage)
	}

	// Issues
	issueRec := doRequest(t, handler, "POST", "/api/v1/issues", map[string]any{
		"project_ref": "acme",
		"issue_type":  "feature",
		"title":       "Add contact form",
		"body":        "v1",
		"assignee":    "bob",
	}, nil)
	issue := requireSuccess[core.Detail[core.Issue]](t, issueRec, http.StatusCreated)
	if issue.Item.Key != "ISSUE-001" || issue.Item.IssueType != core.IssueFeature {
		t.Fatalf("created issue = %+v", issue.Item)
	}
	if issueRec.Header().Get("ETag") != `"1"` {
		t.Fatalf("issue ETag = %q", issueRec.Header().Get("ETag"))
	}
	issuesPage := requireSuccess[core.Page[core.Issue]](
		t,
		doRequest(t, handler, "GET", "/api/v1/issues?project=acme&status=triage", nil, nil),
		http.StatusOK,
	)
	if issuesPage.Total != 1 || len(issuesPage.Items) != 1 || issuesPage.Items[0].IssueType != core.IssueFeature {
		t.Fatalf("issues page = %+v", issuesPage)
	}

	// Specs, Tasks, Sprints
	spec := requireSuccess[core.Detail[core.Object]](
		t,
		doRequest(t, handler, "POST", "/api/v1/specs", map[string]any{
			"title": "Contact form design", "issue_key": "ISSUE-001", "project_ref": "acme",
		}, nil),
		http.StatusCreated,
	)
	if spec.Item.Key != "SPEC-001" {
		t.Fatalf("spec key = %q", spec.Item.Key)
	}
	task := requireSuccess[core.Detail[core.Task]](
		t,
		doRequest(t, handler, "POST", "/api/v1/tasks", map[string]any{
			"task_type": "build", "title": "Implement form", "spec_key": "SPEC-001", "project_ref": "acme",
		}, nil),
		http.StatusCreated,
	)
	if task.Item.Key != "TASK-001" || task.Item.TaskType != core.TaskBuild {
		t.Fatalf("created task = %+v", task.Item)
	}
	tasksPage := requireSuccess[core.Page[core.Task]](
		t,
		doRequest(t, handler, "GET", "/api/v1/tasks?task_type=build&project=acme", nil, nil),
		http.StatusOK,
	)
	if tasksPage.Total != 1 || tasksPage.Items[0].TaskType != core.TaskBuild {
		t.Fatalf("tasks page = %+v", tasksPage)
	}
	claimed := requireSuccess[core.Task](
		t,
		doRequest(t, handler, "POST", "/api/v1/tasks/TASK-001/claim", nil, nil),
		http.StatusOK,
	)
	if claimed.Assignee == nil || *claimed.Assignee != "alice" {
		t.Fatalf("claimed task = %+v", claimed)
	}
	released := requireSuccess[core.Task](
		t,
		doRequest(t, handler, "POST", "/api/v1/tasks/TASK-001/release", nil, nil),
		http.StatusOK,
	)
	if released.Assignee != nil {
		t.Fatalf("released task = %+v", released)
	}
	sprint := requireSuccess[core.Detail[core.Sprint]](
		t,
		doRequest(t, handler, "POST", "/api/v1/sprints", map[string]any{
			"title": "Sprint 1", "goal": "Ship API",
		}, nil),
		http.StatusCreated,
	)
	if sprint.Item.Key != "SPRINT-001" {
		t.Fatalf("sprint key = %q", sprint.Item.Key)
	}
	sprintsPage := requireSuccess[core.Page[core.Sprint]](
		t,
		doRequest(t, handler, "GET", "/api/v1/sprints?sort=key", nil, nil),
		http.StatusOK,
	)
	if sprintsPage.Total != 1 {
		t.Fatalf("sprints page = %+v", sprintsPage)
	}

	// PATCH with If-Match, conflict, clear and validation.
	patchedRec := doRequest(t, handler, "PATCH", "/api/v1/issues/ISSUE-001", map[string]any{
		"title": "Add contact form v2", "status": "open", "assignee": "bob", "metadata": "m1",
	}, map[string]string{"If-Match": `"1"`})
	patched := requireSuccess[core.Detail[core.Issue]](t, patchedRec, http.StatusOK)
	if patched.Item.Title != "Add contact form v2" || patched.Item.Status != "open" || patched.Item.Version != 2 {
		t.Fatalf("patched issue = %+v", patched.Item)
	}
	if patchedRec.Header().Get("ETag") != `"2"` {
		t.Fatalf("patched ETag = %q", patchedRec.Header().Get("ETag"))
	}
	requireFailure(
		t,
		doRequest(t, handler, "PATCH", "/api/v1/issues/ISSUE-001", map[string]any{"title": "Stale"}, map[string]string{"If-Match": `"1"`}),
		http.StatusConflict,
		"CONFLICT",
	)
	cleared := requireSuccess[core.Detail[core.Issue]](
		t,
		doRequest(t, handler, "PATCH", "/api/v1/issues/ISSUE-001", map[string]any{"assignee": nil}, map[string]string{"If-Match": `"2"`}),
		http.StatusOK,
	)
	if cleared.Item.Assignee != nil || cleared.Item.Version != 3 {
		t.Fatalf("cleared issue = %+v", cleared.Item)
	}
	requireFailure(
		t,
		doRequest(t, handler, "PATCH", "/api/v1/issues/ISSUE-001", map[string]any{"title": ""}, map[string]string{"If-Match": `"3"`}),
		http.StatusBadRequest,
		"INVALID_INPUT",
	)
	requireFailure(
		t,
		doRequest(t, handler, "PATCH", "/api/v1/issues/ISSUE-001", map[string]any{"title": "x"}, map[string]string{"If-Match": "bad"}),
		http.StatusBadRequest,
		"INVALID_INPUT",
	)

	patchProject := requireSuccess[core.Detail[core.Project]](
		t,
		doRequest(t, handler, "PATCH", "/api/v1/projects/PROJ-001", map[string]any{"repo_url": "https://example.com/acme.git"}, nil),
		http.StatusOK,
	)
	if patchProject.Item.RepoURL == nil || *patchProject.Item.RepoURL != "https://example.com/acme.git" {
		t.Fatalf("patched project = %+v", patchProject.Item)
	}
	patchTask := requireSuccess[core.Detail[core.Task]](
		t,
		doRequest(t, handler, "PATCH", "/api/v1/tasks/TASK-001", map[string]any{"external_ref": "https://example.com/pr/1"}, nil),
		http.StatusOK,
	)
	if patchTask.Item.ExternalRef == nil || *patchTask.Item.ExternalRef != "https://example.com/pr/1" {
		t.Fatalf("patched task = %+v", patchTask.Item)
	}
	patchSprint := requireSuccess[core.Detail[core.Sprint]](
		t,
		doRequest(t, handler, "PATCH", "/api/v1/sprints/SPRINT-001", map[string]any{"goal": "Ship API v2", "acceptance": nil}, nil),
		http.StatusOK,
	)
	if patchSprint.Item.Goal != "Ship API v2" || patchSprint.Item.Acceptance != nil {
		t.Fatalf("patched sprint = %+v", patchSprint.Item)
	}
	patchSpec := requireSuccess[core.Detail[core.Object]](
		t,
		doRequest(t, handler, "PATCH", "/api/v1/specs/SPEC-001", map[string]any{"body": "spec v2"}, nil),
		http.StatusOK,
	)
	if patchSpec.Content == nil || patchSpec.Content.Body != "spec v2" || patchSpec.Content.Version != 1 {
		t.Fatalf("patched spec content = %+v", patchSpec.Content)
	}

	// Views
	board := requireSuccess[core.BoardView](
		t,
		doRequest(t, handler, "GET", "/api/v1/board?project=acme", nil, nil),
		http.StatusOK,
	)
	if len(board.Cols) == 0 {
		t.Fatalf("expected board columns, got %+v", board)
	}
	search := requireSuccess[core.Page[core.Object]](
		t,
		doRequest(t, handler, "GET", "/api/v1/search?q=contact", nil, nil),
		http.StatusOK,
	)
	if search.Total == 0 {
		t.Fatalf("expected search results, got %+v", search)
	}
	requireFailure(t, doRequest(t, handler, "GET", "/api/v1/search", nil, nil), http.StatusBadRequest, "INVALID_INPUT")
	logEntries := requireSuccess[[]core.Activity](
		t,
		doRequest(t, handler, "GET", "/api/v1/log?last=5", nil, nil),
		http.StatusOK,
	)
	if len(logEntries) == 0 {
		t.Fatalf("expected log entries")
	}
	review := requireSuccess[[]core.Task](
		t,
		doRequest(t, handler, "GET", "/api/v1/review", nil, nil),
		http.StatusOK,
	)
	if review == nil {
		t.Fatalf("expected review array")
	}

	// Transversal objects
	objectLog := requireSuccess[[]core.Activity](
		t,
		doRequest(t, handler, "GET", "/api/v1/objects/ISSUE-001/log?last=5", nil, nil),
		http.StatusOK,
	)
	if len(objectLog) == 0 {
		t.Fatalf("expected object log entries")
	}
	expanded := requireSuccess[core.ExpandedDetail[core.Object]](
		t,
		doRequest(t, handler, "GET", "/api/v1/objects/ISSUE-001/expand", nil, nil),
		http.StatusOK,
	)
	if expanded.Item.Key != "ISSUE-001" || len(expanded.LinkedObjects) == 0 {
		t.Fatalf("expanded = %+v", expanded)
	}
	objectDetail := requireSuccess[core.Detail[core.Object]](
		t,
		doRequest(t, handler, "GET", "/api/v1/objects/ISSUE-001?version=1", nil, nil),
		http.StatusOK,
	)
	if objectDetail.Item.Key != "ISSUE-001" || objectDetail.Content == nil || objectDetail.Content.Version != 1 {
		t.Fatalf("object detail = %+v content=%+v", objectDetail.Item, objectDetail.Content)
	}
	link := requireSuccess[core.Link](
		t,
		doRequest(t, handler, "POST", "/api/v1/objects/ISSUE-001/links", map[string]any{
			"link_type": "blocks", "dst_key": "TASK-001",
		}, nil),
		http.StatusCreated,
	)
	if link.LinkType != core.LinkBlocks {
		t.Fatalf("link = %+v", link)
	}
	links := requireSuccess[[]core.Link](
		t,
		doRequest(t, handler, "GET", "/api/v1/objects/ISSUE-001/links", nil, nil),
		http.StatusOK,
	)
	if len(links) == 0 {
		t.Fatalf("expected links")
	}
	removed := requireSuccess[map[string]any](
		t,
		doRequest(t, handler, "DELETE", "/api/v1/objects/ISSUE-001/links/blocks/TASK-001", nil, nil),
		http.StatusOK,
	)
	if removed["removed"] != true {
		t.Fatalf("removed = %+v", removed)
	}

	// Errors: unknown field, malformed JSON, 404, body too large.
	requireFailure(
		t,
		doRequest(t, handler, "POST", "/api/v1/projects", map[string]any{"slug": "x", "title": "X", "unknown": true}, nil),
		http.StatusBadRequest,
		"INVALID_INPUT",
	)
	requireFailure(
		t,
		doRequest(t, handler, "POST", "/api/v1/projects", `{bad`, nil),
		http.StatusBadRequest,
		"INVALID_INPUT",
	)
	requireFailure(
		t,
		doRequest(t, handler, "GET", "/api/v1/issues/ISSUE-999", nil, nil),
		http.StatusNotFound,
		"NOT_FOUND",
	)
	oversized := `{"slug":"big","title":"` + strings.Repeat("a", (1<<20)+100) + `"}`
	requireFailure(
		t,
		doRequest(t, handler, "POST", "/api/v1/projects", oversized, nil),
		http.StatusRequestEntityTooLarge,
		"PAYLOAD_TOO_LARGE",
	)
}

func TestServerActorDefaultAndInsecureOverride(t *testing.T) {
	defaultHandler := newAPIServer(t, "alice").Handler()
	created := requireSuccess[core.Detail[core.Project]](
		t,
		doRequest(t, defaultHandler, "POST", "/api/v1/projects", map[string]any{"slug": "acme", "title": "Acme"}, map[string]string{"X-Shipyard-User": "bob"}),
		http.StatusCreated,
	)
	if created.Item.Author != "alice" {
		t.Fatalf("default actor author = %q, want alice", created.Item.Author)
	}

	insecureHandler := newAPIServer(t, "alice", api.WithInsecureActor(true)).Handler()
	created = requireSuccess[core.Detail[core.Project]](
		t,
		doRequest(t, insecureHandler, "POST", "/api/v1/projects", map[string]any{"slug": "acme", "title": "Acme"}, map[string]string{"X-Shipyard-User": "bob"}),
		http.StatusCreated,
	)
	if created.Item.Author != "bob" {
		t.Fatalf("insecure actor author = %q, want bob", created.Item.Author)
	}

	emptyActorHandler := newAPIServer(t, "").Handler()
	requireFailure(
		t,
		doRequest(t, emptyActorHandler, "POST", "/api/v1/projects", map[string]any{"slug": "acme", "title": "Acme"}, nil),
		http.StatusUnauthorized,
		"UNAUTHORIZED",
	)
}
