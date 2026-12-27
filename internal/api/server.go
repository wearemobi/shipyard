package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/wearemobi/shipyard/internal/core"
	"github.com/wearemobi/shipyard/internal/wire"
)

const maxBodyBytes = 1 << 20

// Option configures the API server.
type Option func(*Server) error

// WithInsecureActor allows X-Shipyard-User to override the configured actor
// (local development only; never expose publicly).
func WithInsecureActor(enabled bool) Option {
	return func(server *Server) error {
		server.insecureActor = enabled
		return nil
	}
}

type statusError struct {
	status  int
	code    string
	message string
	err     error
}

func (e *statusError) Error() string { return e.message }
func (e *statusError) Unwrap() error { return e.err }

// Server is the HTTP/JSON adapter over core.App.
type Server struct {
	store         core.Store
	auth          Authenticator
	insecureActor bool
	mux           *http.ServeMux
}

// New builds an HTTP API server for one workspace store.
func New(store core.Store, auth Authenticator, opts ...Option) (*Server, error) {
	if store == nil {
		return nil, fmt.Errorf("api server: nil store: %w", core.ErrInvalidInput)
	}
	if auth == nil {
		return nil, fmt.Errorf("api server: nil authenticator: %w", core.ErrInvalidInput)
	}
	server := &Server{
		store: store,
		auth:  auth,
		mux:   http.NewServeMux(),
	}
	for _, opt := range opts {
		if opt == nil {
			return nil, fmt.Errorf("api server: nil option: %w", core.ErrInvalidInput)
		}
		if err := opt(server); err != nil {
			return nil, fmt.Errorf("api server option: %w", err)
		}
	}
	server.registerRoutes()
	return server, nil
}

// Handler returns the HTTP handler tree.
func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) app(r *http.Request) (*core.App, error) {
	principal, err := s.principal(r)
	if err != nil {
		return nil, err
	}
	app, err := core.New(s.store, core.WithUserContext(core.UserContext{User: principal.Handle}))
	if err != nil {
		return nil, fmt.Errorf("build request app: %w", err)
	}
	return app, nil
}

func (s *Server) principal(r *http.Request) (Principal, error) {
	if s.insecureActor {
		if header := strings.TrimSpace(r.Header.Get("X-Shipyard-User")); header != "" {
			return Principal{Handle: header}, nil
		}
	}
	principal, err := s.auth.Authenticate(r.Context(), r)
	if err != nil {
		if errors.Is(err, core.ErrInvalidInput) {
			return Principal{}, &statusError{
				status:  http.StatusUnauthorized,
				code:    "UNAUTHORIZED",
				message: "authentication failed",
				err:     err,
			}
		}
		return Principal{}, err
	}
	return principal, nil
}

