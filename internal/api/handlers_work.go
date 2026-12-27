package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/wearemobi/shipyard/internal/core"
)

type createProjectRequest struct {
	Slug      string  `json:"slug"`
	Title     string  `json:"title"`
	Namespace *string `json:"namespace"`
	RepoURL   *string `json:"repo_url"`
	Metadata  *string `json:"metadata"`
}

type createIssueRequest struct {
	ProjectRef string         `json:"project_ref"`
	IssueType  core.IssueType `json:"issue_type"`
	Title      string         `json:"title"`
	Body       *string        `json:"body"`
	Namespace  *string        `json:"namespace"`
	Release    *string        `json:"release"`
	Assignee   *string        `json:"assignee"`
	SprintKey  *string        `json:"sprint_key"`
	Metadata   *string        `json:"metadata"`
}

type createSpecRequest struct {
	Title      string  `json:"title"`
	IssueKey   *string `json:"issue_key"`
	ProjectRef *string `json:"project_ref"`
	Body       *string `json:"body"`
	Namespace  *string `json:"namespace"`
	Release    *string `json:"release"`
	Assignee   *string `json:"assignee"`
	Metadata   *string `json:"metadata"`
}

type createTaskRequest struct {
	TaskType    core.TaskType `json:"task_type"`
	Title       string        `json:"title"`
	SpecKey     *string       `json:"spec_key"`
	IssueKey    *string       `json:"issue_key"`
	ProjectRef  *string       `json:"project_ref"`
	Body        *string       `json:"body"`
	ExternalRef *string       `json:"external_ref"`
	Assignee    *string       `json:"assignee"`
	SprintKey   *string       `json:"sprint_key"`
	Metadata    *string       `json:"metadata"`
}

type createSprintRequest struct {
	Title      string  `json:"title"`
	Goal       string  `json:"goal"`
	Acceptance *string `json:"acceptance"`
	StartsAt   *string `json:"starts_at"`
	EndsAt     *string `json:"ends_at"`
	Release    *string `json:"release"`
	Metadata   *string `json:"metadata"`
}

func (s *Server) requestApp(w http.ResponseWriter, r *http.Request) (*core.App, bool) {
	app, err := s.app(r)
	if err != nil {
		writeFailure(w, err)
		return nil, false
	}
	return app, true
}

func (s *Server) handleListProjects(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	filter, err := parseListFilter(r, app)
	if err != nil {
		writeFailure(w, err)
		return
	}
	page, err := app.ListProjectsPage(r.Context(), filter)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, page)
}

func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	var req createProjectRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeFailure(w, err)
		return
	}
	project, err := app.CreateProject(r.Context(), core.CreateProjectInput{
		Slug:      req.Slug,
		Title:     req.Title,
		Namespace: req.Namespace,
		RepoURL:   req.RepoURL,
		Metadata:  req.Metadata,
	})
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, project.Version)
	writeData(w, http.StatusCreated, core.Detail[core.Project]{Item: *project})
}

func (s *Server) handleGetProject(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	detail, err := app.GetProject(r.Context(), r.PathValue("key"))
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func (s *Server) handlePatchProject(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	key := r.PathValue("key")
	raw, err := decodePatchMap(
		w, r,
		"title", "status", "namespace", "release", "assignee", "metadata",
		"body", "content_type", "repo_url",
	)
	if err != nil {
		writeFailure(w, err)
		return
	}
	expected, err := expectedVersion(r)
	if err != nil {
		writeFailure(w, err)
		return
	}
	input, err := buildBaseUpdateInput(key, raw, expected)
	if err != nil {
		writeFailure(w, err)
		return
	}
	if value, present := raw["repo_url"]; present {
		parsed, err := parseRawString(value, true)
		if err != nil {
			writeFailure(w, fmt.Errorf("repo_url: %w", err))
			return
		}
		input.RepoURL = parsed
	}
	if _, err := app.UpdateObject(r.Context(), input); err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.GetProject(r.Context(), key)
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func (s *Server) handleListIssues(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	filter, err := parseListFilter(r, app)
	if err != nil {
		writeFailure(w, err)
		return
	}
	page, err := app.ListIssues(r.Context(), filter)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, page)
}

func (s *Server) handleCreateIssue(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	var req createIssueRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.CreateIssue(r.Context(), core.CreateIssueInput{
		ProjectRef: req.ProjectRef,
		IssueType:  req.IssueType,
		Title:      req.Title,
		Body:       req.Body,
		Namespace:  req.Namespace,
		Release:    req.Release,
		Assignee:   req.Assignee,
		SprintKey:  req.SprintKey,
		Metadata:   req.Metadata,
	})
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusCreated, *detail)
}

