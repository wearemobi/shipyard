package api

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/wearemobi/shipyard/internal/core"
	"github.com/wearemobi/shipyard/internal/wire"
)

type statusResponse struct {
	Status string `json:"status"`
}

type infoResponse struct {
	Name       string `json:"name"`
	APIVersion string `json:"api_version"`
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeData(w, http.StatusOK, statusResponse{Status: "ok"})
}

func (s *Server) handleReady(w http.ResponseWriter, _ *http.Request) {
	writeData(w, http.StatusOK, statusResponse{Status: "ready"})
}

func (s *Server) handleInfo(w http.ResponseWriter, _ *http.Request) {
	writeData(w, http.StatusOK, infoResponse{Name: "shipyard", APIVersion: "v1"})
}

func (s *Server) handleBoard(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	filter, err := parseListFilter(r, app)
	if err != nil {
		writeFailure(w, err)
		return
	}
	view, err := app.Board(r.Context(), filter)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, *view)
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if query == "" {
		writeFailure(w, fmt.Errorf("search: q is required: %w", core.ErrInvalidInput))
		return
	}
	filter, err := parseListFilter(r, app)
	if err != nil {
		writeFailure(w, err)
		return
	}
	page, err := app.Search(r.Context(), query, filter)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, page)
}

func (s *Server) handleLog(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	last, err := parseLastQuery(r)
	if err != nil {
		writeFailure(w, err)
		return
	}
	var keyPtr *string
	if key := strings.TrimSpace(r.URL.Query().Get("key")); key != "" {
		keyPtr = &key
	}
	activities, err := app.Log(r.Context(), keyPtr, last)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, activities)
}

func (s *Server) handleReview(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	var assignee *string
	if value := strings.TrimSpace(r.URL.Query().Get("assignee")); value != "" {
		assignee = &value
	}
	queue, err := app.ReviewQueue(r.Context(), assignee)
	if err != nil {
		writeFailure(w, err)
		return
	}
	if queue == nil {
		queue = []core.Task{}
	}
	writeData(w, http.StatusOK, queue)
}

func (s *Server) handleNotFound(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusNotFound, wire.Response[struct{}]{
		OK:    false,
		Error: &wire.ErrorBody{Code: "NOT_FOUND", Message: "route not found"},
	})
}
