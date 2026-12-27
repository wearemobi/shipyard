package core

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"
)

// App expone los casos de uso de ShipYard sobre un Store y un contexto de usuario.
type App struct {
	store Store
	user  UserContext
}

// UserContext identifica al actor actual de las mutaciones.
type UserContext struct {
	User string
}

// Option configura un *App durante su construcción.
type Option func(*App) error

// WithUserContext fija el usuario actual y rechaza handles vacíos.
func WithUserContext(uc UserContext) Option {
	return func(app *App) error {
		user := strings.TrimSpace(uc.User)
		if user == "" {
			return fmt.Errorf("user context: empty user: %w", ErrInvalidInput)
		}
		app.user = UserContext{User: user}
		return nil
	}
}

// New construye un *App explícito sin init() ni estado global.
func New(store Store, opts ...Option) (*App, error) {
	if store == nil {
		return nil, fmt.Errorf("new core app: nil store: %w", ErrInvalidInput)
	}

	app := &App{store: store}
	for _, opt := range opts {
		if opt == nil {
			return nil, fmt.Errorf("new core app: nil option: %w", ErrInvalidInput)
		}
		if err := opt(app); err != nil {
			return nil, fmt.Errorf("apply core option: %w", err)
		}
	}
	return app, nil
}

// CreateProjectInput define los campos admitidos al crear un Project.
type CreateProjectInput struct {
	Slug      string
	Title     string
	Namespace *string
	RepoURL   *string
	Metadata  *string
}

// CreateIssueInput define los campos admitidos al crear un Issue.
type CreateIssueInput struct {
	ProjectRef string
	IssueType  IssueType
	Title      string
	Body       *string
	Namespace  *string
	Release    *string
	Assignee   *string
	SprintKey  *string
	Metadata   *string
}

// CreateSpecInput define los campos admitidos al crear un Spec.
type CreateSpecInput struct {
	IssueKey   *string
	ProjectRef *string
	Title      string
	Body       *string
	Namespace  *string
	Release    *string
	Assignee   *string
	Metadata   *string
}

// CreateTaskInput define los campos admitidos al crear una Task.
type CreateTaskInput struct {
	SpecKey     *string
	IssueKey    *string
	ProjectRef  *string
	TaskType    TaskType
	Title       string
	Body        *string
	ExternalRef *string
	Assignee    *string
	SprintKey   *string
	Metadata    *string
}

// CreateSprintInput define los campos admitidos al crear un Sprint.
type CreateSprintInput struct {
	Title      string
	Goal       string
	Acceptance *string
	StartsAt   *string
	EndsAt     *string
	Release    *string
	Metadata   *string
}

// UpdateObjectInput define los campos mutables de cualquier Object.
type UpdateObjectInput struct {
	Key             string
	Title           *string
	Status          *string
	Namespace       *string
	Release         *string
	Assignee        *string
	RepoURL         *string
	IssueType       *IssueType
	ExternalRef     *string
	Mode            *TestcaseMode
	Body            *string
	ContentType     *ContentType
	Goal            *string
	Acceptance      *string
	StartsAt        *string
	EndsAt          *string
	Scope           *string
	Role            *string
	Metadata        *string
	ExpectedVersion *int
}

// BoardColumn agrupa los objetos de un estado dentro del tablero.
type BoardColumn struct {
	Status string   `json:"status"`
	Items  []Object `json:"items"`
}

// BoardView representa el tablero con sus columnas y, opcionalmente, el sprint.
type BoardView struct {
	Sprint    *Sprint             `json:"sprint,omitempty"`
	Cols      []BoardColumn       `json:"columns"`
	BlockedBy map[string][]string `json:"blocked_by,omitempty"`
}

type objectDraft struct {
	Type      ObjectType
	Title     string
	Status    string
	Namespace *string
	Release   *string
	Assignee  *string
	Metadata  *string
}

type fieldChange struct {
	Field string
	Old   *string
	New   *string
}

