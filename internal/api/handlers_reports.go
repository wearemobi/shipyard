package api

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/wearemobi/shipyard/internal/core"
)

func (s *Server) handleReport(w http.ResponseWriter, r *http.Request) {
	app, ok := s.requestApp(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	sprintKey := strings.TrimSpace(query.Get("sprint"))
	projectRef := strings.TrimSpace(query.Get("project"))
	if sprintKey == "" && projectRef == "" {
		writeFailure(w, fmt.Errorf("report: at least one of sprint or project is required: %w", core.ErrInvalidInput))
		return
	}
	report, err := app.BuildReport(r.Context(), core.ReportInput{
		SprintKey:  sprintKey,
		ProjectRef: projectRef,
	})
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeData(w, http.StatusOK, *report)
}