func (s *Server) handleGetIssue(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	version, err := optionalVersionFromQuery(r)
	if err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.GetIssue(r.Context(), r.PathValue("key"), version)
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func (s *Server) handlePatchIssue(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	key := r.PathValue("key")
	raw, err := decodePatchMap(
		w, r,
		"title", "status", "namespace", "release", "assignee", "metadata",
		"body", "content_type", "issue_type",
	)
	if err != nil {
		writeFailure(w, err)
		return
	}
	expected, err := expectedVersion(r)
	if err != nil {
		writeFailure(w, err)
		return
	}
	input, err := buildBaseUpdateInput(key, raw, expected)
	if err != nil {
		writeFailure(w, err)
		return
	}
	if value, present := raw["issue_type"]; present {
		parsed, err := parseRawString(value, false)
		if err != nil {
			writeFailure(w, fmt.Errorf("issue_type: %w", err))
			return
		}
		issueType := core.IssueType(*parsed)
		input.IssueType = &issueType
	}
	if _, err := app.UpdateObject(r.Context(), input); err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.GetIssue(r.Context(), key, nil)
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func (s *Server) handleListSpecs(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	filter, err := parseListFilter(r, app)
	if err != nil {
		writeFailure(w, err)
		return
	}
	specType := core.TypeSpec
	filter.Type = &specType
	page, err := app.ListObjects(r.Context(), filter)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, page)
}

func (s *Server) handleCreateSpec(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	var req createSpecRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.CreateSpec(r.Context(), core.CreateSpecInput{
		IssueKey:   req.IssueKey,
		ProjectRef: req.ProjectRef,
		Title:      req.Title,
		Body:       req.Body,
		Namespace:  req.Namespace,
		Release:    req.Release,
		Assignee:   req.Assignee,
		Metadata:   req.Metadata,
	})
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusCreated, *detail)
}

func (s *Server) handleGetSpec(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	version, err := optionalVersionFromQuery(r)
	if err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.GetObject(r.Context(), r.PathValue("key"), version)
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func (s *Server) handlePatchSpec(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	key := r.PathValue("key")
	raw, err := decodePatchMap(
		w, r,
		"title", "status", "namespace", "release", "assignee", "metadata",
		"body", "content_type",
	)
	if err != nil {
		writeFailure(w, err)
		return
	}
	expected, err := expectedVersion(r)
	if err != nil {
		writeFailure(w, err)
		return
	}
	input, err := buildBaseUpdateInput(key, raw, expected)
	if err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.UpdateObject(r.Context(), input)
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	filter, err := parseListFilter(r, app)
	if err != nil {
		writeFailure(w, err)
		return
	}
	taskType, err := parseTaskType(r)
	if err != nil {
		writeFailure(w, err)
		return
	}
	page, err := app.ListTasks(r.Context(), filter, taskType)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, page)
}

func (s *Server) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	var req createTaskRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.CreateTask(r.Context(), core.CreateTaskInput{
		SpecKey:     req.SpecKey,
		IssueKey:    req.IssueKey,
		ProjectRef:  req.ProjectRef,
		TaskType:    req.TaskType,
		Title:       req.Title,
		Body:        req.Body,
		ExternalRef: req.ExternalRef,
		Assignee:    req.Assignee,
		SprintKey:   req.SprintKey,
		Metadata:    req.Metadata,
	})
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusCreated, *detail)
}

func (s *Server) handleGetTask(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	version, err := optionalVersionFromQuery(r)
	if err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.GetTask(r.Context(), r.PathValue("key"), version)
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func (s *Server) handlePatchTask(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	key := r.PathValue("key")
	raw, err := decodePatchMap(
		w, r,
		"title", "status", "namespace", "release", "assignee", "metadata",
		"body", "content_type", "external_ref",
	)
	if err != nil {
		writeFailure(w, err)
		return
	}
	expected, err := expectedVersion(r)
	if err != nil {
		writeFailure(w, err)
		return
	}
	input, err := buildBaseUpdateInput(key, raw, expected)
	if err != nil {
		writeFailure(w, err)
		return
	}
	if value, present := raw["external_ref"]; present {
		parsed, err := parseRawString(value, true)
		if err != nil {
			writeFailure(w, fmt.Errorf("external_ref: %w", err))
			return
		}
		input.ExternalRef = parsed
	}
	if _, err := app.UpdateObject(r.Context(), input); err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.GetTask(r.Context(), key, nil)
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func (s *Server) handleClaimTask(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	task, err := app.ClaimTask(r.Context(), r.PathValue("key"))
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, task.Version)
	writeData(w, http.StatusOK, *task)
}

func (s *Server) handleReleaseTask(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	task, err := app.ReleaseTask(r.Context(), r.PathValue("key"))
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, task.Version)
	writeData(w, http.StatusOK, *task)
}

func (s *Server) handleListSprints(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	filter, err := parseListFilter(r, app)
	if err != nil {
		writeFailure(w, err)
		return
	}
	page, err := app.ListSprintsPage(r.Context(), filter)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, page)
}