func (a *App) requireUser() (string, error) {
	if a == nil || strings.TrimSpace(a.user.User) == "" {
		return "", fmt.Errorf("core app: missing user context: %w", ErrInvalidInput)
	}
	return a.user.User, nil
}

func (a *App) ensureActor(ctx context.Context, tx Transaction, now string) (string, error) {
	actor, err := a.requireUser()
	if err != nil {
		return "", err
	}
	if err := tx.EnsureUser(ctx, actor, now); err != nil {
		return "", fmt.Errorf("ensure actor %q: %w", actor, err)
	}
	return actor, nil
}

func ensureUserHandle(ctx context.Context, tx Transaction, handle *string, now string) error {
	cleaned := cleanOptional(handle)
	if cleaned == nil {
		return nil
	}
	if err := tx.EnsureUser(ctx, *cleaned, now); err != nil {
		return fmt.Errorf("ensure user %q: %w", *cleaned, err)
	}
	return nil
}

func (a *App) insertObject(
	ctx context.Context,
	tx Transaction,
	draft objectDraft,
	actor string,
	now string,
) (*Object, error) {
	prefix, ok := keyPrefix(draft.Type)
	if !ok {
		return nil, fmt.Errorf("insert object: unknown type %q: %w", draft.Type, ErrInvalidInput)
	}
	valid, err := tx.IsValidStatus(ctx, draft.Type, draft.Status)
	if err != nil {
		return nil, fmt.Errorf("validate status %q for %q: %w", draft.Status, draft.Type, err)
	}
	if !valid {
		statuses, listErr := tx.ListValidStatuses(ctx, draft.Type)
		if listErr != nil {
			return nil, fmt.Errorf("list valid statuses for %q: %w", draft.Type, listErr)
		}
		return nil, fmt.Errorf("insert %q: invalid status %q (valid: %s): %w", draft.Type, draft.Status, strings.Join(statuses, ", "), ErrInvalidInput)
	}

	sequence, err := tx.NextSequence(ctx, draft.Type)
	if err != nil {
		return nil, fmt.Errorf("next sequence for %q: %w", draft.Type, err)
	}
	id, err := newID()
	if err != nil {
		return nil, err
	}

	object := &Object{
		ID:        id,
		Type:      draft.Type,
		Key:       fmt.Sprintf("%s-%03d", prefix, sequence),
		Title:     draft.Title,
		Namespace: cleanOptional(draft.Namespace),
		Status:    draft.Status,
		Release:   cleanOptional(draft.Release),
		Author:    actor,
		Assignee:  cleanOptional(draft.Assignee),
		Version:   1,
		Metadata:  cleanOptional(draft.Metadata),
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := tx.InsertObject(ctx, *object); err != nil {
		return nil, fmt.Errorf("insert object %q: %w", object.Key, err)
	}
	return object, nil
}

func insertContent(
	ctx context.Context,
	tx Transaction,
	oid string,
	version int,
	contentType ContentType,
	body string,
	actor string,
	now string,
) (*Content, error) {
	if !isValidContentType(contentType) {
		return nil, fmt.Errorf("insert content: invalid content type %q: %w", contentType, ErrInvalidInput)
	}
	id, err := newID()
	if err != nil {
		return nil, err
	}
	content := &Content{
		ID:          id,
		OID:         oid,
		Version:     version,
		ContentType: contentType,
		Body:        body,
		Author:      actor,
		CreatedAt:   now,
	}
	if err := tx.InsertContent(ctx, *content); err != nil {
		return nil, fmt.Errorf("insert content for %q: %w", oid, err)
	}
	return content, nil
}

func insertLink(
	ctx context.Context,
	tx Transaction,
	src string,
	dst string,
	linkType LinkType,
	now string,
) (*Link, error) {
	id, err := newID()
	if err != nil {
		return nil, err
	}
	link := &Link{
		ID:        id,
		SrcOID:    src,
		DstOID:    dst,
		LinkType:  linkType,
		CreatedAt: now,
	}
	if err := tx.InsertLink(ctx, *link); err != nil {
		return nil, fmt.Errorf("insert link %q -> %q: %w", src, dst, err)
	}
	return link, nil
}

func insertActivity(
	ctx context.Context,
	tx Transaction,
	oid *string,
	actor string,
	action string,
	field *string,
	oldVal *string,
	newVal *string,
	summary *string,
	now string,
) error {
	id, err := newID()
	if err != nil {
		return err
	}
	activity := Activity{
		ID:        id,
		OID:       oid,
		Actor:     actor,
		Action:    action,
		Field:     field,
		OldVal:    oldVal,
		NewVal:    newVal,
		Summary:   summary,
		CreatedAt: now,
	}
	if err := tx.InsertActivity(ctx, activity); err != nil {
		return fmt.Errorf("insert activity %q: %w", action, err)
	}
	return nil
}

func timestamp() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

// newID genera un UUID v4 usando solo la librería estándar.
func newID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate id: %w", err)
	}
	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16]), nil
}

