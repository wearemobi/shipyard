package api

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/wearemobi/shipyard/internal/core"
)

type createWikiRequest struct {
	Slug       string  `json:"slug"`
	Title      string  `json:"title"`
	Body       *string `json:"body"`
	ProjectRef *string `json:"project_ref"`
	Namespace  *string `json:"namespace"`
	Release    *string `json:"release"`
	Assignee   *string `json:"assignee"`
	Metadata   *string `json:"metadata"`
}

type createSkillRequest struct {
	Slug       string  `json:"slug"`
	Title      string  `json:"title"`
	Body       *string `json:"body"`
	ProjectRef *string `json:"project_ref"`
	Namespace  *string `json:"namespace"`
	Release    *string `json:"release"`
	Assignee   *string `json:"assignee"`
	Metadata   *string `json:"metadata"`
}

type createProfileRequest struct {
	Slug       string  `json:"slug"`
	Title      string  `json:"title"`
	Role       *string `json:"role"`
	Body       *string `json:"body"`
	ProjectRef *string `json:"project_ref"`
	Namespace  *string `json:"namespace"`
	Release    *string `json:"release"`
	Assignee   *string `json:"assignee"`
	Metadata   *string `json:"metadata"`
}

type createMemoryRequest struct {
	Title      string  `json:"title"`
	Scope      string  `json:"scope"`
	Body       *string `json:"body"`
	ProjectRef *string `json:"project_ref"`
	Namespace  *string `json:"namespace"`
	Release    *string `json:"release"`
	Assignee   *string `json:"assignee"`
	Metadata   *string `json:"metadata"`
}

type profileSkillRequest struct {
	SkillRef string `json:"skill_ref"`
}

type profileBundleResponse struct {
	ProfileKey string `json:"profile_key"`
	Bundle     string `json:"bundle"`
}

func (s *Server) handleListWikis(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	filter, err := parseListFilter(r, app)
	if err != nil {
		writeFailure(w, err)
		return
	}
	page, err := app.ListWikis(r.Context(), filter)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, page)
}

func (s *Server) handleCreateWiki(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	var req createWikiRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.CreateWiki(r.Context(), core.CreateWikiInput{
		Slug:       req.Slug,
		Title:      req.Title,
		Body:       req.Body,
		ProjectRef: req.ProjectRef,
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

func (s *Server) handleGetWiki(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	detail, err := app.GetWiki(r.Context(), r.PathValue("key"))
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func (s *Server) handlePatchWiki(w http.ResponseWriter, r *http.Request) {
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
	detail, err := app.GetWiki(r.Context(), key)
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func (s *Server) handleListSkills(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	filter, err := parseListFilter(r, app)
	if err != nil {
		writeFailure(w, err)
		return
	}
	page, err := app.ListSkills(r.Context(), filter)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, page)
}

func (s *Server) handleCreateSkill(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	var req createSkillRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.CreateSkill(r.Context(), core.CreateSkillInput{
		Slug:       req.Slug,
		Title:      req.Title,
		Body:       req.Body,
		ProjectRef: req.ProjectRef,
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

func (s *Server) handleGetSkill(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	detail, err := app.GetSkill(r.Context(), r.PathValue("key"))
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func (s *Server) handlePatchSkill(w http.ResponseWriter, r *http.Request) {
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
	detail, err := app.GetSkill(r.Context(), key)
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func (s *Server) handleListProfiles(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	filter, err := parseListFilter(r, app)
	if err != nil {
		writeFailure(w, err)
		return
	}
	page, err := app.ListProfiles(r.Context(), filter)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, page)
}

func (s *Server) handleCreateProfile(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	var req createProfileRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.CreateProfile(r.Context(), core.CreateProfileInput{
		Slug:       req.Slug,
		Title:      req.Title,
		Role:       req.Role,
		Body:       req.Body,
		ProjectRef: req.ProjectRef,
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

func (s *Server) handleGetProfile(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	detail, err := app.GetProfile(r.Context(), r.PathValue("key"))
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func (s *Server) handlePatchProfile(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	key := r.PathValue("key")
	raw, err := decodePatchMap(
		w, r,
		"title", "status", "namespace", "release", "assignee", "metadata",
		"body", "content_type", "role",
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
	if value, present := raw["role"]; present {
		parsed, err := parseRawString(value, true)
		if err != nil {
			writeFailure(w, fmt.Errorf("role: %w", err))
			return
		}
		input.Role = parsed
	}
	if _, err := app.UpdateObject(r.Context(), input); err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.GetProfile(r.Context(), key)
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func (s *Server) handleAddProfileSkill(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	var req profileSkillRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.AddSkillToProfile(r.Context(), r.PathValue("key"), req.SkillRef)
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func (s *Server) handleRemoveProfileSkill(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	detail, err := app.RemoveSkillFromProfile(r.Context(), r.PathValue("key"), r.PathValue("skillRef"))
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func (s *Server) handleProfileBundle(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	key := r.PathValue("key")
	bundle, err := app.RenderProfileBundle(r.Context(), key)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, profileBundleResponse{ProfileKey: key, Bundle: bundle})
}

func (s *Server) handleListMemories(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	filter, err := parseListFilter(r, app)
	if err != nil {
		writeFailure(w, err)
		return
	}
	if scope := optionalQueryString(r, "scope"); scope != nil {
		filter.Scope = scope
	}
	page, err := app.ListMemories(r.Context(), filter)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, page)
}

func (s *Server) handleCreateMemory(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	var req createMemoryRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.CreateMemory(r.Context(), core.CreateMemoryInput{
		Title:      req.Title,
		Scope:      req.Scope,
		Body:       req.Body,
		ProjectRef: req.ProjectRef,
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

func (s *Server) handleGetMemory(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	detail, err := app.GetMemory(r.Context(), r.PathValue("key"))
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func (s *Server) handlePatchMemory(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	key := r.PathValue("key")
	raw, err := decodePatchMap(
		w, r,
		"title", "status", "namespace", "release", "assignee", "metadata",
		"body", "content_type", "scope",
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
	if value, present := raw["scope"]; present {
		parsed, err := parseRawString(value, false)
		if err != nil {
			writeFailure(w, fmt.Errorf("scope: %w", err))
			return
		}
		if strings.TrimSpace(*parsed) == "" {
			writeFailure(w, fmt.Errorf("scope: empty value: %w", core.ErrInvalidInput))
			return
		}
		input.Scope = parsed
	}
	if _, err := app.UpdateObject(r.Context(), input); err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.GetMemory(r.Context(), key)
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}
