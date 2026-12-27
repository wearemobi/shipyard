package api

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/wearemobi/shipyard/internal/core"
)

type createTestcaseRequest struct {
	Title      string            `json:"title"`
	Mode       core.TestcaseMode `json:"mode"`
	SpecKey    *string           `json:"spec_key"`
	ProjectRef *string           `json:"project_ref"`
	Body       *string           `json:"body"`
	Namespace  *string           `json:"namespace"`
	Release    *string           `json:"release"`
	Metadata   *string           `json:"metadata"`
}

type createTestsuiteRequest struct {
	Title      string  `json:"title"`
	SpecKey    *string `json:"spec_key"`
	ProjectRef *string `json:"project_ref"`
	Body       *string `json:"body"`
	Namespace  *string `json:"namespace"`
	Release    *string `json:"release"`
	Metadata   *string `json:"metadata"`
}

type suiteCaseRequest struct {
	CaseKey string `json:"case_key"`
}

type createTestrunRequest struct {
	Title     string  `json:"title"`
	SuiteKey  *string `json:"suite_key"`
	SprintKey *string `json:"sprint_key"`
	Release   *string `json:"release"`
	CommitSHA *string `json:"commit_sha"`
	Executor  *string `json:"executor"`
	Notes     *string `json:"notes"`
}

type recordTestrunResultRequest struct {
	CaseKey string                `json:"case_key"`
	Status  core.TestResultStatus `json:"status"`
	Notes   *string               `json:"notes"`
}

type completeTestrunRequest struct {
	Aborted bool `json:"aborted"`
}

func optionalQueryString(r *http.Request, key string) *string {
	query := r.URL.Query()
	if !query.Has(key) {
		return nil
	}
	trimmed := strings.TrimSpace(query.Get(key))
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func (s *Server) handleListTestcases(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	filter, err := parseListFilter(r, app)
	if err != nil {
		writeFailure(w, err)
		return
	}
	if mode := optionalQueryString(r, "mode"); mode != nil {
		value := core.TestcaseMode(*mode)
		filter.Mode = &value
	}
	page, err := app.ListTestcases(r.Context(), filter)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, page)
}

