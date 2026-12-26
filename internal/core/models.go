package core

type ObjectType string

const (
	TypeProject   ObjectType = "project"
	TypeIssue     ObjectType = "issue"
	TypeSpec      ObjectType = "spec"
	TypeTask      ObjectType = "task"
	TypeSprint    ObjectType = "sprint"
	TypeTestcase  ObjectType = "testcase"
	TypeTestsuite ObjectType = "testsuite"
	TypeWiki      ObjectType = "wiki"
	TypeSkill     ObjectType = "skill"
	TypeProfile   ObjectType = "profile"
	TypeMemory    ObjectType = "memory"
	TypeGoal      ObjectType = "goal"
	// TypeTestrun is an execution record, not an Object: it only uses the
	// sequence table to generate readable TESTRUN-NNN keys.
	TypeTestrun ObjectType = "testrun"
)

type IssueType string

const (
	IssueFeature IssueType = "feature"
	IssueBug     IssueType = "bug"
	IssueChore   IssueType = "chore"
)

type TaskType string

const (
	TaskTriage TaskType = "triage"
	TaskBuild  TaskType = "build"
	TaskReview TaskType = "review"
	TaskChore  TaskType = "chore"
)

type ContentType string

const (
	ContentMarkdown ContentType = "markdown"
	ContentJSON     ContentType = "json"
	ContentText     ContentType = "text"
)

type LinkType string

const (
	LinkLinksTo    LinkType = "links_to"
	LinkBlocks     LinkType = "blocks"
	LinkDuplicates LinkType = "duplicates"
	LinkSupersedes LinkType = "supersedes"
)

// TestcaseMode describes how a testcase is executed.
type TestcaseMode string

const (
	TestcaseAutomated TestcaseMode = "automated"
	TestcaseManual    TestcaseMode = "manual"
)

// TestrunStatus is the lifecycle state of a testrun.
type TestrunStatus string

const (
	TestrunRunning TestrunStatus = "running"
	TestrunPassed  TestrunStatus = "passed"
	TestrunFailed  TestrunStatus = "failed"
	TestrunAborted TestrunStatus = "aborted"
)

// TestResultStatus is the outcome recorded for a single testcase in a run.
type TestResultStatus string

const (
	TestResultPass TestResultStatus = "pass"
	TestResultFail TestResultStatus = "fail"
	TestResultSkip TestResultStatus = "skip"
)

type Object struct {
	ID         string     `json:"id"`
	Type       ObjectType `json:"type"`
	Key        string     `json:"key"`
	Title      string     `json:"title"`
	Namespace  *string    `json:"namespace,omitempty"`
	Status     string     `json:"status"`
	Release    *string    `json:"release,omitempty"`
	Author     string     `json:"author"`
	Assignee   *string    `json:"assignee,omitempty"`
	Version    int        `json:"version"`
	Metadata   *string    `json:"metadata,omitempty"`
	ArchivedAt *string    `json:"archived_at,omitempty"`
	CreatedAt  string     `json:"created_at"`
	UpdatedAt  string     `json:"updated_at"`
}

type Project struct {
	Object
	Slug    string  `json:"slug"`
	RepoURL *string `json:"repo_url,omitempty"`
}

type Issue struct {
	Object
	IssueType IssueType `json:"issue_type"`
}

type Task struct {
	Object
	TaskType    TaskType `json:"task_type"`
	ExternalRef *string  `json:"external_ref,omitempty"`
}

type Sprint struct {
	Object
	Goal       string  `json:"goal"`
	Acceptance *string `json:"acceptance,omitempty"`
	StartsAt   *string `json:"starts_at,omitempty"`
	EndsAt     *string `json:"ends_at,omitempty"`
}

type Testcase struct {
	Object
	Mode TestcaseMode `json:"mode"`
}

type Testsuite struct {
	Object
}

type Wiki struct {
	Object
	Slug string `json:"slug"`
}

type Skill struct {
	Object
	Slug string `json:"slug"`
}

type Profile struct {
	Object
	Slug string  `json:"slug"`
	Role *string `json:"role,omitempty"`
}

// ProfileDetail includes the profile body, links, and the ordered skills that
// compose the injectable agent/human bundle.
type ProfileDetail struct {
	Item    Profile  `json:"item"`
	Content *Content `json:"content,omitempty"`
	Links   []Link   `json:"links,omitempty"`
	Skills  []Skill  `json:"skills"`
}

type Memory struct {
	Object
	Scope string `json:"scope"`
}

// Goal is a Work Object that groups related work across projects via links.
type Goal struct {
	Object
}

