package core

import "context"

// Reader agrupa consultas de solo lectura (WAL concurrente, sin lock de escritura).
type Reader interface {
	IsValidStatus(ctx context.Context, t ObjectType, status string) (bool, error)
	ListValidStatuses(ctx context.Context, t ObjectType) ([]string, error)
	GetObjectByID(ctx context.Context, id string) (*Object, error)
	GetObjectByKey(ctx context.Context, key string) (*Object, error)
	GetProjectByKeyOrSlug(ctx context.Context, ref string) (*Project, error)
	GetIssueByKey(ctx context.Context, key string) (*Issue, error)
	GetTaskByKey(ctx context.Context, key string) (*Task, error)
	GetSprintByKey(ctx context.Context, key string) (*Sprint, error)
	ListProjects(ctx context.Context) ([]Project, error)
	ListProjectsPage(ctx context.Context, filter ListFilter) (Page[Project], error)
	ListSprints(ctx context.Context) ([]Sprint, error)
	ListSprintsPage(ctx context.Context, filter ListFilter) (Page[Sprint], error)
	ListObjects(ctx context.Context, filter ListFilter) (Page[Object], error)
	ListIssues(ctx context.Context, filter ListFilter) (Page[Issue], error)
	ListTasks(ctx context.Context, filter ListFilter, taskType *TaskType) (Page[Task], error)
	GetContent(ctx context.Context, oid string, version *int) (*Content, error)
	ListLinks(ctx context.Context, oid string) ([]Link, error)
	SearchObjects(ctx context.Context, query string, filter ListFilter) (Page[Object], error)
	ListActivity(ctx context.Context, oid *string, limit int) ([]Activity, error)
	ListActiveBlockers(ctx context.Context, dstOID string) ([]string, error)

	// QA reads.
	GetTestcaseByKey(ctx context.Context, key string) (*Testcase, error)
	ListTestcases(ctx context.Context, filter ListFilter) (Page[Testcase], error)
	GetTestsuiteByKey(ctx context.Context, key string) (*Testsuite, error)
	ListTestsuites(ctx context.Context, filter ListFilter) (Page[Testsuite], error)
	ListSuiteCases(ctx context.Context, suiteOID string) ([]Testcase, error)
	GetTestrunByKey(ctx context.Context, key string) (*Testrun, error)
	ListTestruns(ctx context.Context, filter TestrunFilter) (Page[Testrun], error)
	ListTestrunResults(ctx context.Context, runID string) ([]TestrunResult, error)

	// Knowledge reads.
	GetWikiByKeyOrSlug(ctx context.Context, ref string) (*Wiki, error)
	ListWikis(ctx context.Context, filter ListFilter) (Page[Wiki], error)
	GetSkillByKeyOrSlug(ctx context.Context, ref string) (*Skill, error)
	ListSkills(ctx context.Context, filter ListFilter) (Page[Skill], error)
	GetProfileByKeyOrSlug(ctx context.Context, ref string) (*Profile, error)
	ListProfiles(ctx context.Context, filter ListFilter) (Page[Profile], error)
	ListProfileSkills(ctx context.Context, profileOID string) ([]Skill, error)
	GetMemoryByKey(ctx context.Context, key string) (*Memory, error)
	ListMemories(ctx context.Context, filter ListFilter) (Page[Memory], error)

	// Enrichment reads.
	GetGoalByKey(ctx context.Context, key string) (*Goal, error)
	ListGoals(ctx context.Context, filter ListFilter) (Page[Goal], error)
	ListObjectTags(ctx context.Context, objectOID string) ([]Tag, error)
	ListTags(ctx context.Context) ([]TagUsage, error)
	GetTagByName(ctx context.Context, name string) (*Tag, error)
	GetCommentByKey(ctx context.Context, key string) (*Comment, error)
	ListComments(ctx context.Context, objectOID string) ([]Comment, error)
}

// ObjectWriter gestiona la tabla base objects y las secuencias de keys.
type ObjectWriter interface {
	NextSequence(ctx context.Context, t ObjectType) (int, error)
	InsertObject(ctx context.Context, o Object) error
	UpdateObject(ctx context.Context, o Object, expectedVersion int) error
}

// ProjectWriter persiste atributos tipados de Project.
type ProjectWriter interface {
	InsertProject(ctx context.Context, p Project) error
	UpdateProject(ctx context.Context, p Project) error
}

// IssueWriter persiste atributos tipados de Issue.
type IssueWriter interface {
	InsertIssue(ctx context.Context, i Issue) error
	UpdateIssue(ctx context.Context, i Issue) error
}