func (s *Server) handleCreateTestcase(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	var req createTestcaseRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.CreateTestcase(r.Context(), core.CreateTestcaseInput{
		SpecKey:    req.SpecKey,
		ProjectRef: req.ProjectRef,
		Title:      req.Title,
		Mode:       req.Mode,
		Body:       req.Body,
		Namespace:  req.Namespace,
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

func (s *Server) handleGetTestcase(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	detail, err := app.GetTestcase(r.Context(), r.PathValue("key"))
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func (s *Server) handlePatchTestcase(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	key := r.PathValue("key")
	raw, err := decodePatchMap(
		w, r,
		"title", "status", "namespace", "release", "assignee", "metadata",
		"body", "content_type", "mode",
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
	if value, present := raw["mode"]; present {
		parsed, err := parseRawString(value, false)
		if err != nil {
			writeFailure(w, fmt.Errorf("mode: %w", err))
			return
		}
		mode := core.TestcaseMode(*parsed)
		input.Mode = &mode
	}
	if _, err := app.UpdateObject(r.Context(), input); err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.GetTestcase(r.Context(), key)
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func (s *Server) handleListTestsuites(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	filter, err := parseListFilter(r, app)
	if err != nil {
		writeFailure(w, err)
		return
	}
	page, err := app.ListTestsuites(r.Context(), filter)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, page)
}

func (s *Server) handleCreateTestsuite(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	var req createTestsuiteRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.CreateTestsuite(r.Context(), core.CreateTestsuiteInput{
		SpecKey:    req.SpecKey,
		ProjectRef: req.ProjectRef,
		Title:      req.Title,
		Body:       req.Body,
		Namespace:  req.Namespace,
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

func (s *Server) handleGetTestsuite(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	detail, err := app.GetTestsuite(r.Context(), r.PathValue("key"))
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func (s *Server) handlePatchTestsuite(w http.ResponseWriter, r *http.Request) {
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
	if _, err := app.UpdateObject(r.Context(), input); err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.GetTestsuite(r.Context(), key)
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func (s *Server) handleAddSuiteCase(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	var req suiteCaseRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeFailure(w, err)
		return
	}
	key := r.PathValue("key")
	if err := app.AddTestcaseToSuite(r.Context(), key, req.CaseKey); err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.GetTestsuite(r.Context(), key)
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func (s *Server) handleRemoveSuiteCase(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	key := r.PathValue("key")
	if err := app.RemoveTestcaseFromSuite(r.Context(), key, r.PathValue("caseKey")); err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.GetTestsuite(r.Context(), key)
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func parseTestrunFilter(r *http.Request, app *core.App) (core.TestrunFilter, error) {
	query := r.URL.Query()
	filter := core.TestrunFilter{
		Release: optionalQueryString(r, "release"),
	}
	if ref := optionalQueryString(r, "sprint"); ref != nil {
		sprint, err := app.GetSprint(r.Context(), *ref)
		if err != nil {
			return core.TestrunFilter{}, fmt.Errorf("resolve sprint %q: %w", *ref, err)
		}
		filter.SprintOID = &sprint.Item.ID
	}
	if ref := optionalQueryString(r, "suite"); ref != nil {
		suite, err := app.GetTestsuite(r.Context(), *ref)
		if err != nil {
			return core.TestrunFilter{}, fmt.Errorf("resolve testsuite %q: %w", *ref, err)
		}
		filter.SuiteOID = &suite.Item.ID
	}
	if status := optionalQueryString(r, "status"); status != nil {
		value := core.TestrunStatus(*status)
		filter.Status = &value
	}
	if query.Has("limit") {
		raw := strings.TrimSpace(query.Get("limit"))
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 {
			return core.TestrunFilter{}, fmt.Errorf("invalid limit %q: %w", raw, core.ErrInvalidInput)
		}
		filter.Limit = value
	}
	if query.Has("offset") {
		raw := strings.TrimSpace(query.Get("offset"))
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 {
			return core.TestrunFilter{}, fmt.Errorf("invalid offset %q: %w", raw, core.ErrInvalidInput)
		}
		filter.Offset = value
	}
	return filter, nil
}

func (s *Server) handleListTestruns(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	filter, err := parseTestrunFilter(r, app)
	if err != nil {
		writeFailure(w, err)
		return
	}
	page, err := app.ListTestruns(r.Context(), filter)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, page)
}

func (s *Server) handleCreateTestrun(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	var req createTestrunRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeFailure(w, err)
		return
	}
	run, err := app.CreateTestrun(r.Context(), core.CreateTestrunInput{
		Title:     req.Title,
		SuiteKey:  req.SuiteKey,
		SprintKey: req.SprintKey,
		Release:   req.Release,
		CommitSHA: req.CommitSHA,
		Executor:  req.Executor,
		Notes:     req.Notes,
	})
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusCreated, *run)
}

func (s *Server) handleGetTestrun(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	detail, err := app.GetTestrun(r.Context(), r.PathValue("key"))
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, *detail)
}

func (s *Server) handleRecordTestrunResult(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	var req recordTestrunResultRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeFailure(w, err)
		return
	}
	result, err := app.RecordTestrunResult(r.Context(), core.RecordTestrunResultInput{
		RunKey:  r.PathValue("key"),
		CaseKey: req.CaseKey,
		Status:  req.Status,
		Notes:   req.Notes,
	})
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusCreated, *result)
}

func (s *Server) handleCompleteTestrun(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	var req completeTestrunRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.CompleteTestrun(r.Context(), r.PathValue("key"), req.Aborted)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, *detail)
}