func (s *Server) registerRoutes() {
	mux := s.mux

	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /readyz", s.handleReady)
	mux.HandleFunc("GET /api/v1/info", s.handleInfo)

	mux.HandleFunc("GET /api/v1/projects", s.handleListProjects)
	mux.HandleFunc("POST /api/v1/projects", s.handleCreateProject)
	mux.HandleFunc("GET /api/v1/projects/{key}", s.handleGetProject)
	mux.HandleFunc("PATCH /api/v1/projects/{key}", s.handlePatchProject)

	mux.HandleFunc("GET /api/v1/issues", s.handleListIssues)
	mux.HandleFunc("POST /api/v1/issues", s.handleCreateIssue)
	mux.HandleFunc("GET /api/v1/issues/{key}", s.handleGetIssue)
	mux.HandleFunc("PATCH /api/v1/issues/{key}", s.handlePatchIssue)

	mux.HandleFunc("GET /api/v1/specs", s.handleListSpecs)
	mux.HandleFunc("POST /api/v1/specs", s.handleCreateSpec)
	mux.HandleFunc("GET /api/v1/specs/{key}", s.handleGetSpec)
	mux.HandleFunc("PATCH /api/v1/specs/{key}", s.handlePatchSpec)

	mux.HandleFunc("GET /api/v1/tasks", s.handleListTasks)
	mux.HandleFunc("POST /api/v1/tasks", s.handleCreateTask)
	mux.HandleFunc("GET /api/v1/tasks/{key}", s.handleGetTask)
	mux.HandleFunc("PATCH /api/v1/tasks/{key}", s.handlePatchTask)
	mux.HandleFunc("POST /api/v1/tasks/{key}/claim", s.handleClaimTask)
	mux.HandleFunc("POST /api/v1/tasks/{key}/release", s.handleReleaseTask)

	mux.HandleFunc("GET /api/v1/sprints", s.handleListSprints)
	mux.HandleFunc("POST /api/v1/sprints", s.handleCreateSprint)
	mux.HandleFunc("GET /api/v1/sprints/{key}", s.handleGetSprint)
	mux.HandleFunc("PATCH /api/v1/sprints/{key}", s.handlePatchSprint)

	mux.HandleFunc("GET /api/v1/objects/{key}", s.handleObjectGet)
	mux.HandleFunc("GET /api/v1/objects/{key}/log", s.handleObjectLog)
	mux.HandleFunc("GET /api/v1/objects/{key}/expand", s.handleObjectExpand)
	mux.HandleFunc("GET /api/v1/objects/{key}/links", s.handleObjectLinks)
	mux.HandleFunc("POST /api/v1/objects/{key}/links", s.handleObjectLinkCreate)
	mux.HandleFunc("DELETE /api/v1/objects/{key}/links/{link_type}/{dst_key}", s.handleObjectLinkDelete)

	mux.HandleFunc("GET /api/v1/board", s.handleBoard)
	mux.HandleFunc("GET /api/v1/search", s.handleSearch)
	mux.HandleFunc("GET /api/v1/log", s.handleLog)
	mux.HandleFunc("GET /api/v1/review", s.handleReview)

	mux.HandleFunc("GET /api/v1/testcases", s.handleListTestcases)
	mux.HandleFunc("POST /api/v1/testcases", s.handleCreateTestcase)
	mux.HandleFunc("GET /api/v1/testcases/{key}", s.handleGetTestcase)
	mux.HandleFunc("PATCH /api/v1/testcases/{key}", s.handlePatchTestcase)
	mux.HandleFunc("GET /api/v1/testsuites", s.handleListTestsuites)
	mux.HandleFunc("POST /api/v1/testsuites", s.handleCreateTestsuite)
	mux.HandleFunc("GET /api/v1/testsuites/{key}", s.handleGetTestsuite)
	mux.HandleFunc("PATCH /api/v1/testsuites/{key}", s.handlePatchTestsuite)
	mux.HandleFunc("POST /api/v1/testsuites/{key}/cases", s.handleAddSuiteCase)
	mux.HandleFunc("DELETE /api/v1/testsuites/{key}/cases/{caseKey}", s.handleRemoveSuiteCase)
	mux.HandleFunc("GET /api/v1/testruns", s.handleListTestruns)
	mux.HandleFunc("POST /api/v1/testruns", s.handleCreateTestrun)
	mux.HandleFunc("GET /api/v1/testruns/{key}", s.handleGetTestrun)
	mux.HandleFunc("POST /api/v1/testruns/{key}/results", s.handleRecordTestrunResult)
	mux.HandleFunc("POST /api/v1/testruns/{key}/complete", s.handleCompleteTestrun)

	mux.HandleFunc("GET /api/v1/wiki", s.handleListWikis)
	mux.HandleFunc("POST /api/v1/wiki", s.handleCreateWiki)
	mux.HandleFunc("GET /api/v1/wiki/{key}", s.handleGetWiki)
	mux.HandleFunc("PATCH /api/v1/wiki/{key}", s.handlePatchWiki)
	mux.HandleFunc("GET /api/v1/skills", s.handleListSkills)
	mux.HandleFunc("POST /api/v1/skills", s.handleCreateSkill)
	mux.HandleFunc("GET /api/v1/skills/{key}", s.handleGetSkill)
	mux.HandleFunc("PATCH /api/v1/skills/{key}", s.handlePatchSkill)
	mux.HandleFunc("GET /api/v1/profiles", s.handleListProfiles)
	mux.HandleFunc("POST /api/v1/profiles", s.handleCreateProfile)
	mux.HandleFunc("GET /api/v1/profiles/{key}", s.handleGetProfile)
	mux.HandleFunc("PATCH /api/v1/profiles/{key}", s.handlePatchProfile)
	mux.HandleFunc("POST /api/v1/profiles/{key}/skills", s.handleAddProfileSkill)
	mux.HandleFunc("DELETE /api/v1/profiles/{key}/skills/{skillRef}", s.handleRemoveProfileSkill)
	mux.HandleFunc("GET /api/v1/profiles/{key}/bundle", s.handleProfileBundle)
	mux.HandleFunc("GET /api/v1/memories", s.handleListMemories)
	mux.HandleFunc("POST /api/v1/memories", s.handleCreateMemory)
	mux.HandleFunc("GET /api/v1/memories/{key}", s.handleGetMemory)
	mux.HandleFunc("PATCH /api/v1/memories/{key}", s.handlePatchMemory)

	mux.HandleFunc("GET /api/v1/goals", s.handleListGoals)
	mux.HandleFunc("POST /api/v1/goals", s.handleCreateGoal)
	mux.HandleFunc("GET /api/v1/goals/{key}", s.handleGetGoal)
	mux.HandleFunc("PATCH /api/v1/goals/{key}", s.handlePatchGoal)
	mux.HandleFunc("GET /api/v1/tags", s.handleListTags)
	mux.HandleFunc("GET /api/v1/objects/{key}/tags", s.handleObjectTags)
	mux.HandleFunc("POST /api/v1/objects/{key}/tags", s.handleAddObjectTags)
	mux.HandleFunc("DELETE /api/v1/objects/{key}/tags/{name}", s.handleRemoveObjectTag)
	mux.HandleFunc("GET /api/v1/objects/{key}/comments", s.handleObjectComments)
	mux.HandleFunc("POST /api/v1/objects/{key}/comments", s.handleAddObjectComment)
	mux.HandleFunc("GET /api/v1/comments/{commentKey}", s.handleGetComment)
	mux.HandleFunc("PATCH /api/v1/comments/{commentKey}", s.handleUpdateComment)
	mux.HandleFunc("DELETE /api/v1/comments/{commentKey}", s.handleDeleteComment)

	mux.HandleFunc("GET /api/v1/reports", s.handleReport)

	mux.HandleFunc("/", s.handleNotFound)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("api write response: %v", err)
	}
}

