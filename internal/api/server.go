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
type route struct {
	method  string
	path    string
	handler http.HandlerFunc
}

type Server struct {
	store         core.Store
	auth          Authenticator
	insecureActor bool
	mux           *http.ServeMux
	routes        []route
	openapiYAML   []byte
	openapiJSON   []byte
}

// New builds an HTTP API server for one workspace store.
func New(store core.Store, auth Authenticator, opts ...Option) (*Server, error) {
	if store == nil {
		return nil, fmt.Errorf("api server: nil store: %w", core.ErrInvalidInput)
	}
	if auth == nil {
		return nil, fmt.Errorf("api server: nil authenticator: %w", core.ErrInvalidInput)
	}
	openapiYAML, openapiJSON, err := loadEmbeddedOpenAPI()
	if err != nil {
		return nil, fmt.Errorf("api server: %w", err)
	}
	server := &Server{
		store:       store,
		auth:        auth,
		mux:         http.NewServeMux(),
		openapiYAML: openapiYAML,
		openapiJSON: openapiJSON,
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

func (s *Server) addRoute(method string, path string, handler http.HandlerFunc) {
	s.routes = append(s.routes, route{method: method, path: path, handler: handler})
	s.mux.HandleFunc(method+" "+path, handler)
}

func (s *Server) registerRoutes() {
	s.addRoute("GET", "/healthz", s.handleHealth)
	s.addRoute("GET", "/readyz", s.handleReady)
	s.addRoute("GET", "/api/v1/info", s.handleInfo)
	s.addRoute("GET", "/api/v1/openapi.yaml", s.handleOpenAPIYAML)
	s.addRoute("GET", "/api/v1/openapi.json", s.handleOpenAPIJSON)

	s.addRoute("GET", "/api/v1/projects", s.handleListProjects)
	s.addRoute("POST", "/api/v1/projects", s.handleCreateProject)
	s.addRoute("GET", "/api/v1/projects/{key}", s.handleGetProject)
	s.addRoute("PATCH", "/api/v1/projects/{key}", s.handlePatchProject)

	s.addRoute("GET", "/api/v1/issues", s.handleListIssues)
	s.addRoute("POST", "/api/v1/issues", s.handleCreateIssue)
	s.addRoute("GET", "/api/v1/issues/{key}", s.handleGetIssue)
	s.addRoute("PATCH", "/api/v1/issues/{key}", s.handlePatchIssue)

	s.addRoute("GET", "/api/v1/specs", s.handleListSpecs)
	s.addRoute("POST", "/api/v1/specs", s.handleCreateSpec)
	s.addRoute("GET", "/api/v1/specs/{key}", s.handleGetSpec)
	s.addRoute("PATCH", "/api/v1/specs/{key}", s.handlePatchSpec)

	s.addRoute("GET", "/api/v1/tasks", s.handleListTasks)
	s.addRoute("POST", "/api/v1/tasks", s.handleCreateTask)
	s.addRoute("GET", "/api/v1/tasks/{key}", s.handleGetTask)
	s.addRoute("PATCH", "/api/v1/tasks/{key}", s.handlePatchTask)
	s.addRoute("POST", "/api/v1/tasks/{key}/claim", s.handleClaimTask)
	s.addRoute("POST", "/api/v1/tasks/{key}/release", s.handleReleaseTask)

	s.addRoute("GET", "/api/v1/sprints", s.handleListSprints)
	s.addRoute("POST", "/api/v1/sprints", s.handleCreateSprint)
	s.addRoute("GET", "/api/v1/sprints/{key}", s.handleGetSprint)
	s.addRoute("PATCH", "/api/v1/sprints/{key}", s.handlePatchSprint)

	s.addRoute("GET", "/api/v1/objects/{key}", s.handleObjectGet)
	s.addRoute("GET", "/api/v1/objects/{key}/log", s.handleObjectLog)
	s.addRoute("GET", "/api/v1/objects/{key}/expand", s.handleObjectExpand)
	s.addRoute("GET", "/api/v1/objects/{key}/links", s.handleObjectLinks)
	s.addRoute("POST", "/api/v1/objects/{key}/links", s.handleObjectLinkCreate)
	s.addRoute("DELETE", "/api/v1/objects/{key}/links/{link_type}/{dst_key}", s.handleObjectLinkDelete)

	s.addRoute("GET", "/api/v1/board", s.handleBoard)
	s.addRoute("GET", "/api/v1/search", s.handleSearch)
	s.addRoute("GET", "/api/v1/log", s.handleLog)
	s.addRoute("GET", "/api/v1/review", s.handleReview)

	s.addRoute("GET", "/api/v1/testcases", s.handleListTestcases)
	s.addRoute("POST", "/api/v1/testcases", s.handleCreateTestcase)
	s.addRoute("GET", "/api/v1/testcases/{key}", s.handleGetTestcase)
	s.addRoute("PATCH", "/api/v1/testcases/{key}", s.handlePatchTestcase)
	s.addRoute("GET", "/api/v1/testsuites", s.handleListTestsuites)
	s.addRoute("POST", "/api/v1/testsuites", s.handleCreateTestsuite)
	s.addRoute("GET", "/api/v1/testsuites/{key}", s.handleGetTestsuite)
	s.addRoute("PATCH", "/api/v1/testsuites/{key}", s.handlePatchTestsuite)
	s.addRoute("POST", "/api/v1/testsuites/{key}/cases", s.handleAddSuiteCase)
	s.addRoute("DELETE", "/api/v1/testsuites/{key}/cases/{caseKey}", s.handleRemoveSuiteCase)
	s.addRoute("GET", "/api/v1/testruns", s.handleListTestruns)
	s.addRoute("POST", "/api/v1/testruns", s.handleCreateTestrun)
	s.addRoute("GET", "/api/v1/testruns/{key}", s.handleGetTestrun)
	s.addRoute("POST", "/api/v1/testruns/{key}/results", s.handleRecordTestrunResult)
	s.addRoute("POST", "/api/v1/testruns/{key}/complete", s.handleCompleteTestrun)

	s.addRoute("GET", "/api/v1/wiki", s.handleListWikis)
	s.addRoute("POST", "/api/v1/wiki", s.handleCreateWiki)
	s.addRoute("GET", "/api/v1/wiki/{key}", s.handleGetWiki)
	s.addRoute("PATCH", "/api/v1/wiki/{key}", s.handlePatchWiki)
	s.addRoute("GET", "/api/v1/skills", s.handleListSkills)
	s.addRoute("POST", "/api/v1/skills", s.handleCreateSkill)
	s.addRoute("GET", "/api/v1/skills/{key}", s.handleGetSkill)
	s.addRoute("PATCH", "/api/v1/skills/{key}", s.handlePatchSkill)
	s.addRoute("GET", "/api/v1/profiles", s.handleListProfiles)
	s.addRoute("POST", "/api/v1/profiles", s.handleCreateProfile)
	s.addRoute("GET", "/api/v1/profiles/{key}", s.handleGetProfile)
	s.addRoute("PATCH", "/api/v1/profiles/{key}", s.handlePatchProfile)
	s.addRoute("POST", "/api/v1/profiles/{key}/skills", s.handleAddProfileSkill)
	s.addRoute("DELETE", "/api/v1/profiles/{key}/skills/{skillRef}", s.handleRemoveProfileSkill)
	s.addRoute("GET", "/api/v1/profiles/{key}/bundle", s.handleProfileBundle)
	s.addRoute("GET", "/api/v1/memories", s.handleListMemories)
	s.addRoute("POST", "/api/v1/memories", s.handleCreateMemory)
	s.addRoute("GET", "/api/v1/memories/{key}", s.handleGetMemory)
	s.addRoute("PATCH", "/api/v1/memories/{key}", s.handlePatchMemory)

	s.addRoute("GET", "/api/v1/goals", s.handleListGoals)
	s.addRoute("POST", "/api/v1/goals", s.handleCreateGoal)
	s.addRoute("GET", "/api/v1/goals/{key}", s.handleGetGoal)
	s.addRoute("PATCH", "/api/v1/goals/{key}", s.handlePatchGoal)
	s.addRoute("GET", "/api/v1/tags", s.handleListTags)
	s.addRoute("GET", "/api/v1/objects/{key}/tags", s.handleObjectTags)
	s.addRoute("POST", "/api/v1/objects/{key}/tags", s.handleAddObjectTags)
	s.addRoute("DELETE", "/api/v1/objects/{key}/tags/{name}", s.handleRemoveObjectTag)
	s.addRoute("GET", "/api/v1/objects/{key}/comments", s.handleObjectComments)
	s.addRoute("POST", "/api/v1/objects/{key}/comments", s.handleAddObjectComment)
	s.addRoute("GET", "/api/v1/comments/{commentKey}", s.handleGetComment)
	s.addRoute("PATCH", "/api/v1/comments/{commentKey}", s.handleUpdateComment)
	s.addRoute("DELETE", "/api/v1/comments/{commentKey}", s.handleDeleteComment)

	s.addRoute("GET", "/api/v1/reports", s.handleReport)

	s.mux.HandleFunc("/", s.handleNotFound)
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
