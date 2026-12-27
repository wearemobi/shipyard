package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/wearemobi/shipyard/internal/core"
)

// ObjectAPI exposes the cross-cutting object graph/activity operations.
type ObjectAPI interface {
	GetObject(ctx context.Context, key string, contentVersion *int) (*core.Detail[core.Object], error)
	UpdateObject(ctx context.Context, input core.UpdateObjectInput) (*core.Detail[core.Object], error)
	Expand(ctx context.Context, key string) (*core.ExpandedDetail[core.Object], error)
	Log(ctx context.Context, key *string, limit int) ([]core.Activity, error)
	Link(ctx context.Context, srcKey string, linkType core.LinkType, dstKey string) (*core.Link, error)
	Unlink(ctx context.Context, srcKey string, linkType core.LinkType, dstKey string) error
}

// WorkAPI exposes the slice-1 work resources and views.
type WorkAPI interface {
	ObjectAPI
	CreateProject(ctx context.Context, input core.CreateProjectInput) (*core.Project, error)
	GetProject(ctx context.Context, ref string) (*core.Detail[core.Project], error)
	ListProjectsPage(ctx context.Context, filter core.ListFilter) (core.Page[core.Project], error)
	CreateIssue(ctx context.Context, input core.CreateIssueInput) (*core.Detail[core.Issue], error)
	GetIssue(ctx context.Context, key string, contentVersion *int) (*core.Detail[core.Issue], error)
	ListIssues(ctx context.Context, filter core.ListFilter) (core.Page[core.Issue], error)
	CreateSpec(ctx context.Context, input core.CreateSpecInput) (*core.Detail[core.Object], error)
	CreateTask(ctx context.Context, input core.CreateTaskInput) (*core.Detail[core.Task], error)
	GetTask(ctx context.Context, key string, contentVersion *int) (*core.Detail[core.Task], error)
	ListTasks(ctx context.Context, filter core.ListFilter, taskType *core.TaskType) (core.Page[core.Task], error)
	ClaimTask(ctx context.Context, key string) (*core.Task, error)
	ReleaseTask(ctx context.Context, key string) (*core.Task, error)
	CreateSprint(ctx context.Context, input core.CreateSprintInput) (*core.Detail[core.Sprint], error)
	GetSprint(ctx context.Context, key string) (*core.Detail[core.Sprint], error)
	ListSprintsPage(ctx context.Context, filter core.ListFilter) (core.Page[core.Sprint], error)
	ListObjects(ctx context.Context, filter core.ListFilter) (core.Page[core.Object], error)
	Board(ctx context.Context, filter core.ListFilter) (*core.BoardView, error)
	ReviewQueue(ctx context.Context, assignee *string) ([]core.Task, error)
	Search(ctx context.Context, query string, filter core.ListFilter) (core.Page[core.Object], error)
}

// Principal identifies the authenticated actor of a request.
type Principal struct {
	Handle string
}

// Authenticator resolves the request actor.
type Authenticator interface {
	Authenticate(ctx context.Context, r *http.Request) (Principal, error)
}

// NoAuth is the day-one authenticator: a configured default actor, with an
// optional insecure header override for local development.
type NoAuth struct {
	DefaultActor     string
	AllowActorHeader bool
}

// Authenticate implements Authenticator.
func (n NoAuth) Authenticate(_ context.Context, r *http.Request) (Principal, error) {
	handle := strings.TrimSpace(n.DefaultActor)
	if n.AllowActorHeader {
		if header := strings.TrimSpace(r.Header.Get("X-Shipyard-User")); header != "" {
			handle = header
		}
	}
	if handle == "" {
		return Principal{}, fmt.Errorf("authenticate: missing actor: %w", core.ErrInvalidInput)
	}
	return Principal{Handle: handle}, nil
}