func writeData[T any](w http.ResponseWriter, status int, data T) {
	writeJSON(w, status, wire.Response[T]{OK: true, Data: &data})
}

func writeFailure(w http.ResponseWriter, err error) {
	var statusErr *statusError
	if errors.As(err, &statusErr) {
		writeJSON(w, statusErr.status, wire.Response[struct{}]{
			OK:    false,
			Error: &wire.ErrorBody{Code: statusErr.code, Message: statusErr.message},
		})
		return
	}
	status := wire.HTTPStatus(err)
	message := err.Error()
	if status == http.StatusInternalServerError {
		log.Printf("api internal error: %v", err)
		message = "internal server error"
	}
	writeJSON(w, status, wire.Response[struct{}]{
		OK:    false,
		Error: &wire.ErrorBody{Code: wire.ErrorCode(err), Message: message},
	})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	if rawType := strings.TrimSpace(r.Header.Get("Content-Type")); rawType != "" {
		mediaType, _, err := mime.ParseMediaType(rawType)
		if err != nil || mediaType != "application/json" {
			return fmt.Errorf("content type must be application/json: %w", core.ErrInvalidInput)
		}
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return &statusError{
				status:  http.StatusRequestEntityTooLarge,
				code:    "PAYLOAD_TOO_LARGE",
				message: "request body exceeds 1 MiB limit",
				err:     err,
			}
		}
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("request body is empty: %w", core.ErrInvalidInput)
		}
		return fmt.Errorf("invalid json body: %w", core.ErrInvalidInput)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return fmt.Errorf("invalid json body: unexpected trailing content: %w", core.ErrInvalidInput)
	}
	return nil
}

