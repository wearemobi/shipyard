package api

import (
	"net/http"

	"github.com/wearemobi/shipyard/internal/core"
)

type createGoalRequest struct {
	Title     string  `json:"title"`
	Body      *string `json:"body"`
	Namespace *string `json:"namespace"`
	Release   *string `json:"release"`
	Assignee  *string `json:"assignee"`
	Metadata  *string `json:"metadata"`
}

type objectTagsRequest struct {
	Names []string `json:"names"`
}

type commentBodyRequest struct {
	Body string `json:"body"`
}

type commentDeletedResponse struct {
	Key     string `json:"key"`
	Deleted bool   `json:"deleted"`
}

func (s *Server) handleListGoals(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	filter, err := parseListFilter(r, app)
	if err != nil {
		writeFailure(w, err)
		return
	}
	page, err := app.ListGoals(r.Context(), filter)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, page)
}

func (s *Server) handleCreateGoal(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	var req createGoalRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeFailure(w, err)
		return
	}
	detail, err := app.CreateGoal(r.Context(), core.CreateGoalInput{
		Title:     req.Title,
		Body:      req.Body,
		Namespace: req.Namespace,
		Release:   req.Release,
		Assignee:  req.Assignee,
		Metadata:  req.Metadata,
	})
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusCreated, *detail)
}

func (s *Server) handleGetGoal(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	detail, err := app.GetGoal(r.Context(), r.PathValue("key"))
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func (s *Server) handlePatchGoal(w http.ResponseWriter, r *http.Request) {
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
	detail, err := app.GetGoal(r.Context(), key)
	if err != nil {
		writeFailure(w, err)
		return
	}
	setETag(w, detail.Item.Version)
	writeData(w, http.StatusOK, *detail)
}

func (s *Server) handleListTags(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	usage, err := app.ListTags(r.Context())
	if err != nil {
		writeFailure(w, err)
		return
	}
	if usage == nil {
		usage = []core.TagUsage{}
	}
	writeData(w, http.StatusOK, usage)
}

func (s *Server) handleObjectTags(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	tags, err := app.ListObjectTags(r.Context(), r.PathValue("key"))
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, *tags)
}

func (s *Server) handleAddObjectTags(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	var req objectTagsRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeFailure(w, err)
		return
	}
	tags, err := app.AddTags(r.Context(), r.PathValue("key"), req.Names)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, *tags)
}

func (s *Server) handleRemoveObjectTag(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	tags, err := app.RemoveTags(r.Context(), r.PathValue("key"), []string{r.PathValue("name")})
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, *tags)
}

func (s *Server) handleObjectComments(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	comments, err := app.ListComments(r.Context(), r.PathValue("key"))
	if err != nil {
		writeFailure(w, err)
		return
	}
	if comments == nil {
		comments = []core.Comment{}
	}
	writeData(w, http.StatusOK, comments)
}

func (s *Server) handleAddObjectComment(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	var req commentBodyRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeFailure(w, err)
		return
	}
	comment, err := app.AddComment(r.Context(), core.AddCommentInput{
		ObjectKey: r.PathValue("key"),
		Body:      req.Body,
	})
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusCreated, *comment)
}

func (s *Server) handleGetComment(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	comment, err := app.GetComment(r.Context(), r.PathValue("commentKey"))
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, *comment)
}

func (s *Server) handleUpdateComment(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	var req commentBodyRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeFailure(w, err)
		return
	}
	comment, err := app.UpdateComment(r.Context(), r.PathValue("commentKey"), req.Body)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, *comment)
}

func (s *Server) handleDeleteComment(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	key := r.PathValue("commentKey")
	if err := app.DeleteComment(r.Context(), key); err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, commentDeletedResponse{Key: key, Deleted: true})
}
