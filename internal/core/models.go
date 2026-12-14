package core

type ObjectType string

const (
	TypeProject ObjectType = "project"
	TypeIssue   ObjectType = "issue"
	TypeSpec    ObjectType = "spec"
	TypeTask    ObjectType = "task"
	TypeSprint  ObjectType = "sprint"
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