// Tag is a plain label attached to any Object. Tags are not Objects: they have
// no key, status, or activity log of their own.
type Tag struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"created_at"`
}

// TagUsage is a tag together with the number of objects that carry it.
type TagUsage struct {
	Name        string `json:"name"`
	ObjectCount int    `json:"object_count"`
}

// Comment is a flat, non-Object discussion record attached to an Object.
type Comment struct {
	ID        string `json:"id"`
	Key       string `json:"key"`
	OID       string `json:"oid"`
	ObjectKey string `json:"object_key"`
	Author    string `json:"author"`
	Body      string `json:"body"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// TestsuiteDetail includes the ordered testcases currently attached to a suite.
type TestsuiteDetail struct {
	Item    Testsuite  `json:"item"`
	Content *Content   `json:"content,omitempty"`
	Links   []Link     `json:"links,omitempty"`
	Cases   []Testcase `json:"cases"`
}

// Testrun is an execution record (non-Object) identified by a readable key.
type Testrun struct {
	ID          string        `json:"id"`
	Key         string        `json:"key"`
	Title       string        `json:"title"`
	SuiteOID    *string       `json:"suite_oid,omitempty"`
	SprintOID   *string       `json:"sprint_oid,omitempty"`
	Release     *string       `json:"release,omitempty"`
	CommitSHA   *string       `json:"commit_sha,omitempty"`
	Status      TestrunStatus `json:"status"`
	Executor    string        `json:"executor"`
	Verdict     *string       `json:"verdict,omitempty"`
	Notes       *string       `json:"notes,omitempty"`
	CreatedAt   string        `json:"created_at"`
	CompletedAt *string       `json:"completed_at,omitempty"`
}

type TestrunResult struct {
	ID        string           `json:"id"`
	RunID     string           `json:"run_id"`
	CaseOID   string           `json:"case_oid"`
	CaseKey   string           `json:"case_key,omitempty"`
	CaseTitle string           `json:"case_title,omitempty"`
	Status    TestResultStatus `json:"status"`
	Notes     *string          `json:"notes,omitempty"`
	CreatedAt string           `json:"created_at"`
}

// TestrunDetail includes the run and its per-case results.
type TestrunDetail struct {
	Item    Testrun         `json:"item"`
	Results []TestrunResult `json:"results"`
}

type TestrunFilter struct {
	SprintOID *string
	SuiteOID  *string
	Release   *string
	Status    *TestrunStatus
	Limit     int
	Offset    int
}

type Content struct {
	ID          string      `json:"id"`
	OID         string      `json:"oid"`
	Version     int         `json:"version"`
	ContentType ContentType `json:"content_type"`
	Body        string      `json:"body"`
	Author      string      `json:"author"`
	CreatedAt   string      `json:"created_at"`
}

type Link struct {
	ID        string   `json:"id"`
	SrcOID    string   `json:"src_oid"`
	DstOID    string   `json:"dst_oid"`
	SrcKey    string   `json:"src_key,omitempty"`
	DstKey    string   `json:"dst_key,omitempty"`
	LinkType  LinkType `json:"link_type"`
	CreatedAt string   `json:"created_at"`
}

type Activity struct {
	ID        string  `json:"id"`
	Seq       int64   `json:"-"`
	OID       *string `json:"oid,omitempty"`
	ObjectKey *string `json:"object_key,omitempty"`
	Actor     string  `json:"actor"`
	Action    string  `json:"action"`
	Field     *string `json:"field,omitempty"`
	OldVal    *string `json:"old_val,omitempty"`
	NewVal    *string `json:"new_val,omitempty"`
	Summary   *string `json:"summary,omitempty"`
	CreatedAt string  `json:"created_at"`
}

type ListFilter struct {
	Type      *ObjectType
	Status    *string
	Namespace *string
	Release   *string
	Assignee  *string
	ProjectID *string
	SprintID  *string
	Tag       *string
	Scope     *string
	Mode      *TestcaseMode
	Limit     int
	Offset    int
	SortBy    string // allowlist: created_at | updated_at | key | status | title
	SortDesc  bool
}

type Detail[T any] struct {
	Item    T        `json:"item"`
	Content *Content `json:"content,omitempty"`
	Links   []Link   `json:"links,omitempty"`
}

type ExpandedDetail[T any] struct {
	Item          T        `json:"item"`
	Content       *Content `json:"content,omitempty"`
	Links         []Link   `json:"links,omitempty"`
	LinkedObjects []Object `json:"linked_objects,omitempty"`
}

type Page[T any] struct {
	Items  []T `json:"items"`
	Total  int `json:"total"`
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}