// QAAPI exposes QA resources.
type QAAPI interface {
	CreateTestcase(ctx context.Context, input core.CreateTestcaseInput) (*core.Detail[core.Testcase], error)
	GetTestcase(ctx context.Context, key string) (*core.Detail[core.Testcase], error)
	ListTestcases(ctx context.Context, filter core.ListFilter) (core.Page[core.Testcase], error)
	CreateTestsuite(ctx context.Context, input core.CreateTestsuiteInput) (*core.Detail[core.Testsuite], error)
	GetTestsuite(ctx context.Context, key string) (*core.TestsuiteDetail, error)
	ListTestsuites(ctx context.Context, filter core.ListFilter) (core.Page[core.Testsuite], error)
	AddTestcaseToSuite(ctx context.Context, suiteKey string, caseKey string) error
	RemoveTestcaseFromSuite(ctx context.Context, suiteKey string, caseKey string) error
	CreateTestrun(ctx context.Context, input core.CreateTestrunInput) (*core.Testrun, error)
	GetTestrun(ctx context.Context, key string) (*core.TestrunDetail, error)
	ListTestruns(ctx context.Context, filter core.TestrunFilter) (core.Page[core.Testrun], error)
	RecordTestrunResult(ctx context.Context, input core.RecordTestrunResultInput) (*core.TestrunResult, error)
	CompleteTestrun(ctx context.Context, key string, aborted bool) (*core.TestrunDetail, error)
}

// KnowledgeAPI exposes knowledge objects.
type KnowledgeAPI interface {
	CreateWiki(ctx context.Context, input core.CreateWikiInput) (*core.Detail[core.Wiki], error)
	GetWiki(ctx context.Context, ref string) (*core.Detail[core.Wiki], error)
	ListWikis(ctx context.Context, filter core.ListFilter) (core.Page[core.Wiki], error)
	CreateSkill(ctx context.Context, input core.CreateSkillInput) (*core.Detail[core.Skill], error)
	GetSkill(ctx context.Context, ref string) (*core.Detail[core.Skill], error)
	ListSkills(ctx context.Context, filter core.ListFilter) (core.Page[core.Skill], error)
	CreateProfile(ctx context.Context, input core.CreateProfileInput) (*core.ProfileDetail, error)
	GetProfile(ctx context.Context, ref string) (*core.ProfileDetail, error)
	ListProfiles(ctx context.Context, filter core.ListFilter) (core.Page[core.Profile], error)
	AddSkillToProfile(ctx context.Context, profileRef string, skillRef string) (*core.ProfileDetail, error)
	RemoveSkillFromProfile(ctx context.Context, profileRef string, skillRef string) (*core.ProfileDetail, error)
	RenderProfileBundle(ctx context.Context, profileRef string) (string, error)
	CreateMemory(ctx context.Context, input core.CreateMemoryInput) (*core.Detail[core.Memory], error)
	GetMemory(ctx context.Context, key string) (*core.Detail[core.Memory], error)
	ListMemories(ctx context.Context, filter core.ListFilter) (core.Page[core.Memory], error)
}

// EnrichmentAPI exposes goals, tags and comments.
type EnrichmentAPI interface {
	CreateGoal(ctx context.Context, input core.CreateGoalInput) (*core.Detail[core.Goal], error)
	GetGoal(ctx context.Context, key string) (*core.Detail[core.Goal], error)
	ListGoals(ctx context.Context, filter core.ListFilter) (core.Page[core.Goal], error)
	AddTags(ctx context.Context, objectKey string, names []string) (*core.ObjectTags, error)
	RemoveTags(ctx context.Context, objectKey string, names []string) (*core.ObjectTags, error)
	ListObjectTags(ctx context.Context, objectKey string) (*core.ObjectTags, error)
	ListTags(ctx context.Context) ([]core.TagUsage, error)
	AddComment(ctx context.Context, input core.AddCommentInput) (*core.Comment, error)
	GetComment(ctx context.Context, key string) (*core.Comment, error)
	ListComments(ctx context.Context, objectKey string) ([]core.Comment, error)
	UpdateComment(ctx context.Context, key string, body string) (*core.Comment, error)
	DeleteComment(ctx context.Context, key string) error
}

// ReportAPI exposes report generation.
type ReportAPI interface {
	BuildReport(ctx context.Context, input core.ReportInput) (*core.Report, error)
}

var _ WorkAPI = (*core.App)(nil)
var _ QAAPI = (*core.App)(nil)
var _ KnowledgeAPI = (*core.App)(nil)
var _ EnrichmentAPI = (*core.App)(nil)
var _ ReportAPI = (*core.App)(nil)