// TaskWriter persiste atributos tipados de Task y asignación atómica (claim/release).
type TaskWriter interface {
	InsertTask(ctx context.Context, t Task) error
	UpdateTask(ctx context.Context, t Task) error
	ClaimTask(ctx context.Context, oid string, assignee string, now string) error
	ReleaseTask(ctx context.Context, oid string, now string) error
}

// SprintWriter persiste atributos tipados de Sprint.
type SprintWriter interface {
	InsertSprint(ctx context.Context, s Sprint) error
	UpdateSprint(ctx context.Context, s Sprint) error
}

// ContentWriter agrega revisiones inmutables en contents.
type ContentWriter interface {
	InsertContent(ctx context.Context, c Content) error
}

// LinkWriter crea y elimina enlaces direccionales entre Objects.
type LinkWriter interface {
	InsertLink(ctx context.Context, l Link) error
	DeleteLink(ctx context.Context, srcOID string, linkType LinkType, dstOID string) error
}

// ActivityWriter registra eventos append-only en activity_log.
type ActivityWriter interface {
	InsertActivity(ctx context.Context, a Activity) error
}

// UserWriter garantiza la existencia del handle de usuario en users.
type UserWriter interface {
	EnsureUser(ctx context.Context, handle string, now string) error
}

// TestcaseWriter persiste atributos tipados de Testcase.
type TestcaseWriter interface {
	InsertTestcase(ctx context.Context, t Testcase) error
	UpdateTestcase(ctx context.Context, t Testcase) error
}

// TestsuiteWriter persiste Testsuite y la membresía ordenada de sus casos.
type TestsuiteWriter interface {
	InsertTestsuite(ctx context.Context, t Testsuite) error
	AddSuiteCase(ctx context.Context, suiteOID string, caseOID string) error
	RemoveSuiteCase(ctx context.Context, suiteOID string, caseOID string) error
}

// TestrunWriter persiste ejecuciones de QA y sus resultados por caso.
type TestrunWriter interface {
	InsertTestrun(ctx context.Context, r Testrun) error
	UpdateTestrun(ctx context.Context, r Testrun) error
	UpsertTestrunResult(ctx context.Context, r TestrunResult) error
}

// WikiWriter persiste atributos tipados de Wiki.
type WikiWriter interface {
	InsertWiki(ctx context.Context, w Wiki) error
}

// SkillWriter persiste atributos tipados de Skill.
type SkillWriter interface {
	InsertSkill(ctx context.Context, s Skill) error
}

// ProfileWriter persiste atributos tipados de Profile y su bundle de skills.
type ProfileWriter interface {
	InsertProfile(ctx context.Context, p Profile) error
	UpdateProfile(ctx context.Context, p Profile) error
	AddProfileSkill(ctx context.Context, profileOID string, skillOID string) error
	RemoveProfileSkill(ctx context.Context, profileOID string, skillOID string) error
}

// MemoryWriter persiste atributos tipados de Memory.
type MemoryWriter interface {
	InsertMemory(ctx context.Context, m Memory) error
	UpdateMemory(ctx context.Context, m Memory) error
}

// GoalWriter persiste atributos tipados de Goal.
type GoalWriter interface {
	InsertGoal(ctx context.Context, g Goal) error
}

// TagWriter persiste etiquetas planas y su asociación con Objects.
type TagWriter interface {
	InsertTag(ctx context.Context, t Tag) error
	AddObjectTag(ctx context.Context, oid string, tagID string, now string) error
	RemoveObjectTag(ctx context.Context, oid string, tagID string) error
	DeleteTagIfUnused(ctx context.Context, tagID string) error
}

// CommentWriter persiste comentarios planos adjuntos a Objects.
type CommentWriter interface {
	InsertComment(ctx context.Context, c Comment) error
	UpdateCommentBody(ctx context.Context, id string, body string, now string) error
	DeleteComment(ctx context.Context, id string) error
}

// Writer agrupa los repositorios CRUD mutantes.
type Writer interface {
	ObjectWriter
	ProjectWriter
	IssueWriter
	TaskWriter
	SprintWriter
	TestcaseWriter
	TestsuiteWriter
	TestrunWriter
	WikiWriter
	SkillWriter
	ProfileWriter
	MemoryWriter
	GoalWriter
	TagWriter
	CommentWriter
	ContentWriter
	LinkWriter
	ActivityWriter
	UserWriter
}

// Transaction combina lecturas consistentes (Reader) y escrituras (Writer)
// dentro de una transacción exclusiva BEGIN IMMEDIATE.
type Transaction interface {
	Reader
	Writer
}

// Store expone lecturas directas (Reader) y escrituras atómicas (Write).
type Store interface {
	Reader
	Migrate(ctx context.Context) error
	Write(ctx context.Context, fn func(tx Transaction) error) error
	Close() error
}