func (s *Server) handleCreateSprint(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	var req createSprintRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.CreateSprint(r.Context(), core.CreateSprintInput{
		Title:      req.Title,
		Goal:       req.Goal,
		Acceptance: req.Acceptance,
		StartsAt:   req.StartsAt,
		EndsAt:     req.EndsAt,
		Release:    req.Release,
		Metadata:   req.Metadata,
	})
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusCreated, *detail)
}

func (s *Server) handleGetSprint(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	detail, err := app.GetSprint(r.Context(), r.PathValue("key"))
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func (s *Server) handlePatchSprint(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	key := r.PathValue("key")
	raw, err := decodePatchMap(
		w, r,
		"title", "status", "namespace", "release", "assignee", "metadata",
		"body", "content_type", "goal", "acceptance", "starts_at", "ends_at",
	)
	if err != nil {
		writeFailure(w, err)
		return
	}
	expected, err := expectedVersion(r)
	if err != nil {
		writeFailure(w, err)
		return
	}
	input, err := buildBaseUpdateInput(key, raw, expected)
	if err != nil {
		writeFailure(w, err)
		return
	}
	if value, present := raw["goal"]; present {
		parsed, err := parseRawString(value, false)
		if err != nil {
			writeFailure(w, fmt.Errorf("goal: %w", err))
			return
		}
		input.Goal = parsed
	}
	if value, present := raw["acceptance"]; present {
		parsed, err := parseRawString(value, true)
		if err != nil {
			writeFailure(w, fmt.Errorf("acceptance: %w", err))
			return
		}
		input.Acceptance = parsed
	}
	if value, present := raw["starts_at"]; present {
		parsed, err := parseRawString(value, true)
		if err != nil {
			writeFailure(w, fmt.Errorf("starts_at: %w", err))
			return
		}
		input.StartsAt = parsed
	}
	if value, present := raw["ends_at"]; present {
		parsed, err := parseRawString(value, true)
		if err != nil {
			writeFailure(w, fmt.Errorf("ends_at: %w", err))
			return
		}
		input.EndsAt = parsed
	}
	if _, err := app.UpdateObject(r.Context(), input); err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.GetSprint(r.Context(), key)
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func decodePatchMap(w http.ResponseWriter, r *http.Request, allowed ...string) (map[string]json.RawMessage, error) {
	var raw map[string]json.RawMessage
	if err := decodeJSON(w, r, &raw); err != nil {
		return nil, err
	}
	if raw == nil {
		return nil, fmt.Errorf("request body must be a JSON object: %w", core.ErrInvalidInput)
	}
	for key := range raw {
		found := false
		for _, candidate := range allowed {
			if key == candidate {
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("unknown field %q: %w", key, core.ErrInvalidInput)
		}
	}
	return raw, nil
}

func buildBaseUpdateInput(key string, raw map[string]json.RawMessage, expected *int) (core.UpdateObjectInput, error) {
	input := core.UpdateObjectInput{Key: key, ExpectedVersion: expected}
	var err error
	if input.Title, err = parsePatchString(raw, "title", false); err != nil {
		return core.UpdateObjectInput{}, err
	}
	if input.Status, err = parsePatchString(raw, "status", false); err != nil {
		return core.UpdateObjectInput{}, err
	}
	if input.Namespace, err = parsePatchString(raw, "namespace", true); err != nil {
		return core.UpdateObjectInput{}, err
	}
	if input.Release, err = parsePatchString(raw, "release", true); err != nil {
		return core.UpdateObjectInput{}, err
	}
	if input.Assignee, err = parsePatchString(raw, "assignee", true); err != nil {
		return core.UpdateObjectInput{}, err
	}
	if input.Metadata, err = parsePatchString(raw, "metadata", true); err != nil {
		return core.UpdateObjectInput{}, err
	}
	if value, present := raw["body"]; present {
		parsed, err := parseRawString(value, false)
		if err != nil {
			return core.UpdateObjectInput{}, fmt.Errorf("body: %w", err)
		}
		input.Body = parsed
	}
	if value, present := raw["content_type"]; present {
		parsed, err := parseRawString(value, false)
		if err != nil {
			return core.UpdateObjectInput{}, fmt.Errorf("content_type: %w", err)
		}
		contentType := core.ContentType(*parsed)
		input.ContentType = &contentType
	}
	return input, nil
}

func parsePatchString(raw map[string]json.RawMessage, field string, clearable bool) (*string, error) {
	value, present := raw[field]
	if !present {
		return nil, nil
	}
	parsed, err := parseRawString(value, clearable)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	return parsed, nil
}

func parseRawString(raw json.RawMessage, clearable bool) (*string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("empty JSON value: %w", core.ErrInvalidInput)
	}
	if bytes.Equal(trimmed, []byte("null")) {
		if !clearable {
			return nil, fmt.Errorf("field cannot be null: %w", core.ErrInvalidInput)
		}
		empty := ""
		return &empty, nil
	}
	var value string
	if err := json.Unmarshal(trimmed, &value); err != nil {
		return nil, fmt.Errorf("field must be a string: %w", core.ErrInvalidInput)
	}
	return &value, nil
}