func keyPrefix(objectType ObjectType) (string, bool) {
	switch objectType {
	case TypeProject:
		return "PROJ", true
	case TypeIssue:
		return "ISSUE", true
	case TypeSpec:
		return "SPEC", true
	case TypeTask:
		return "TASK", true
	case TypeSprint:
		return "SPRINT", true
	case TypeTestcase:
		return "TESTCASE", true
	case TypeTestsuite:
		return "TESTSUITE", true
	case TypeWiki:
		return "WIKI", true
	case TypeSkill:
		return "SKILL", true
	case TypeProfile:
		return "PROFILE", true
	case TypeMemory:
		return "MEMORY", true
	case TypeGoal:
		return "GOAL", true
	case TypeTestrun:
		return "TESTRUN", true
	default:
		return "", false
	}
}

func defaultStatus(objectType ObjectType) string {
	switch objectType {
	case TypeProject:
		return "active"
	case TypeIssue:
		return "triage"
	case TypeSpec:
		return "draft"
	case TypeTask:
		return "open"
	case TypeSprint:
		return "planned"
	case TypeTestcase:
		return "draft"
	case TypeTestsuite:
		return "draft"
	case TypeWiki:
		return "draft"
	case TypeSkill:
		return "draft"
	case TypeProfile:
		return "draft"
	case TypeMemory:
		return "active"
	case TypeGoal:
		return "active"
	case TypeTestrun:
		return "running"
	default:
		return ""
	}
}

func isValidIssueType(issueType IssueType) bool {
	switch issueType {
	case IssueFeature, IssueBug, IssueChore:
		return true
	default:
		return false
	}
}

func isValidTaskType(taskType TaskType) bool {
	switch taskType {
	case TaskTriage, TaskBuild, TaskReview, TaskChore:
		return true
	default:
		return false
	}
}

func isValidContentType(contentType ContentType) bool {
	switch contentType {
	case ContentMarkdown, ContentJSON, ContentText:
		return true
	default:
		return false
	}
}

func isValidTestcaseMode(mode TestcaseMode) bool {
	switch mode {
	case TestcaseAutomated, TestcaseManual:
		return true
	default:
		return false
	}
}

func isValidTestrunStatus(status TestrunStatus) bool {
	switch status {
	case TestrunRunning, TestrunPassed, TestrunFailed, TestrunAborted:
		return true
	default:
		return false
	}
}

func isValidTestResultStatus(status TestResultStatus) bool {
	switch status {
	case TestResultPass, TestResultFail, TestResultSkip:
		return true
	default:
		return false
	}
}

func isValidLinkType(linkType LinkType) bool {
	switch linkType {
	case LinkLinksTo, LinkBlocks, LinkDuplicates, LinkSupersedes:
		return true
	default:
		return false
	}
}

func cleanOptional(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func sameOptional(left *string, right *string) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func stringValue(value *string) *string {
	if value == nil {
		return nil
	}
	return value
}

func optionalOf(value string) *string {
	return &value
}

func detailContent(ctx context.Context, reader Reader, oid string, version *int) (*Content, error) {
	content, err := reader.GetContent(ctx, oid, version)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("get content for %q: %w", oid, err)
	}
	return content, nil
}
