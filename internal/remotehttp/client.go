package remotehttp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/wearemobi/shipyard/internal/core"
	"github.com/wearemobi/shipyard/internal/wire"
)

const defaultTimeout = 30 * time.Second

// Client implements the CLI application interface over the ShipYard HTTP API.
type Client struct {
	baseURL     string
	actor       string
	httpClient  *http.Client
	projectRefs map[string]string
	sprintRefs  map[string]string
	suiteRefs   map[string]string
}

// New builds a remote HTTP client for a validated http(s) RemoteTarget.
func New(target core.RemoteTarget, actor string) (*Client, error) {
	if target.Scheme != core.RemoteSchemeHTTP && target.Scheme != core.RemoteSchemeHTTPS {
		return nil, fmt.Errorf("http remote: unsupported scheme %q: %w", target.Scheme, core.ErrInvalidInput)
	}
	baseURL := strings.TrimRight(target.String(), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("http remote: empty base URL: %w", core.ErrInvalidInput)
	}
	return &Client{
		baseURL:     baseURL,
		actor:       strings.TrimSpace(actor),
		httpClient:  &http.Client{Timeout: defaultTimeout},
		projectRefs: map[string]string{},
		sprintRefs:  map[string]string{},
		suiteRefs:   map[string]string{},
	}, nil
}

func (c *Client) requestURL(path string, query url.Values) string {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	raw := c.baseURL + path
	if len(query) > 0 {
		raw += "?" + query.Encode()
	}
	return raw
}