func setETag(w http.ResponseWriter, version int) {
	w.Header().Set("ETag", fmt.Sprintf("%q", strconv.Itoa(version)))
}

func expectedVersion(r *http.Request) (*int, error) {
	raw := strings.TrimSpace(r.Header.Get("If-Match"))
	if raw == "" || raw == "*" {
		return nil, nil
	}
	raw = strings.Trim(raw, `"`)
	version, err := strconv.Atoi(raw)
	if err != nil || version < 0 {
		return nil, fmt.Errorf("invalid If-Match header %q: %w", r.Header.Get("If-Match"), core.ErrInvalidInput)
	}
	return &version, nil
}

func optionalVersionFromQuery(r *http.Request) (*int, error) {
	query := r.URL.Query()
	if !query.Has("version") {
		return nil, nil
	}
	raw := strings.TrimSpace(query.Get("version"))
	version, err := strconv.Atoi(raw)
	if err != nil || version < 0 {
		return nil, fmt.Errorf("invalid version query %q: %w", raw, core.ErrInvalidInput)
	}
	return &version, nil
}

func parseListFilter(r *http.Request, app *core.App) (core.ListFilter, error) {
	query := r.URL.Query()
	optional := func(key string) *string {
		if !query.Has(key) {
			return nil
		}
		trimmed := strings.TrimSpace(query.Get(key))
		if trimmed == "" {
			return nil
		}
		return &trimmed
	}

	filter := core.ListFilter{
		Status:    optional("status"),
		Namespace: optional("namespace"),
		Release:   optional("release"),
		Assignee:  optional("assignee"),
		Tag:       optional("tag"),
	}
	if objectType := optional("type"); objectType != nil {
		value := core.ObjectType(*objectType)
		filter.Type = &value
	}
	if ref := optional("project"); ref != nil {
		project, err := app.GetProject(r.Context(), *ref)
		if err != nil {
			return core.ListFilter{}, fmt.Errorf("resolve project %q: %w", *ref, err)
		}
		filter.ProjectID = &project.Item.ID
	}
	if ref := optional("sprint"); ref != nil {
		sprint, err := app.GetSprint(r.Context(), *ref)
		if err != nil {
			return core.ListFilter{}, fmt.Errorf("resolve sprint %q: %w", *ref, err)
		}
		filter.SprintID = &sprint.Item.ID
	}
	if query.Has("limit") {
		raw := strings.TrimSpace(query.Get("limit"))
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 {
			return core.ListFilter{}, fmt.Errorf("invalid limit %q: %w", raw, core.ErrInvalidInput)
		}
		filter.Limit = value
	}
	if query.Has("offset") {
		raw := strings.TrimSpace(query.Get("offset"))
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 {
			return core.ListFilter{}, fmt.Errorf("invalid offset %q: %w", raw, core.ErrInvalidInput)
		}
		filter.Offset = value
	}
	if query.Has("sort") {
		filter.SortBy = strings.TrimSpace(query.Get("sort"))
	}
	if query.Has("desc") {
		raw := strings.TrimSpace(query.Get("desc"))
		if raw != "" {
			value, err := strconv.ParseBool(raw)
			if err != nil {
				return core.ListFilter{}, fmt.Errorf("invalid desc %q: %w", raw, core.ErrInvalidInput)
			}
			filter.SortDesc = value
		}
	}
	return filter, nil
}

func parseTaskType(r *http.Request) (*core.TaskType, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("task_type"))
	if raw == "" {
		return nil, nil
	}
	value := core.TaskType(raw)
	return &value, nil
}

func parseLastQuery(r *http.Request) (int, error) {
	query := r.URL.Query()
	if !query.Has("last") {
		return 0, nil
	}
	raw := strings.TrimSpace(query.Get("last"))
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return 0, fmt.Errorf("invalid last %q: %w", raw, core.ErrInvalidInput)
	}
	return value, nil
}