func (c *Client) do(
	ctx context.Context,
	method string,
	path string,
	query url.Values,
	headers map[string]string,
	body any,
	out any,
) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode remote request: %w", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.requestURL(path, query), reader)
	if err != nil {
		return fmt.Errorf("build remote request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.actor != "" {
		req.Header.Set("X-Shipyard-User", c.actor)
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("remote %s %s: %w", method, path, err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read remote response: %w", err)
	}
	var envelope struct {
		OK    bool            `json:"ok"`
		Data  json.RawMessage `json:"data"`
		Error *wire.ErrorBody `json:"error"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		if resp.StatusCode >= 400 {
			return remoteStatusError(resp.StatusCode, nil)
		}
		return fmt.Errorf("decode remote response: %w", err)
	}
	if !envelope.OK || resp.StatusCode >= 400 {
		return remoteStatusError(resp.StatusCode, envelope.Error)
	}
	if out != nil && len(envelope.Data) > 0 {
		if err := json.Unmarshal(envelope.Data, out); err != nil {
			return fmt.Errorf("decode remote data: %w", err)
		}
	}
	return nil
}

func remoteStatusError(status int, body *wire.ErrorBody) error {
	code := ""
	message := ""
	if body != nil {
		code = body.Code
		message = body.Message
	}
	if message == "" {
		message = fmt.Sprintf("remote http status %d", status)
	}
	var sentinel error
	switch code {
	case "INVALID_INPUT":
		sentinel = core.ErrInvalidInput
	case "NOT_FOUND":
		sentinel = core.ErrNotFound
	case "CONFLICT":
		sentinel = core.ErrConflict
	case "LOCKED":
		sentinel = core.ErrLocked
	case "NO_WORKSPACE":
		sentinel = core.ErrNoWorkspace
	case "":
		switch status {
		case http.StatusBadRequest:
			sentinel = core.ErrInvalidInput
		case http.StatusNotFound:
			sentinel = core.ErrNotFound
		case http.StatusConflict:
			sentinel = core.ErrConflict
		case http.StatusServiceUnavailable:
			sentinel = core.ErrLocked
		default:
			return errors.New(message)
		}
	default:
		return errors.New(message)
	}
	return fmt.Errorf("%s: %w", message, sentinel)
}

func (c *Client) get(ctx context.Context, path string, query url.Values, out any) error {
	return c.do(ctx, http.MethodGet, path, query, nil, nil, out)
}

func (c *Client) post(ctx context.Context, path string, body any, out any) error {
	return c.do(ctx, http.MethodPost, path, nil, nil, body, out)
}

func (c *Client) patch(ctx context.Context, path string, version *int, body any, out any) error {
	var headers map[string]string
	if version != nil {
		headers = map[string]string{"If-Match": fmt.Sprintf("\"%d\"", *version)}
	}
	return c.do(ctx, http.MethodPatch, path, nil, headers, body, out)
}

func (c *Client) delete(ctx context.Context, path string, out any) error {
	return c.do(ctx, http.MethodDelete, path, nil, nil, nil, out)
}

func (c *Client) cacheRef(cache map[string]string, id string, ref string) {
	if strings.TrimSpace(id) != "" && strings.TrimSpace(ref) != "" {
		cache[strings.TrimSpace(id)] = strings.TrimSpace(ref)
	}
}

func (c *Client) lookupRef(cache map[string]string, id *string, label string) (string, error) {
	if id == nil {
		return "", nil
	}
	value := strings.TrimSpace(*id)
	if value == "" {
		return "", nil
	}
	if ref, ok := cache[value]; ok && ref != "" {
		return ref, nil
	}
	return "", fmt.Errorf("http remote: unresolved %s id %q (resolve it first): %w", label, value, core.ErrInvalidInput)
}

func (c *Client) filterQuery(filter core.ListFilter) (url.Values, error) {
	query := url.Values{}
	setOptional := func(key string, value *string) {
		if value != nil {
			query.Set(key, *value)
		}
	}
	setOptional("status", filter.Status)
	setOptional("namespace", filter.Namespace)
	setOptional("release", filter.Release)
	setOptional("assignee", filter.Assignee)
	setOptional("tag", filter.Tag)
	setOptional("scope", filter.Scope)
	if filter.Mode != nil {
		query.Set("mode", string(*filter.Mode))
	}
	if filter.Type != nil {
		query.Set("type", string(*filter.Type))
	}
	if ref, err := c.lookupRef(c.projectRefs, filter.ProjectID, "project"); err != nil {
		return nil, err
	} else if ref != "" {
		query.Set("project", ref)
	}
	if ref, err := c.lookupRef(c.sprintRefs, filter.SprintID, "sprint"); err != nil {
		return nil, err
	} else if ref != "" {
		query.Set("sprint", ref)
	}
	if filter.Limit > 0 {
		query.Set("limit", strconv.Itoa(filter.Limit))
	}
	if filter.Offset > 0 {
		query.Set("offset", strconv.Itoa(filter.Offset))
	}
	if filter.SortBy != "" {
		query.Set("sort", filter.SortBy)
	}
	if filter.SortDesc {
		query.Set("desc", "true")
	}
	return query, nil
}

func versionQuery(version *int) url.Values {
	query := url.Values{}
	if version != nil {
		query.Set("version", strconv.Itoa(*version))
	}
	return query
}

func putOptional(payload map[string]any, key string, value *string) {
	if value != nil {
		payload[key] = *value
	}
}

func escaped(value string) string {
	return url.PathEscape(strings.TrimSpace(value))
}

// --- Work objects ---

func (c *Client) CreateProject(ctx context.Context, input core.CreateProjectInput) (*core.Project, error) {
	payload := map[string]any{"slug": input.Slug, "title": input.Title}
	putOptional(payload, "namespace", input.Namespace)
	putOptional(payload, "repo_url", input.RepoURL)
	putOptional(payload, "metadata", input.Metadata)
	var detail core.Detail[core.Project]
	if err := c.post(ctx, "/api/v1/projects", payload, &detail); err != nil {
		return nil, err
	}
	c.cacheRef(c.projectRefs, detail.Item.ID, detail.Item.Key)
	return &detail.Item, nil
}

func (c *Client) GetProject(ctx context.Context, ref string) (*core.Detail[core.Project], error) {
	var detail core.Detail[core.Project]
	if err := c.get(ctx, "/api/v1/projects/"+escaped(ref), nil, &detail); err != nil {
		return nil, err
	}
	c.cacheRef(c.projectRefs, detail.Item.ID, ref)
	return &detail, nil
}

func (c *Client) ListProjects(ctx context.Context) ([]core.Project, error) {
	query := url.Values{"limit": {"500"}, "sort": {"key"}}
	var page core.Page[core.Project]
	if err := c.get(ctx, "/api/v1/projects", query, &page); err != nil {
		return nil, err
	}
	for _, project := range page.Items {
		c.cacheRef(c.projectRefs, project.ID, project.Key)
	}
	return page.Items, nil
}

func (c *Client) CreateIssue(ctx context.Context, input core.CreateIssueInput) (*core.Detail[core.Issue], error) {
	payload := map[string]any{
		"project_ref": input.ProjectRef,
		"issue_type":  string(input.IssueType),
		"title":       input.Title,
	}
	putOptional(payload, "body", input.Body)
	putOptional(payload, "namespace", input.Namespace)
	putOptional(payload, "release", input.Release)
	putOptional(payload, "assignee", input.Assignee)
	putOptional(payload, "sprint_key", input.SprintKey)
	putOptional(payload, "metadata", input.Metadata)
	var detail core.Detail[core.Issue]
	if err := c.post(ctx, "/api/v1/issues", payload, &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *Client) GetIssue(ctx context.Context, key string, contentVersion *int) (*core.Detail[core.Issue], error) {
	var detail core.Detail[core.Issue]
	if err := c.get(ctx, "/api/v1/issues/"+escaped(key), versionQuery(contentVersion), &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *Client) CreateSpec(ctx context.Context, input core.CreateSpecInput) (*core.Detail[core.Object], error) {
	payload := map[string]any{"title": input.Title}
	putOptional(payload, "issue_key", input.IssueKey)
	putOptional(payload, "project_ref", input.ProjectRef)
	putOptional(payload, "body", input.Body)
	putOptional(payload, "namespace", input.Namespace)
	putOptional(payload, "release", input.Release)
	putOptional(payload, "assignee", input.Assignee)
	putOptional(payload, "metadata", input.Metadata)
	var detail core.Detail[core.Object]
	if err := c.post(ctx, "/api/v1/specs", payload, &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *Client) CreateTask(ctx context.Context, input core.CreateTaskInput) (*core.Detail[core.Task], error) {
	payload := map[string]any{"task_type": string(input.TaskType), "title": input.Title}
	putOptional(payload, "spec_key", input.SpecKey)
	putOptional(payload, "issue_key", input.IssueKey)
	putOptional(payload, "project_ref", input.ProjectRef)
	putOptional(payload, "body", input.Body)
	putOptional(payload, "external_ref", input.ExternalRef)
	putOptional(payload, "assignee", input.Assignee)
	putOptional(payload, "sprint_key", input.SprintKey)
	putOptional(payload, "metadata", input.Metadata)
	var detail core.Detail[core.Task]
	if err := c.post(ctx, "/api/v1/tasks", payload, &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *Client) GetTask(ctx context.Context, key string, contentVersion *int) (*core.Detail[core.Task], error) {
	var detail core.Detail[core.Task]
	if err := c.get(ctx, "/api/v1/tasks/"+escaped(key), versionQuery(contentVersion), &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *Client) ListTasks(ctx context.Context, filter core.ListFilter, taskType *core.TaskType) (core.Page[core.Task], error) {
	query, err := c.filterQuery(filter)
	if err != nil {
		return core.Page[core.Task]{}, err
	}
	if taskType != nil {
		query.Set("task_type", string(*taskType))
	}
	var page core.Page[core.Task]
	if err := c.get(ctx, "/api/v1/tasks", query, &page); err != nil {
		return core.Page[core.Task]{}, err
	}
	return page, nil
}

func (c *Client) ClaimTask(ctx context.Context, key string) (*core.Task, error) {
	var task core.Task
	if err := c.post(ctx, "/api/v1/tasks/"+escaped(key)+"/claim", nil, &task); err != nil {
		return nil, err
	}
	return &task, nil
}

func (c *Client) ReleaseTask(ctx context.Context, key string) (*core.Task, error) {
	var task core.Task
	if err := c.post(ctx, "/api/v1/tasks/"+escaped(key)+"/release", nil, &task); err != nil {
		return nil, err
	}
	return &task, nil
}

func (c *Client) CreateSprint(ctx context.Context, input core.CreateSprintInput) (*core.Detail[core.Sprint], error) {
	payload := map[string]any{"title": input.Title, "goal": input.Goal}
	putOptional(payload, "acceptance", input.Acceptance)
	putOptional(payload, "starts_at", input.StartsAt)
	putOptional(payload, "ends_at", input.EndsAt)
	putOptional(payload, "release", input.Release)
	putOptional(payload, "metadata", input.Metadata)
	var detail core.Detail[core.Sprint]
	if err := c.post(ctx, "/api/v1/sprints", payload, &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *Client) GetSprint(ctx context.Context, key string) (*core.Detail[core.Sprint], error) {
	var detail core.Detail[core.Sprint]
	if err := c.get(ctx, "/api/v1/sprints/"+escaped(key), nil, &detail); err != nil {
		return nil, err
	}
	c.cacheRef(c.sprintRefs, detail.Item.ID, key)
	return &detail, nil
}

func (c *Client) ListSprints(ctx context.Context) ([]core.Sprint, error) {
	query := url.Values{"limit": {"500"}, "sort": {"key"}}
	var page core.Page[core.Sprint]
	if err := c.get(ctx, "/api/v1/sprints", query, &page); err != nil {
		return nil, err
	}
	for _, sprint := range page.Items {
		c.cacheRef(c.sprintRefs, sprint.ID, sprint.Key)
	}
	return page.Items, nil
}

func (c *Client) UpdateObject(ctx context.Context, input core.UpdateObjectInput) (*core.Detail[core.Object], error) {
	path, err := objectResourcePath(input.Key)
	if err != nil {
		return nil, err
	}
	payload := map[string]any{}
	if input.Title != nil {
		payload["title"] = *input.Title
	}
	if input.Status != nil {
		payload["status"] = *input.Status
	}
	putOptional(payload, "namespace", input.Namespace)
	putOptional(payload, "release", input.Release)
	putOptional(payload, "assignee", input.Assignee)
	putOptional(payload, "metadata", input.Metadata)
	if input.RepoURL != nil {
		payload["repo_url"] = *input.RepoURL
	}
	if input.IssueType != nil {
		payload["issue_type"] = string(*input.IssueType)
	}
	if input.ExternalRef != nil {
		payload["external_ref"] = *input.ExternalRef
	}
	if input.Mode != nil {
		payload["mode"] = string(*input.Mode)
	}
	if input.Body != nil {
		payload["body"] = *input.Body
	}
	if input.ContentType != nil {
		payload["content_type"] = string(*input.ContentType)
	}
	if input.Goal != nil {
		payload["goal"] = *input.Goal
	}
	if input.Acceptance != nil {
		payload["acceptance"] = *input.Acceptance
	}
	if input.StartsAt != nil {
		payload["starts_at"] = *input.StartsAt
	}
	if input.EndsAt != nil {
		payload["ends_at"] = *input.EndsAt
	}
	if input.Scope != nil {
		payload["scope"] = *input.Scope
	}
	if input.Role != nil {
		payload["role"] = *input.Role
	}
	var detail core.Detail[core.Object]
	if err := c.patch(ctx, path, input.ExpectedVersion, payload, &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *Client) GetObject(ctx context.Context, key string, contentVersion *int) (*core.Detail[core.Object], error) {
	var detail core.Detail[core.Object]
	if err := c.get(ctx, "/api/v1/objects/"+escaped(key), versionQuery(contentVersion), &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func objectResourcePath(key string) (string, error) {
	trimmed := strings.TrimSpace(key)
	prefix, _, ok := strings.Cut(trimmed, "-")
	if !ok {
		return "", fmt.Errorf("http remote: invalid object key %q: %w", key, core.ErrInvalidInput)
	}
	var resource string
	switch strings.ToUpper(prefix) {
	case "PROJ":
		resource = "projects"
	case "ISSUE":
		resource = "issues"
	case "SPEC":
		resource = "specs"
	case "TASK":
		resource = "tasks"
	case "SPRINT":
		resource = "sprints"
	case "TESTCASE":
		resource = "testcases"
	case "TESTSUITE":
		resource = "testsuites"
	case "WIKI":
		resource = "wiki"
	case "SKILL":
		resource = "skills"
	case "PROFILE":
		resource = "profiles"
	case "MEMORY":
		resource = "memories"
	case "GOAL":
		resource = "goals"
	default:
		return "", fmt.Errorf("http remote: unsupported object key %q: %w", key, core.ErrInvalidInput)
	}
	return "/api/v1/" + resource + "/" + escaped(trimmed), nil
}

func (c *Client) ListObjects(ctx context.Context, filter core.ListFilter) (core.Page[core.Object], error) {
	if filter.Type == nil {
		return core.Page[core.Object]{}, fmt.Errorf("http remote: list objects requires a type filter: %w", core.ErrInvalidInput)
	}
	query, err := c.filterQuery(filter)
	if err != nil {
		return core.Page[core.Object]{}, err
	}
	query.Del("type")
	var path string
	switch *filter.Type {
	case core.TypeIssue:
		path = "/api/v1/issues"
	case core.TypeSpec:
		path = "/api/v1/specs"
	default:
		return core.Page[core.Object]{}, fmt.Errorf("http remote: list objects type %q is not supported: %w", *filter.Type, core.ErrInvalidInput)
	}
	var page core.Page[core.Object]
	if err := c.get(ctx, path, query, &page); err != nil {
		return core.Page[core.Object]{}, err
	}
	return page, nil
}

// --- QA ---

func (c *Client) CreateTestcase(ctx context.Context, input core.CreateTestcaseInput) (*core.Detail[core.Testcase], error) {
	payload := map[string]any{"title": input.Title}
	if strings.TrimSpace(string(input.Mode)) != "" {
		payload["mode"] = string(input.Mode)
	}
	putOptional(payload, "spec_key", input.SpecKey)
	putOptional(payload, "project_ref", input.ProjectRef)
	putOptional(payload, "body", input.Body)
	putOptional(payload, "namespace", input.Namespace)
	putOptional(payload, "release", input.Release)
	putOptional(payload, "metadata", input.Metadata)
	var detail core.Detail[core.Testcase]
	if err := c.post(ctx, "/api/v1/testcases", payload, &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *Client) GetTestcase(ctx context.Context, key string) (*core.Detail[core.Testcase], error) {
	var detail core.Detail[core.Testcase]
	if err := c.get(ctx, "/api/v1/testcases/"+escaped(key), nil, &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *Client) ListTestcases(ctx context.Context, filter core.ListFilter) (core.Page[core.Testcase], error) {
	query, err := c.filterQuery(filter)
	if err != nil {
		return core.Page[core.Testcase]{}, err
	}
	var page core.Page[core.Testcase]
	if err := c.get(ctx, "/api/v1/testcases", query, &page); err != nil {
		return core.Page[core.Testcase]{}, err
	}
	return page, nil
}

func (c *Client) UpdateTestcase(ctx context.Context, input core.UpdateTestcaseInput) (*core.Detail[core.Testcase], error) {
	key := strings.TrimSpace(input.Key)
	if key == "" {
		return nil, fmt.Errorf("update testcase: empty key: %w", core.ErrInvalidInput)
	}
	payload := map[string]any{}
	if input.Title != nil {
		payload["title"] = *input.Title
	}
	if input.Status != nil {
		payload["status"] = *input.Status
	}
	if input.Mode != nil {
		payload["mode"] = string(*input.Mode)
	}
	if input.Body != nil {
		payload["body"] = *input.Body
	}
	putOptional(payload, "namespace", input.Namespace)
	putOptional(payload, "release", input.Release)
	var detail core.Detail[core.Testcase]
	if err := c.patch(ctx, "/api/v1/testcases/"+escaped(key), input.ExpectedVersion, payload, &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *Client) CreateTestsuite(ctx context.Context, input core.CreateTestsuiteInput) (*core.Detail[core.Testsuite], error) {
	payload := map[string]any{"title": input.Title}
	putOptional(payload, "spec_key", input.SpecKey)
	putOptional(payload, "project_ref", input.ProjectRef)
	putOptional(payload, "body", input.Body)
	putOptional(payload, "namespace", input.Namespace)
	putOptional(payload, "release", input.Release)
	putOptional(payload, "metadata", input.Metadata)
	var detail core.Detail[core.Testsuite]
	if err := c.post(ctx, "/api/v1/testsuites", payload, &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *Client) GetTestsuite(ctx context.Context, key string) (*core.TestsuiteDetail, error) {
	var detail core.TestsuiteDetail
	if err := c.get(ctx, "/api/v1/testsuites/"+escaped(key), nil, &detail); err != nil {
		return nil, err
	}
	c.cacheRef(c.suiteRefs, detail.Item.ID, key)
	return &detail, nil
}

func (c *Client) ListTestsuites(ctx context.Context, filter core.ListFilter) (core.Page[core.Testsuite], error) {
	query, err := c.filterQuery(filter)
	if err != nil {
		return core.Page[core.Testsuite]{}, err
	}
	var page core.Page[core.Testsuite]
	if err := c.get(ctx, "/api/v1/testsuites", query, &page); err != nil {
		return core.Page[core.Testsuite]{}, err
	}
	for _, suite := range page.Items {
		c.cacheRef(c.suiteRefs, suite.ID, suite.Key)
	}
	return page, nil
}

func (c *Client) AddTestcaseToSuite(ctx context.Context, suiteKey string, caseKey string) error {
	return c.post(
		ctx,
		"/api/v1/testsuites/"+escaped(suiteKey)+"/cases",
		map[string]any{"case_key": caseKey},
		nil,
	)
}

func (c *Client) RemoveTestcaseFromSuite(ctx context.Context, suiteKey string, caseKey string) error {
	return c.delete(ctx, "/api/v1/testsuites/"+escaped(suiteKey)+"/cases/"+escaped(caseKey), nil)
}

func (c *Client) CreateTestrun(ctx context.Context, input core.CreateTestrunInput) (*core.Testrun, error) {
	payload := map[string]any{"title": input.Title}
	putOptional(payload, "suite_key", input.SuiteKey)
	putOptional(payload, "sprint_key", input.SprintKey)
	putOptional(payload, "release", input.Release)
	putOptional(payload, "commit_sha", input.CommitSHA)
	putOptional(payload, "executor", input.Executor)
	putOptional(payload, "notes", input.Notes)
	var run core.Testrun
	if err := c.post(ctx, "/api/v1/testruns", payload, &run); err != nil {
		return nil, err
	}
	return &run, nil
}

func (c *Client) GetTestrun(ctx context.Context, key string) (*core.TestrunDetail, error) {
	var detail core.TestrunDetail
	if err := c.get(ctx, "/api/v1/testruns/"+escaped(key), nil, &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *Client) ListTestruns(ctx context.Context, filter core.TestrunFilter) (core.Page[core.Testrun], error) {
	query := url.Values{}
	if filter.Release != nil {
		query.Set("release", *filter.Release)
	}
	if ref, err := c.lookupRef(c.sprintRefs, filter.SprintOID, "sprint"); err != nil {
		return core.Page[core.Testrun]{}, err
	} else if ref != "" {
		query.Set("sprint", ref)
	}
	if ref, err := c.lookupRef(c.suiteRefs, filter.SuiteOID, "testsuite"); err != nil {
		return core.Page[core.Testrun]{}, err
	} else if ref != "" {
		query.Set("suite", ref)
	}
	if filter.Status != nil {
		query.Set("status", string(*filter.Status))
	}
	if filter.Limit > 0 {
		query.Set("limit", strconv.Itoa(filter.Limit))
	}
	if filter.Offset > 0 {
		query.Set("offset", strconv.Itoa(filter.Offset))
	}
	var page core.Page[core.Testrun]
	if err := c.get(ctx, "/api/v1/testruns", query, &page); err != nil {
		return core.Page[core.Testrun]{}, err
	}
	return page, nil
}

func (c *Client) RecordTestrunResult(ctx context.Context, input core.RecordTestrunResultInput) (*core.TestrunResult, error) {
	payload := map[string]any{
		"case_key": input.CaseKey,
		"status":   string(input.Status),
	}
	putOptional(payload, "notes", input.Notes)
	var result core.TestrunResult
	if err := c.post(ctx, "/api/v1/testruns/"+escaped(input.RunKey)+"/results", payload, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) CompleteTestrun(ctx context.Context, key string, aborted bool) (*core.TestrunDetail, error) {
	var detail core.TestrunDetail
	if err := c.post(ctx, "/api/v1/testruns/"+escaped(key)+"/complete", map[string]any{"aborted": aborted}, &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

// --- Knowledge ---

func (c *Client) CreateWiki(ctx context.Context, input core.CreateWikiInput) (*core.Detail[core.Wiki], error) {
	payload := map[string]any{"slug": input.Slug, "title": input.Title}
	putOptional(payload, "body", input.Body)
	putOptional(payload, "project_ref", input.ProjectRef)
	putOptional(payload, "namespace", input.Namespace)
	putOptional(payload, "release", input.Release)
	putOptional(payload, "assignee", input.Assignee)
	putOptional(payload, "metadata", input.Metadata)
	var detail core.Detail[core.Wiki]
	if err := c.post(ctx, "/api/v1/wiki", payload, &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *Client) GetWiki(ctx context.Context, ref string) (*core.Detail[core.Wiki], error) {
	var detail core.Detail[core.Wiki]
	if err := c.get(ctx, "/api/v1/wiki/"+escaped(ref), nil, &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *Client) ListWikis(ctx context.Context, filter core.ListFilter) (core.Page[core.Wiki], error) {
	query, err := c.filterQuery(filter)
	if err != nil {
		return core.Page[core.Wiki]{}, err
	}
	var page core.Page[core.Wiki]
	if err := c.get(ctx, "/api/v1/wiki", query, &page); err != nil {
		return core.Page[core.Wiki]{}, err
	}
	return page, nil
}

func (c *Client) CreateSkill(ctx context.Context, input core.CreateSkillInput) (*core.Detail[core.Skill], error) {
	payload := map[string]any{"slug": input.Slug, "title": input.Title}
	putOptional(payload, "body", input.Body)
	putOptional(payload, "project_ref", input.ProjectRef)
	putOptional(payload, "namespace", input.Namespace)
	putOptional(payload, "release", input.Release)
	putOptional(payload, "assignee", input.Assignee)
	putOptional(payload, "metadata", input.Metadata)
	var detail core.Detail[core.Skill]
	if err := c.post(ctx, "/api/v1/skills", payload, &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *Client) GetSkill(ctx context.Context, ref string) (*core.Detail[core.Skill], error) {
	var detail core.Detail[core.Skill]
	if err := c.get(ctx, "/api/v1/skills/"+escaped(ref), nil, &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *Client) ListSkills(ctx context.Context, filter core.ListFilter) (core.Page[core.Skill], error) {
	query, err := c.filterQuery(filter)
	if err != nil {
		return core.Page[core.Skill]{}, err
	}
	var page core.Page[core.Skill]
	if err := c.get(ctx, "/api/v1/skills", query, &page); err != nil {
		return core.Page[core.Skill]{}, err
	}
	return page, nil
}

func (c *Client) CreateProfile(ctx context.Context, input core.CreateProfileInput) (*core.ProfileDetail, error) {
	payload := map[string]any{"slug": input.Slug, "title": input.Title}
	putOptional(payload, "role", input.Role)
	putOptional(payload, "body", input.Body)
	putOptional(payload, "project_ref", input.ProjectRef)
	putOptional(payload, "namespace", input.Namespace)
	putOptional(payload, "release", input.Release)
	putOptional(payload, "assignee", input.Assignee)
	putOptional(payload, "metadata", input.Metadata)
	var detail core.ProfileDetail
	if err := c.post(ctx, "/api/v1/profiles", payload, &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *Client) GetProfile(ctx context.Context, ref string) (*core.ProfileDetail, error) {
	var detail core.ProfileDetail
	if err := c.get(ctx, "/api/v1/profiles/"+escaped(ref), nil, &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *Client) ListProfiles(ctx context.Context, filter core.ListFilter) (core.Page[core.Profile], error) {
	query, err := c.filterQuery(filter)
	if err != nil {
		return core.Page[core.Profile]{}, err
	}
	var page core.Page[core.Profile]
	if err := c.get(ctx, "/api/v1/profiles", query, &page); err != nil {
		return core.Page[core.Profile]{}, err
	}
	return page, nil
}

func (c *Client) AddSkillToProfile(ctx context.Context, profileRef string, skillRef string) (*core.ProfileDetail, error) {
	var detail core.ProfileDetail
	if err := c.post(
		ctx,
		"/api/v1/profiles/"+escaped(profileRef)+"/skills",
		map[string]any{"skill_ref": skillRef},
		&detail,
	); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *Client) RemoveSkillFromProfile(ctx context.Context, profileRef string, skillRef string) (*core.ProfileDetail, error) {
	var detail core.ProfileDetail
	if err := c.delete(ctx, "/api/v1/profiles/"+escaped(profileRef)+"/skills/"+escaped(skillRef), &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *Client) RenderProfileBundle(ctx context.Context, profileRef string) (string, error) {
	var bundle struct {
		Bundle string `json:"bundle"`
	}
	if err := c.get(ctx, "/api/v1/profiles/"+escaped(profileRef)+"/bundle", nil, &bundle); err != nil {
		return "", err
	}
	return bundle.Bundle, nil
}

func (c *Client) CreateMemory(ctx context.Context, input core.CreateMemoryInput) (*core.Detail[core.Memory], error) {
	payload := map[string]any{"title": input.Title}
	if strings.TrimSpace(input.Scope) != "" {
		payload["scope"] = input.Scope
	}
	putOptional(payload, "body", input.Body)
	putOptional(payload, "project_ref", input.ProjectRef)
	putOptional(payload, "namespace", input.Namespace)
	putOptional(payload, "release", input.Release)
	putOptional(payload, "assignee", input.Assignee)
	putOptional(payload, "metadata", input.Metadata)
	var detail core.Detail[core.Memory]
	if err := c.post(ctx, "/api/v1/memories", payload, &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *Client) GetMemory(ctx context.Context, key string) (*core.Detail[core.Memory], error) {
	var detail core.Detail[core.Memory]
	if err := c.get(ctx, "/api/v1/memories/"+escaped(key), nil, &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *Client) ListMemories(ctx context.Context, filter core.ListFilter) (core.Page[core.Memory], error) {
	query, err := c.filterQuery(filter)
	if err != nil {
		return core.Page[core.Memory]{}, err
	}
	var page core.Page[core.Memory]
	if err := c.get(ctx, "/api/v1/memories", query, &page); err != nil {
		return core.Page[core.Memory]{}, err
	}
	return page, nil
}

// --- Enrichment ---

func (c *Client) CreateGoal(ctx context.Context, input core.CreateGoalInput) (*core.Detail[core.Goal], error) {
	payload := map[string]any{"title": input.Title}
	putOptional(payload, "body", input.Body)
	putOptional(payload, "namespace", input.Namespace)
	putOptional(payload, "release", input.Release)
	putOptional(payload, "assignee", input.Assignee)
	putOptional(payload, "metadata", input.Metadata)
	var detail core.Detail[core.Goal]
	if err := c.post(ctx, "/api/v1/goals", payload, &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *Client) GetGoal(ctx context.Context, key string) (*core.Detail[core.Goal], error) {
	var detail core.Detail[core.Goal]
	if err := c.get(ctx, "/api/v1/goals/"+escaped(key), nil, &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *Client) ListGoals(ctx context.Context, filter core.ListFilter) (core.Page[core.Goal], error) {
	query, err := c.filterQuery(filter)
	if err != nil {
		return core.Page[core.Goal]{}, err
	}
	var page core.Page[core.Goal]
	if err := c.get(ctx, "/api/v1/goals", query, &page); err != nil {
		return core.Page[core.Goal]{}, err
	}
	return page, nil
}

func (c *Client) AddTags(ctx context.Context, objectKey string, names []string) (*core.ObjectTags, error) {
	var tags core.ObjectTags
	if err := c.post(ctx, "/api/v1/objects/"+escaped(objectKey)+"/tags", map[string]any{"names": names}, &tags); err != nil {
		return nil, err
	}
	return &tags, nil
}

func (c *Client) RemoveTags(ctx context.Context, objectKey string, names []string) (*core.ObjectTags, error) {
	if len(names) == 0 {
		return nil, fmt.Errorf("at least one tag is required: %w", core.ErrInvalidInput)
	}
	var last core.ObjectTags
	for _, name := range names {
		var tags core.ObjectTags
		if err := c.delete(ctx, "/api/v1/objects/"+escaped(objectKey)+"/tags/"+escaped(name), &tags); err != nil {
			return nil, err
		}
		last = tags
	}
	return &last, nil
}

func (c *Client) ListObjectTags(ctx context.Context, objectKey string) (*core.ObjectTags, error) {
	var tags core.ObjectTags
	if err := c.get(ctx, "/api/v1/objects/"+escaped(objectKey)+"/tags", nil, &tags); err != nil {
		return nil, err
	}
	return &tags, nil
}

func (c *Client) ListTags(ctx context.Context) ([]core.TagUsage, error) {
	var usage []core.TagUsage
	if err := c.get(ctx, "/api/v1/tags", nil, &usage); err != nil {
		return nil, err
	}
	return usage, nil
}

func (c *Client) AddComment(ctx context.Context, input core.AddCommentInput) (*core.Comment, error) {
	var comment core.Comment
	if err := c.post(
		ctx,
		"/api/v1/objects/"+escaped(input.ObjectKey)+"/comments",
		map[string]any{"body": input.Body},
		&comment,
	); err != nil {
		return nil, err
	}
	return &comment, nil
}

func (c *Client) GetComment(ctx context.Context, key string) (*core.Comment, error) {
	var comment core.Comment
	if err := c.get(ctx, "/api/v1/comments/"+escaped(key), nil, &comment); err != nil {
		return nil, err
	}
	return &comment, nil
}

func (c *Client) ListComments(ctx context.Context, objectKey string) ([]core.Comment, error) {
	var comments []core.Comment
	if err := c.get(ctx, "/api/v1/objects/"+escaped(objectKey)+"/comments", nil, &comments); err != nil {
		return nil, err
	}
	return comments, nil
}

func (c *Client) UpdateComment(ctx context.Context, key string, body string) (*core.Comment, error) {
	var comment core.Comment
	if err := c.patch(ctx, "/api/v1/comments/"+escaped(key), nil, map[string]any{"body": body}, &comment); err != nil {
		return nil, err
	}
	return &comment, nil
}

func (c *Client) DeleteComment(ctx context.Context, key string) error {
	return c.delete(ctx, "/api/v1/comments/"+escaped(key), nil)
}

// --- Views, links and reports ---

func (c *Client) Expand(ctx context.Context, key string) (*core.ExpandedDetail[core.Object], error) {
	var detail core.ExpandedDetail[core.Object]
	if err := c.get(ctx, "/api/v1/objects/"+escaped(key)+"/expand", nil, &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

func (c *Client) Link(ctx context.Context, srcKey string, linkType core.LinkType, dstKey string) (*core.Link, error) {
	var link core.Link
	if err := c.post(
		ctx,
		"/api/v1/objects/"+escaped(srcKey)+"/links",
		map[string]any{"link_type": string(linkType), "dst_key": dstKey},
		&link,
	); err != nil {
		return nil, err
	}
	return &link, nil
}

func (c *Client) Unlink(ctx context.Context, srcKey string, linkType core.LinkType, dstKey string) error {
	return c.delete(
		ctx,
		"/api/v1/objects/"+escaped(srcKey)+"/links/"+escaped(string(linkType))+"/"+escaped(dstKey),
		nil,
	)
}

func (c *Client) Board(ctx context.Context, filter core.ListFilter) (*core.BoardView, error) {
	query, err := c.filterQuery(filter)
	if err != nil {
		return nil, err
	}
	var view core.BoardView
	if err := c.get(ctx, "/api/v1/board", query, &view); err != nil {
		return nil, err
	}
	return &view, nil
}

func (c *Client) ReviewQueue(ctx context.Context, assignee *string) ([]core.Task, error) {
	query := url.Values{}
	if assignee != nil {
		query.Set("assignee", *assignee)
	}
	var queue []core.Task
	if err := c.get(ctx, "/api/v1/review", query, &queue); err != nil {
		return nil, err
	}
	return queue, nil
}

func (c *Client) Search(ctx context.Context, queryText string, filter core.ListFilter) (core.Page[core.Object], error) {
	query, err := c.filterQuery(filter)
	if err != nil {
		return core.Page[core.Object]{}, err
	}
	query.Set("q", queryText)
	var page core.Page[core.Object]
	if err := c.get(ctx, "/api/v1/search", query, &page); err != nil {
		return core.Page[core.Object]{}, err
	}
	return page, nil
}

func (c *Client) Log(ctx context.Context, key *string, limit int) ([]core.Activity, error) {
	query := url.Values{}
	if key != nil {
		query.Set("key", *key)
	}
	if limit > 0 {
		query.Set("last", strconv.Itoa(limit))
	}
	var activities []core.Activity
	if err := c.get(ctx, "/api/v1/log", query, &activities); err != nil {
		return nil, err
	}
	return activities, nil
}

func (c *Client) BuildReport(ctx context.Context, input core.ReportInput) (*core.Report, error) {
	query := url.Values{}
	if strings.TrimSpace(input.SprintKey) != "" {
		query.Set("sprint", strings.TrimSpace(input.SprintKey))
	}
	if strings.TrimSpace(input.ProjectRef) != "" {
		query.Set("project", strings.TrimSpace(input.ProjectRef))
	}
	var report core.Report
	if err := c.get(ctx, "/api/v1/reports", query, &report); err != nil {
		return nil, err
	}
	return &report, nil
}
