package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/wearemobi/shipyard/internal/core"
	"github.com/wearemobi/shipyard/internal/store/sqlite/sqlcdb"
	sqlitedriver "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

const (
	defaultPageLimit = 50
	maxPageLimit     = 500
)

// migration is one incremental schema step applied in order. The embedded
// SQL files live in migrations/ and each bumps PRAGMA user_version.
type migration struct {
	version int
	file    string
}

// schemaMigrations is the ordered migration plan. It is a function (not a
// package-level variable) so the package keeps zero mutable globals.
func schemaMigrations() []migration {
	return []migration{
		{version: 1, file: "migrations/0001_init.sql"},
		{version: 2, file: "migrations/0002_qa.sql"},
		{version: 3, file: "migrations/0003_knowledge.sql"},
		{version: 4, file: "migrations/0004_enrichment.sql"},
	}
}

var _ core.Store = (*Store)(nil)

// Store implementa core.Store sobre SQLite con WAL y escrituras serializadas.
type Store struct {
	db   *sql.DB
	path string
	*reader
}

// Open abre (o crea) la base SQLite, aplica PRAGMAs por conexión y prepara el pool.
func Open(ctx context.Context, dbPath string) (*Store, error) {
	if strings.TrimSpace(dbPath) == "" {
		return nil, fmt.Errorf("open sqlite: empty database path: %w", core.ErrInvalidInput)
	}

	absolutePath, err := filepath.Abs(dbPath)
	if err != nil {
		return nil, fmt.Errorf("resolve database path %q: %w", dbPath, err)
	}

	dsn := (&url.URL{
		Scheme: "file",
		Path:   filepath.ToSlash(absolutePath),
		RawQuery: url.Values{
			"_pragma": {"journal_mode(WAL)", "foreign_keys(ON)", "busy_timeout(5000)"},
			"_txlock": {"immediate"},
		}.Encode(),
	}).String()

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite database %q: %w", dbPath, err)
	}

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if err := db.PingContext(ctx); err != nil {
		if closeErr := db.Close(); closeErr != nil {
			return nil, errors.Join(
				fmt.Errorf("ping sqlite database %q: %w", dbPath, mapError(err)),
				fmt.Errorf("close sqlite database %q: %w", dbPath, closeErr),
			)
		}
		return nil, fmt.Errorf("ping sqlite database %q: %w", dbPath, mapError(err))
	}

	return &Store{
		db:     db,
		path:   absolutePath,
		reader: &reader{q: sqlcdb.New(db), db: db},
	}, nil
}

// Migrate aplica en orden las migraciones pendientes según PRAGMA user_version.
// Existing workspaces migrate incrementally without losing previous data.
func (s *Store) Migrate(ctx context.Context) error {
	var currentVersion int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&currentVersion); err != nil {
		return fmt.Errorf("read schema version: %w", mapError(err))
	}

	for _, step := range schemaMigrations() {
		if currentVersion >= step.version {
			continue
		}
		if err := s.applyMigration(ctx, step); err != nil {
			return err
		}
		currentVersion = step.version
	}
	return nil
}

// applyMigration runs a single migration file and records its version in the
// same transaction, so a failure leaves the schema untouched.
func (s *Store) applyMigration(ctx context.Context, step migration) error {
	schema, err := migrationFS.ReadFile(step.file)
	if err != nil {
		return fmt.Errorf("read embedded migration %q: %w", step.file, err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migration transaction: %w", mapError(err))
	}

	if _, err := tx.ExecContext(ctx, string(schema)); err != nil {
		if rollbackErr := tx.Rollback(); rollbackErr != nil {
			return errors.Join(
				fmt.Errorf("apply migration %q: %w", step.file, mapError(err)),
				fmt.Errorf("rollback migration: %w", rollbackErr),
			)
		}
		return fmt.Errorf("apply migration %q: %w", step.file, mapError(err))
	}

	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", step.version)); err != nil {
		if rollbackErr := tx.Rollback(); rollbackErr != nil {
			return errors.Join(
				fmt.Errorf("set schema version %d: %w", step.version, mapError(err)),
				fmt.Errorf("rollback migration: %w", rollbackErr),
			)
		}
		return fmt.Errorf("set schema version %d: %w", step.version, mapError(err))
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit migration %q: %w", step.file, mapError(err))
	}
	return nil
}

// Write ejecuta fn dentro de una transacción exclusiva BEGIN IMMEDIATE.
func (s *Store) Write(ctx context.Context, fn func(tx core.Transaction) error) (err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin write transaction: %w", mapError(err))
	}

	committed := false
	defer func() {
		if committed {
			return
		}
		if rollbackErr := tx.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			err = errors.Join(err, fmt.Errorf("rollback write transaction: %w", rollbackErr))
		}
	}()

	queries := sqlcdb.New(tx)
	txStore := &txStore{reader: &reader{q: queries, db: tx}}
	if err := fn(txStore); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit write transaction: %w", mapError(err))
	}
	committed = true
	return nil
}

// Close cierra el pool de conexiones SQLite.
func (s *Store) Close() error {
	if err := s.db.Close(); err != nil {
		return fmt.Errorf("close sqlite store: %w", err)
	}
	return nil
}

// Backup writes a consistent hot copy of the database to destPath using
// VACUUM INTO. Readers and writers stay available during the copy, and the
// destination is never overwritten silently.
func (s *Store) Backup(ctx context.Context, destPath string) error {
	if strings.TrimSpace(destPath) == "" {
		return fmt.Errorf("backup sqlite database: empty destination path: %w", core.ErrInvalidInput)
	}

	absoluteDest, err := filepath.Abs(destPath)
	if err != nil {
		return fmt.Errorf("resolve backup destination %q: %w", destPath, err)
	}
	if filepath.Clean(absoluteDest) == filepath.Clean(s.path) {
		return fmt.Errorf("backup sqlite database to %q: destination is the active database: %w", absoluteDest, core.ErrInvalidInput)
	}

	info, statErr := os.Stat(absoluteDest)
	switch {
	case statErr == nil:
		if info.IsDir() {
			return fmt.Errorf("backup sqlite database to %q: destination is a directory: %w", absoluteDest, core.ErrInvalidInput)
		}
		return fmt.Errorf("backup sqlite database to %q: destination already exists: %w", absoluteDest, core.ErrConflict)
	case !errors.Is(statErr, fs.ErrNotExist):
		return fmt.Errorf("inspect backup destination %q: %w", absoluteDest, statErr)
	}

	if err := os.MkdirAll(filepath.Dir(absoluteDest), 0o755); err != nil {
		return fmt.Errorf("create backup directory %q: %w", filepath.Dir(absoluteDest), err)
	}

	if _, err := s.db.ExecContext(ctx, "VACUUM INTO ?", absoluteDest); err != nil {
		return fmt.Errorf("backup sqlite database to %q: %w", absoluteDest, mapError(err))
	}
	return nil
}

// queryContextor is the subset of *sql.DB and *sql.Tx needed for queries that
// sqlc cannot express (SQLite pseudo-column rowid in a SELECT list).
type queryContextor interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// reader agrupa las consultas de solo lectura compartidas por Store y txStore.
type reader struct {
	q  *sqlcdb.Queries
	db queryContextor
}

func (r *reader) IsValidStatus(ctx context.Context, objectType core.ObjectType, status string) (bool, error) {
	valid, err := r.q.IsValidStatus(ctx, sqlcdb.IsValidStatusParams{
		ObjectType: string(objectType),
		Status:     status,
	})
	if err != nil {
		return false, fmt.Errorf("check status %q for %q: %w", status, objectType, mapError(err))
	}
	return valid != 0, nil
}

func (r *reader) ListValidStatuses(ctx context.Context, objectType core.ObjectType) ([]string, error) {
	statuses, err := r.q.ListValidStatuses(ctx, string(objectType))
	if err != nil {
		return nil, fmt.Errorf("list valid statuses for %q: %w", objectType, mapError(err))
	}
	return statuses, nil
}

func (r *reader) GetObjectByID(ctx context.Context, id string) (*core.Object, error) {
	row, err := r.q.GetObjectByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get object by id %q: %w", id, mapError(err))
	}
	object := objectFromRow(row)
	return &object, nil
}

func (r *reader) GetObjectByKey(ctx context.Context, key string) (*core.Object, error) {
	row, err := r.q.GetObjectByKey(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("get object by key %q: %w", key, mapError(err))
	}
	object := objectFromRow(row)
	return &object, nil
}

func (r *reader) GetProjectByKeyOrSlug(ctx context.Context, ref string) (*core.Project, error) {
	row, err := r.q.GetProjectByKey(ctx, ref)
	if err == nil {
		project := core.Project{
			Object:  objectFromFields(row.ID, row.Type, row.Key, row.Title, row.Namespace, row.Status, row.Release, row.Author, row.Assignee, row.Version, row.Metadata, row.ArchivedAt, row.CreatedAt, row.UpdatedAt),
			Slug:    row.Slug,
			RepoURL: nullStringPointer(row.RepoUrl),
		}
		return &project, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("get project by key %q: %w", ref, mapError(err))
	}

	slugRow, err := r.q.GetProjectBySlug(ctx, ref)
	if err != nil {
		return nil, fmt.Errorf("get project by key or slug %q: %w", ref, mapError(err))
	}

	project := core.Project{
		Object:  objectFromFields(slugRow.ID, slugRow.Type, slugRow.Key, slugRow.Title, slugRow.Namespace, slugRow.Status, slugRow.Release, slugRow.Author, slugRow.Assignee, slugRow.Version, slugRow.Metadata, slugRow.ArchivedAt, slugRow.CreatedAt, slugRow.UpdatedAt),
		Slug:    slugRow.Slug,
		RepoURL: nullStringPointer(slugRow.RepoUrl),
	}
	return &project, nil
}

func (r *reader) GetIssueByKey(ctx context.Context, key string) (*core.Issue, error) {
	row, err := r.q.GetIssueByKey(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("get issue by key %q: %w", key, mapError(err))
	}

	issue := core.Issue{
		Object:    objectFromFields(row.ID, row.Type, row.Key, row.Title, row.Namespace, row.Status, row.Release, row.Author, row.Assignee, row.Version, row.Metadata, row.ArchivedAt, row.CreatedAt, row.UpdatedAt),
		IssueType: core.IssueType(row.IssueType),
	}
	return &issue, nil
}

func (r *reader) GetTaskByKey(ctx context.Context, key string) (*core.Task, error) {
	row, err := r.q.GetTaskByKey(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("get task by key %q: %w", key, mapError(err))
	}

	task := core.Task{
		Object:      objectFromFields(row.ID, row.Type, row.Key, row.Title, row.Namespace, row.Status, row.Release, row.Author, row.Assignee, row.Version, row.Metadata, row.ArchivedAt, row.CreatedAt, row.UpdatedAt),
		TaskType:    core.TaskType(row.TaskType),
		ExternalRef: nullStringPointer(row.ExternalRef),
	}
	return &task, nil
}

func (r *reader) GetSprintByKey(ctx context.Context, key string) (*core.Sprint, error) {
	row, err := r.q.GetSprintByKey(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("get sprint by key %q: %w", key, mapError(err))
	}

	sprint := core.Sprint{
		Object:     objectFromFields(row.ID, row.Type, row.Key, row.Title, row.Namespace, row.Status, row.Release, row.Author, row.Assignee, row.Version, row.Metadata, row.ArchivedAt, row.CreatedAt, row.UpdatedAt),
		Goal:       row.Goal,
		Acceptance: nullStringPointer(row.Acceptance),
		StartsAt:   nullStringPointer(row.StartsAt),
		EndsAt:     nullStringPointer(row.EndsAt),
	}
	return &sprint, nil
}

func (r *reader) ListProjects(ctx context.Context) ([]core.Project, error) {
	page, err := r.ListProjectsPage(ctx, core.ListFilter{Limit: maxPageLimit, SortBy: "key"})
	if err != nil {
		return nil, err
	}
	return page.Items, nil
}

func (r *reader) ListProjectsPage(ctx context.Context, filter core.ListFilter) (core.Page[core.Project], error) {
	filter, err := normalizeFilter(filter)
	if err != nil {
		return core.Page[core.Project]{}, err
	}

	rows, err := r.q.ListProjects(ctx, sqlcdb.ListProjectsParams{
		Status:    optionalString(filter.Status),
		Namespace: optionalString(filter.Namespace),
		Release:   optionalString(filter.Release),
		Assignee:  optionalString(filter.Assignee),
		ProjectID: optionalString(filter.ProjectID),
		SprintID:  optionalString(filter.SprintID),
		Tag:       optionalString(filter.Tag),
	})
	if err != nil {
		return core.Page[core.Project]{}, fmt.Errorf("list projects: %w", mapError(err))
	}

	projects := make([]core.Project, 0, len(rows))
	for _, row := range rows {
		projects = append(projects, core.Project{
			Object:  objectFromFields(row.ID, row.Type, row.Key, row.Title, row.Namespace, row.Status, row.Release, row.Author, row.Assignee, row.Version, row.Metadata, row.ArchivedAt, row.CreatedAt, row.UpdatedAt),
			Slug:    row.Slug,
			RepoURL: nullStringPointer(row.RepoUrl),
		})
	}
	sortProjects(projects, filter.SortBy, filter.SortDesc)
	return paginate(projects, filter.Limit, filter.Offset), nil
}

func (r *reader) ListSprints(ctx context.Context) ([]core.Sprint, error) {
	page, err := r.ListSprintsPage(ctx, core.ListFilter{Limit: maxPageLimit, SortBy: "key"})
	if err != nil {
		return nil, err
	}
	return page.Items, nil
}

func (r *reader) ListSprintsPage(ctx context.Context, filter core.ListFilter) (core.Page[core.Sprint], error) {
	filter, err := normalizeFilter(filter)
	if err != nil {
		return core.Page[core.Sprint]{}, err
	}

	rows, err := r.q.ListSprints(ctx, sqlcdb.ListSprintsParams{
		Status:    optionalString(filter.Status),
		Namespace: optionalString(filter.Namespace),
		Release:   optionalString(filter.Release),
		Assignee:  optionalString(filter.Assignee),
		ProjectID: optionalString(filter.ProjectID),
		SprintID:  optionalString(filter.SprintID),
		Tag:       optionalString(filter.Tag),
	})
	if err != nil {
		return core.Page[core.Sprint]{}, fmt.Errorf("list sprints: %w", mapError(err))
	}

	sprints := make([]core.Sprint, 0, len(rows))
	for _, row := range rows {
		sprints = append(sprints, core.Sprint{
			Object:     objectFromFields(row.ID, row.Type, row.Key, row.Title, row.Namespace, row.Status, row.Release, row.Author, row.Assignee, row.Version, row.Metadata, row.ArchivedAt, row.CreatedAt, row.UpdatedAt),
			Goal:       row.Goal,
			Acceptance: nullStringPointer(row.Acceptance),
			StartsAt:   nullStringPointer(row.StartsAt),
			EndsAt:     nullStringPointer(row.EndsAt),
		})
	}
	sortSprints(sprints, filter.SortBy, filter.SortDesc)
	return paginate(sprints, filter.Limit, filter.Offset), nil
}

func (r *reader) ListObjects(ctx context.Context, filter core.ListFilter) (core.Page[core.Object], error) {
	filter, err := normalizeFilter(filter)
	if err != nil {
		return core.Page[core.Object]{}, err
	}

	rows, err := r.q.ListObjects(ctx, sqlcdb.ListObjectsParams{
		ObjectType: optionalObjectType(filter.Type),
		Status:     optionalString(filter.Status),
		Namespace:  optionalString(filter.Namespace),
		Release:    optionalString(filter.Release),
		Assignee:   optionalString(filter.Assignee),
		ProjectID:  optionalString(filter.ProjectID),
		SprintID:   optionalString(filter.SprintID),
		Tag:        optionalString(filter.Tag),
	})
	if err != nil {
		return core.Page[core.Object]{}, fmt.Errorf("list objects: %w", mapError(err))
	}

	objects := make([]core.Object, 0, len(rows))
	for _, row := range rows {
		objects = append(objects, objectFromRow(row))
	}
	sortObjects(objects, filter.SortBy, filter.SortDesc)
	return paginate(objects, filter.Limit, filter.Offset), nil
}

func (r *reader) ListIssues(ctx context.Context, filter core.ListFilter) (core.Page[core.Issue], error) {
	filter, err := normalizeFilter(filter)
	if err != nil {
		return core.Page[core.Issue]{}, err
	}

	rows, err := r.q.ListIssues(ctx, sqlcdb.ListIssuesParams{
		Status:    optionalString(filter.Status),
		Namespace: optionalString(filter.Namespace),
		Release:   optionalString(filter.Release),
		Assignee:  optionalString(filter.Assignee),
		ProjectID: optionalString(filter.ProjectID),
		SprintID:  optionalString(filter.SprintID),
		Tag:       optionalString(filter.Tag),
	})
	if err != nil {
		return core.Page[core.Issue]{}, fmt.Errorf("list issues: %w", mapError(err))
	}

	issues := make([]core.Issue, 0, len(rows))
	for _, row := range rows {
		issues = append(issues, core.Issue{
			Object:    objectFromFields(row.ID, row.Type, row.Key, row.Title, row.Namespace, row.Status, row.Release, row.Author, row.Assignee, row.Version, row.Metadata, row.ArchivedAt, row.CreatedAt, row.UpdatedAt),
			IssueType: core.IssueType(row.IssueType),
		})
	}
	sortIssues(issues, filter.SortBy, filter.SortDesc)
	return paginate(issues, filter.Limit, filter.Offset), nil
}

func (r *reader) ListTasks(ctx context.Context, filter core.ListFilter, taskType *core.TaskType) (core.Page[core.Task], error) {
	filter, err := normalizeFilter(filter)
	if err != nil {
		return core.Page[core.Task]{}, err
	}

	rows, err := r.q.ListTasks(ctx, sqlcdb.ListTasksParams{
		TaskType:   optionalTaskType(taskType),
		ObjectType: optionalObjectType(filter.Type),
		Status:     optionalString(filter.Status),
		Namespace:  optionalString(filter.Namespace),
		Release:    optionalString(filter.Release),
		Assignee:   optionalString(filter.Assignee),
		ProjectID:  optionalString(filter.ProjectID),
		SprintID:   optionalString(filter.SprintID),
		Tag:        optionalString(filter.Tag),
	})
	if err != nil {
		return core.Page[core.Task]{}, fmt.Errorf("list tasks: %w", mapError(err))
	}

	tasks := make([]core.Task, 0, len(rows))
	for _, row := range rows {
		tasks = append(tasks, core.Task{
			Object:      objectFromFields(row.ID, row.Type, row.Key, row.Title, row.Namespace, row.Status, row.Release, row.Author, row.Assignee, row.Version, row.Metadata, row.ArchivedAt, row.CreatedAt, row.UpdatedAt),
			TaskType:    core.TaskType(row.TaskType),
			ExternalRef: nullStringPointer(row.ExternalRef),
		})
	}
	sortTasks(tasks, filter.SortBy, filter.SortDesc)
	return paginate(tasks, filter.Limit, filter.Offset), nil
}

func (r *reader) GetContent(ctx context.Context, oid string, version *int) (*core.Content, error) {
	var (
		row sqlcdb.Content
		err error
	)
	if version == nil {
		row, err = r.q.GetLatestContent(ctx, oid)
	} else {
		row, err = r.q.GetContentByVersion(ctx, sqlcdb.GetContentByVersionParams{
			Oid:     oid,
			Version: int64(*version),
		})
	}
	if err != nil {
		return nil, fmt.Errorf("get content for object %q: %w", oid, mapError(err))
	}

	content := core.Content{
		ID:          row.ID,
		OID:         row.Oid,
		Version:     int(row.Version),
		ContentType: core.ContentType(row.ContentType),
		Body:        row.Body,
		Author:      row.Author,
		CreatedAt:   row.CreatedAt,
	}
	return &content, nil
}

func (r *reader) ListLinks(ctx context.Context, oid string) ([]core.Link, error) {
	rows, err := r.q.ListLinks(ctx, oid)
	if err != nil {
		return nil, fmt.Errorf("list links for object %q: %w", oid, mapError(err))
	}

	links := make([]core.Link, 0, len(rows))
	for _, row := range rows {
		links = append(links, core.Link{
			ID:        row.ID,
			SrcOID:    row.SrcOid,
			DstOID:    row.DstOid,
			SrcKey:    row.SrcKey,
			DstKey:    row.DstKey,
			LinkType:  core.LinkType(row.LinkType),
			CreatedAt: row.CreatedAt,
		})
	}
	return links, nil
}

func (r *reader) ListActiveBlockers(ctx context.Context, dstOID string) ([]string, error) {
	keys, err := r.q.ListActiveBlockers(ctx, dstOID)
	if err != nil {
		return nil, fmt.Errorf("list active blockers for object %q: %w", dstOID, mapError(err))
	}
	return keys, nil
}

func (r *reader) SearchObjects(ctx context.Context, query string, filter core.ListFilter) (core.Page[core.Object], error) {
	filter, err := normalizeFilter(filter)
	if err != nil {
		return core.Page[core.Object]{}, err
	}

	rows, err := r.q.SearchObjects(ctx, sqlcdb.SearchObjectsParams{
		Query:      sql.NullString{String: query, Valid: true},
		ObjectType: optionalObjectType(filter.Type),
		Status:     optionalString(filter.Status),
		Namespace:  optionalString(filter.Namespace),
		Release:    optionalString(filter.Release),
		Assignee:   optionalString(filter.Assignee),
		ProjectID:  optionalString(filter.ProjectID),
		SprintID:   optionalString(filter.SprintID),
		Tag:        optionalString(filter.Tag),
	})
	if err != nil {
		return core.Page[core.Object]{}, fmt.Errorf("search objects %q: %w", query, mapError(err))
	}

	objects := make([]core.Object, 0, len(rows))
	for _, row := range rows {
		objects = append(objects, objectFromRow(row))
	}
	sortObjects(objects, filter.SortBy, filter.SortDesc)
	return paginate(objects, filter.Limit, filter.Offset), nil
}

const listActivitySQL = `
SELECT activity_log.id, activity_log.oid, activity_log.actor, activity_log.action,
       activity_log.field, activity_log.old_val, activity_log.new_val,
       activity_log.summary, activity_log.created_at,
       o.key AS object_key,
       activity_log.rowid AS seq
FROM activity_log
LEFT JOIN objects o ON o.id = activity_log.oid
WHERE (?1 IS NULL OR activity_log.oid = ?1)
ORDER BY activity_log.created_at DESC, activity_log.rowid DESC
LIMIT ?2`

func (r *reader) ListActivity(ctx context.Context, oid *string, limit int) (activities []core.Activity, err error) {
	if limit <= 0 {
		limit = defaultPageLimit
	}
	if limit > maxPageLimit {
		limit = maxPageLimit
	}
	if r.db == nil {
		return nil, fmt.Errorf("list activity: query executor is unavailable: %w", core.ErrInvalidInput)
	}

	rows, err := r.db.QueryContext(ctx, listActivitySQL, optionalString(oid), int64(limit))
	if err != nil {
		return nil, fmt.Errorf("list activity: %w", mapError(err))
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = fmt.Errorf("close activity rows: %w", closeErr)
		}
	}()

	activities = make([]core.Activity, 0, limit)
	for rows.Next() {
		var (
			id        string
			seq       int64
			oidValue  sql.NullString
			actor     string
			action    string
			field     sql.NullString
			oldVal    sql.NullString
			newVal    sql.NullString
			summary   sql.NullString
			createdAt string
			objectKey sql.NullString
		)
		if err := rows.Scan(
			&id,
			&oidValue,
			&actor,
			&action,
			&field,
			&oldVal,
			&newVal,
			&summary,
			&createdAt,
			&objectKey,
			&seq,
		); err != nil {
			return nil, fmt.Errorf("scan activity: %w", err)
		}
		activities = append(activities, core.Activity{
			ID:        id,
			Seq:       seq,
			OID:       nullStringPointer(oidValue),
			ObjectKey: nullStringPointer(objectKey),
			Actor:     actor,
			Action:    action,
			Field:     nullStringPointer(field),
			OldVal:    nullStringPointer(oldVal),
			NewVal:    nullStringPointer(newVal),
			Summary:   nullStringPointer(summary),
			CreatedAt: createdAt,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate activity: %w", mapError(err))
	}
	return activities, nil
}

func (r *reader) GetTestcaseByKey(ctx context.Context, key string) (*core.Testcase, error) {
	row, err := r.q.GetTestcaseByKey(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("get testcase by key %q: %w", key, mapError(err))
	}

	testcase := core.Testcase{
		Object: objectFromFields(row.ID, row.Type, row.Key, row.Title, row.Namespace, row.Status, row.Release, row.Author, row.Assignee, row.Version, row.Metadata, row.ArchivedAt, row.CreatedAt, row.UpdatedAt),
		Mode:   core.TestcaseMode(row.Mode),
	}
	return &testcase, nil
}

func (r *reader) ListTestcases(ctx context.Context, filter core.ListFilter) (core.Page[core.Testcase], error) {
	filter, err := normalizeFilter(filter)
	if err != nil {
		return core.Page[core.Testcase]{}, err
	}

	rows, err := r.q.ListTestcases(ctx, sqlcdb.ListTestcasesParams{
		Status:    optionalString(filter.Status),
		Namespace: optionalString(filter.Namespace),
		Release:   optionalString(filter.Release),
		Assignee:  optionalString(filter.Assignee),
		ProjectID: optionalString(filter.ProjectID),
		SprintID:  optionalString(filter.SprintID),
		Tag:       optionalString(filter.Tag),
		Mode:      optionalTestcaseMode(filter.Mode),
	})
	if err != nil {
		return core.Page[core.Testcase]{}, fmt.Errorf("list testcases: %w", mapError(err))
	}

	testcases := make([]core.Testcase, 0, len(rows))
	for _, row := range rows {
		testcases = append(testcases, core.Testcase{
			Object: objectFromFields(row.ID, row.Type, row.Key, row.Title, row.Namespace, row.Status, row.Release, row.Author, row.Assignee, row.Version, row.Metadata, row.ArchivedAt, row.CreatedAt, row.UpdatedAt),
			Mode:   core.TestcaseMode(row.Mode),
		})
	}
	sortTestcases(testcases, filter.SortBy, filter.SortDesc)
	return paginate(testcases, filter.Limit, filter.Offset), nil
}

func (r *reader) GetTestsuiteByKey(ctx context.Context, key string) (*core.Testsuite, error) {
	row, err := r.q.GetTestsuiteByKey(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("get testsuite by key %q: %w", key, mapError(err))
	}

	suite := core.Testsuite{Object: objectFromRow(row)}
	return &suite, nil
}

func (r *reader) ListTestsuites(ctx context.Context, filter core.ListFilter) (core.Page[core.Testsuite], error) {
	filter, err := normalizeFilter(filter)
	if err != nil {
		return core.Page[core.Testsuite]{}, err
	}

	rows, err := r.q.ListTestsuites(ctx, sqlcdb.ListTestsuitesParams{
		Status:    optionalString(filter.Status),
		Namespace: optionalString(filter.Namespace),
		Release:   optionalString(filter.Release),
		Assignee:  optionalString(filter.Assignee),
		ProjectID: optionalString(filter.ProjectID),
		SprintID:  optionalString(filter.SprintID),
		Tag:       optionalString(filter.Tag),
	})
	if err != nil {
		return core.Page[core.Testsuite]{}, fmt.Errorf("list testsuites: %w", mapError(err))
	}

	suites := make([]core.Testsuite, 0, len(rows))
	for _, row := range rows {
		suites = append(suites, core.Testsuite{Object: objectFromRow(row)})
	}
	sortTestsuites(suites, filter.SortBy, filter.SortDesc)
	return paginate(suites, filter.Limit, filter.Offset), nil
}

func (r *reader) ListSuiteCases(ctx context.Context, suiteOID string) ([]core.Testcase, error) {
	rows, err := r.q.ListSuiteCases(ctx, suiteOID)
	if err != nil {
		return nil, fmt.Errorf("list cases for testsuite %q: %w", suiteOID, mapError(err))
	}

	testcases := make([]core.Testcase, 0, len(rows))
	for _, row := range rows {
		testcases = append(testcases, core.Testcase{
			Object: objectFromFields(row.ID, row.Type, row.Key, row.Title, row.Namespace, row.Status, row.Release, row.Author, row.Assignee, row.Version, row.Metadata, row.ArchivedAt, row.CreatedAt, row.UpdatedAt),
			Mode:   core.TestcaseMode(row.Mode),
		})
	}
	return testcases, nil
}

func (r *reader) GetTestrunByKey(ctx context.Context, key string) (*core.Testrun, error) {
	row, err := r.q.GetTestrunByKey(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("get testrun by key %q: %w", key, mapError(err))
	}

	testrun := testrunFromRow(row)
	return &testrun, nil
}

func (r *reader) ListTestruns(ctx context.Context, filter core.TestrunFilter) (core.Page[core.Testrun], error) {
	filter = normalizeTestrunFilter(filter)

	rows, err := r.q.ListTestruns(ctx, sqlcdb.ListTestrunsParams{
		SuiteOid:  optionalString(filter.SuiteOID),
		SprintOid: optionalString(filter.SprintOID),
		Release:   optionalString(filter.Release),
		Status:    optionalTestrunStatus(filter.Status),
	})
	if err != nil {
		return core.Page[core.Testrun]{}, fmt.Errorf("list testruns: %w", mapError(err))
	}

	testruns := make([]core.Testrun, 0, len(rows))
	for _, row := range rows {
		testruns = append(testruns, testrunFromRow(row))
	}
	return paginate(testruns, filter.Limit, filter.Offset), nil
}

func (r *reader) ListTestrunResults(ctx context.Context, runID string) ([]core.TestrunResult, error) {
	rows, err := r.q.ListTestrunResults(ctx, runID)
	if err != nil {
		return nil, fmt.Errorf("list results for testrun %q: %w", runID, mapError(err))
	}

	results := make([]core.TestrunResult, 0, len(rows))
	for _, row := range rows {
		results = append(results, core.TestrunResult{
			ID:        row.ID,
			RunID:     row.RunID,
			CaseOID:   row.CaseOid,
			CaseKey:   row.CaseKey,
			CaseTitle: row.CaseTitle,
			Status:    core.TestResultStatus(row.Status),
			Notes:     nullStringPointer(row.Notes),
			CreatedAt: row.CreatedAt,
		})
	}
	return results, nil
}

func (r *reader) GetWikiByKeyOrSlug(ctx context.Context, ref string) (*core.Wiki, error) {
	row, err := r.q.GetWikiByKey(ctx, ref)
	if err == nil {
		wiki := core.Wiki{
			Object: objectFromFields(row.ID, row.Type, row.Key, row.Title, row.Namespace, row.Status, row.Release, row.Author, row.Assignee, row.Version, row.Metadata, row.ArchivedAt, row.CreatedAt, row.UpdatedAt),
			Slug:   row.Slug,
		}
		return &wiki, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("get wiki by key %q: %w", ref, mapError(err))
	}

	slugRow, err := r.q.GetWikiBySlug(ctx, ref)
	if err != nil {
		return nil, fmt.Errorf("get wiki by key or slug %q: %w", ref, mapError(err))
	}
	wiki := core.Wiki{
		Object: objectFromFields(slugRow.ID, slugRow.Type, slugRow.Key, slugRow.Title, slugRow.Namespace, slugRow.Status, slugRow.Release, slugRow.Author, slugRow.Assignee, slugRow.Version, slugRow.Metadata, slugRow.ArchivedAt, slugRow.CreatedAt, slugRow.UpdatedAt),
		Slug:   slugRow.Slug,
	}
	return &wiki, nil
}

func (r *reader) ListWikis(ctx context.Context, filter core.ListFilter) (core.Page[core.Wiki], error) {
	filter, err := normalizeFilter(filter)
	if err != nil {
		return core.Page[core.Wiki]{}, err
	}

	rows, err := r.q.ListWikis(ctx, sqlcdb.ListWikisParams{
		Status:    optionalString(filter.Status),
		Namespace: optionalString(filter.Namespace),
		Release:   optionalString(filter.Release),
		Assignee:  optionalString(filter.Assignee),
		ProjectID: optionalString(filter.ProjectID),
		SprintID:  optionalString(filter.SprintID),
		Tag:       optionalString(filter.Tag),
	})
	if err != nil {
		return core.Page[core.Wiki]{}, fmt.Errorf("list wikis: %w", mapError(err))
	}

	wikis := make([]core.Wiki, 0, len(rows))
	for _, row := range rows {
		wikis = append(wikis, core.Wiki{
			Object: objectFromFields(row.ID, row.Type, row.Key, row.Title, row.Namespace, row.Status, row.Release, row.Author, row.Assignee, row.Version, row.Metadata, row.ArchivedAt, row.CreatedAt, row.UpdatedAt),
			Slug:   row.Slug,
		})
	}
	sortWikis(wikis, filter.SortBy, filter.SortDesc)
	return paginate(wikis, filter.Limit, filter.Offset), nil
}

func (r *reader) GetSkillByKeyOrSlug(ctx context.Context, ref string) (*core.Skill, error) {
	row, err := r.q.GetSkillByKey(ctx, ref)
	if err == nil {
		skill := core.Skill{
			Object: objectFromFields(row.ID, row.Type, row.Key, row.Title, row.Namespace, row.Status, row.Release, row.Author, row.Assignee, row.Version, row.Metadata, row.ArchivedAt, row.CreatedAt, row.UpdatedAt),
			Slug:   row.Slug,
		}
		return &skill, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("get skill by key %q: %w", ref, mapError(err))
	}

	slugRow, err := r.q.GetSkillBySlug(ctx, ref)
	if err != nil {
		return nil, fmt.Errorf("get skill by key or slug %q: %w", ref, mapError(err))
	}
	skill := core.Skill{
		Object: objectFromFields(slugRow.ID, slugRow.Type, slugRow.Key, slugRow.Title, slugRow.Namespace, slugRow.Status, slugRow.Release, slugRow.Author, slugRow.Assignee, slugRow.Version, slugRow.Metadata, slugRow.ArchivedAt, slugRow.CreatedAt, slugRow.UpdatedAt),
		Slug:   slugRow.Slug,
	}
	return &skill, nil
}

func (r *reader) ListSkills(ctx context.Context, filter core.ListFilter) (core.Page[core.Skill], error) {
	filter, err := normalizeFilter(filter)
	if err != nil {
		return core.Page[core.Skill]{}, err
	}

	rows, err := r.q.ListSkills(ctx, sqlcdb.ListSkillsParams{
		Status:    optionalString(filter.Status),
		Namespace: optionalString(filter.Namespace),
		Release:   optionalString(filter.Release),
		Assignee:  optionalString(filter.Assignee),
		ProjectID: optionalString(filter.ProjectID),
		SprintID:  optionalString(filter.SprintID),
		Tag:       optionalString(filter.Tag),
	})
	if err != nil {
		return core.Page[core.Skill]{}, fmt.Errorf("list skills: %w", mapError(err))
	}

	skills := make([]core.Skill, 0, len(rows))
	for _, row := range rows {
		skills = append(skills, core.Skill{
			Object: objectFromFields(row.ID, row.Type, row.Key, row.Title, row.Namespace, row.Status, row.Release, row.Author, row.Assignee, row.Version, row.Metadata, row.ArchivedAt, row.CreatedAt, row.UpdatedAt),
			Slug:   row.Slug,
		})
	}
	sortSkills(skills, filter.SortBy, filter.SortDesc)
	return paginate(skills, filter.Limit, filter.Offset), nil
}

func (r *reader) GetProfileByKeyOrSlug(ctx context.Context, ref string) (*core.Profile, error) {
	row, err := r.q.GetProfileByKey(ctx, ref)
	if err == nil {
		profile := core.Profile{
			Object: objectFromFields(row.ID, row.Type, row.Key, row.Title, row.Namespace, row.Status, row.Release, row.Author, row.Assignee, row.Version, row.Metadata, row.ArchivedAt, row.CreatedAt, row.UpdatedAt),
			Slug:   row.Slug,
			Role:   nullStringPointer(row.Role),
		}
		return &profile, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("get profile by key %q: %w", ref, mapError(err))
	}

	slugRow, err := r.q.GetProfileBySlug(ctx, ref)
	if err != nil {
		return nil, fmt.Errorf("get profile by key or slug %q: %w", ref, mapError(err))
	}
	profile := core.Profile{
		Object: objectFromFields(slugRow.ID, slugRow.Type, slugRow.Key, slugRow.Title, slugRow.Namespace, slugRow.Status, slugRow.Release, slugRow.Author, slugRow.Assignee, slugRow.Version, slugRow.Metadata, slugRow.ArchivedAt, slugRow.CreatedAt, slugRow.UpdatedAt),
		Slug:   slugRow.Slug,
		Role:   nullStringPointer(slugRow.Role),
	}
	return &profile, nil
}

func (r *reader) ListProfiles(ctx context.Context, filter core.ListFilter) (core.Page[core.Profile], error) {
	filter, err := normalizeFilter(filter)
	if err != nil {
		return core.Page[core.Profile]{}, err
	}

	rows, err := r.q.ListProfiles(ctx, sqlcdb.ListProfilesParams{
		Status:    optionalString(filter.Status),
		Namespace: optionalString(filter.Namespace),
		Release:   optionalString(filter.Release),
		Assignee:  optionalString(filter.Assignee),
		ProjectID: optionalString(filter.ProjectID),
		SprintID:  optionalString(filter.SprintID),
		Tag:       optionalString(filter.Tag),
	})
	if err != nil {
		return core.Page[core.Profile]{}, fmt.Errorf("list profiles: %w", mapError(err))
	}

	profiles := make([]core.Profile, 0, len(rows))
	for _, row := range rows {
		profiles = append(profiles, core.Profile{
			Object: objectFromFields(row.ID, row.Type, row.Key, row.Title, row.Namespace, row.Status, row.Release, row.Author, row.Assignee, row.Version, row.Metadata, row.ArchivedAt, row.CreatedAt, row.UpdatedAt),
			Slug:   row.Slug,
			Role:   nullStringPointer(row.Role),
		})
	}
	sortProfiles(profiles, filter.SortBy, filter.SortDesc)
	return paginate(profiles, filter.Limit, filter.Offset), nil
}

func (r *reader) ListProfileSkills(ctx context.Context, profileOID string) ([]core.Skill, error) {
	rows, err := r.q.ListProfileSkills(ctx, profileOID)
	if err != nil {
		return nil, fmt.Errorf("list skills for profile %q: %w", profileOID, mapError(err))
	}

	skills := make([]core.Skill, 0, len(rows))
	for _, row := range rows {
		skills = append(skills, core.Skill{
			Object: objectFromFields(row.ID, row.Type, row.Key, row.Title, row.Namespace, row.Status, row.Release, row.Author, row.Assignee, row.Version, row.Metadata, row.ArchivedAt, row.CreatedAt, row.UpdatedAt),
			Slug:   row.Slug,
		})
	}
	return skills, nil
}

func (r *reader) GetMemoryByKey(ctx context.Context, key string) (*core.Memory, error) {
	row, err := r.q.GetMemoryByKey(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("get memory by key %q: %w", key, mapError(err))
	}

	memory := core.Memory{
		Object: objectFromFields(row.ID, row.Type, row.Key, row.Title, row.Namespace, row.Status, row.Release, row.Author, row.Assignee, row.Version, row.Metadata, row.ArchivedAt, row.CreatedAt, row.UpdatedAt),
		Scope:  row.Scope,
	}
	return &memory, nil
}

func (r *reader) ListMemories(ctx context.Context, filter core.ListFilter) (core.Page[core.Memory], error) {
	filter, err := normalizeFilter(filter)
	if err != nil {
		return core.Page[core.Memory]{}, err
	}

	rows, err := r.q.ListMemories(ctx, sqlcdb.ListMemoriesParams{
		Status:    optionalString(filter.Status),
		Namespace: optionalString(filter.Namespace),
		Release:   optionalString(filter.Release),
		Assignee:  optionalString(filter.Assignee),
		Scope:     optionalString(filter.Scope),
		ProjectID: optionalString(filter.ProjectID),
		SprintID:  optionalString(filter.SprintID),
		Tag:       optionalString(filter.Tag),
	})
	if err != nil {
		return core.Page[core.Memory]{}, fmt.Errorf("list memories: %w", mapError(err))
	}

	memories := make([]core.Memory, 0, len(rows))
	for _, row := range rows {
		memories = append(memories, core.Memory{
			Object: objectFromFields(row.ID, row.Type, row.Key, row.Title, row.Namespace, row.Status, row.Release, row.Author, row.Assignee, row.Version, row.Metadata, row.ArchivedAt, row.CreatedAt, row.UpdatedAt),
			Scope:  row.Scope,
		})
	}
	sortMemories(memories, filter.SortBy, filter.SortDesc)
	return paginate(memories, filter.Limit, filter.Offset), nil
}

func (r *reader) GetGoalByKey(ctx context.Context, key string) (*core.Goal, error) {
	row, err := r.q.GetGoalByKey(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("get goal by key %q: %w", key, mapError(err))
	}
	goal := core.Goal{Object: objectFromRow(row)}
	return &goal, nil
}

func (r *reader) ListGoals(ctx context.Context, filter core.ListFilter) (core.Page[core.Goal], error) {
	filter, err := normalizeFilter(filter)
	if err != nil {
		return core.Page[core.Goal]{}, err
	}

	rows, err := r.q.ListGoals(ctx, sqlcdb.ListGoalsParams{
		Status:    optionalString(filter.Status),
		Namespace: optionalString(filter.Namespace),
		Release:   optionalString(filter.Release),
		Assignee:  optionalString(filter.Assignee),
		ProjectID: optionalString(filter.ProjectID),
		SprintID:  optionalString(filter.SprintID),
		Tag:       optionalString(filter.Tag),
	})
	if err != nil {
		return core.Page[core.Goal]{}, fmt.Errorf("list goals: %w", mapError(err))
	}

	goals := make([]core.Goal, 0, len(rows))
	for _, row := range rows {
		goals = append(goals, core.Goal{Object: objectFromRow(row)})
	}
	sortGoals(goals, filter.SortBy, filter.SortDesc)
	return paginate(goals, filter.Limit, filter.Offset), nil
}

func (r *reader) ListObjectTags(ctx context.Context, objectOID string) ([]core.Tag, error) {
	rows, err := r.q.ListObjectTags(ctx, objectOID)
	if err != nil {
		return nil, fmt.Errorf("list tags for object %q: %w", objectOID, mapError(err))
	}

	tags := make([]core.Tag, 0, len(rows))
	for _, row := range rows {
		tags = append(tags, core.Tag{ID: row.ID, Name: row.Name, CreatedAt: row.CreatedAt})
	}
	return tags, nil
}

func (r *reader) ListTags(ctx context.Context) ([]core.TagUsage, error) {
	rows, err := r.q.ListTags(ctx)
	if err != nil {
		return nil, fmt.Errorf("list tags: %w", mapError(err))
	}

	usage := make([]core.TagUsage, 0, len(rows))
	for _, row := range rows {
		usage = append(usage, core.TagUsage{Name: row.Name, ObjectCount: int(row.ObjectCount)})
	}
	return usage, nil
}

func (r *reader) GetTagByName(ctx context.Context, name string) (*core.Tag, error) {
	row, err := r.q.GetTagByName(ctx, name)
	if err != nil {
		return nil, fmt.Errorf("get tag by name %q: %w", name, mapError(err))
	}
	tag := core.Tag{ID: row.ID, Name: row.Name, CreatedAt: row.CreatedAt}
	return &tag, nil
}

func (r *reader) GetCommentByKey(ctx context.Context, key string) (*core.Comment, error) {
	row, err := r.q.GetCommentByKey(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("get comment by key %q: %w", key, mapError(err))
	}
	comment := commentFromFields(row.ID, row.Key, row.Oid, row.ObjectKey, row.Author, row.Body, row.CreatedAt, row.UpdatedAt)
	return &comment, nil
}

func (r *reader) ListComments(ctx context.Context, objectOID string) ([]core.Comment, error) {
	rows, err := r.q.ListComments(ctx, objectOID)
	if err != nil {
		return nil, fmt.Errorf("list comments for object %q: %w", objectOID, mapError(err))
	}

	comments := make([]core.Comment, 0, len(rows))
	for _, row := range rows {
		comments = append(comments, commentFromFields(row.ID, row.Key, row.Oid, row.ObjectKey, row.Author, row.Body, row.CreatedAt, row.UpdatedAt))
	}
	return comments, nil
}

// txStore implementa core.Transaction sobre una conexión ya abierta en BEGIN IMMEDIATE.
type txStore struct {
	*reader
}

var _ core.Transaction = (*txStore)(nil)

func (t *txStore) NextSequence(ctx context.Context, objectType core.ObjectType) (int, error) {
	value, err := t.q.BumpSequence(ctx, string(objectType))
	if err != nil {
		return 0, fmt.Errorf("next sequence for %q: %w", objectType, mapError(err))
	}
	return int(value), nil
}

func (t *txStore) InsertObject(ctx context.Context, object core.Object) error {
	if object.Version <= 0 {
		object.Version = 1
	}

	err := t.q.InsertObject(ctx, sqlcdb.InsertObjectParams{
		ID:         object.ID,
		ObjectType: string(object.Type),
		ObjectKey:  object.Key,
		Title:      object.Title,
		Namespace:  pointerNullString(object.Namespace),
		Status:     object.Status,
		Release:    pointerNullString(object.Release),
		Author:     object.Author,
		Assignee:   pointerNullString(object.Assignee),
		Version:    int64(object.Version),
		Metadata:   pointerNullString(object.Metadata),
		ArchivedAt: pointerNullString(object.ArchivedAt),
		CreatedAt:  object.CreatedAt,
		UpdatedAt:  object.UpdatedAt,
	})
	if err != nil {
		return fmt.Errorf("insert object %q: %w", object.Key, mapError(err))
	}
	return nil
}

func (t *txStore) UpdateObject(ctx context.Context, object core.Object, expectedVersion int) error {
	affected, err := t.q.UpdateObject(ctx, sqlcdb.UpdateObjectParams{
		Title:           object.Title,
		Namespace:       pointerNullString(object.Namespace),
		Status:          object.Status,
		Release:         pointerNullString(object.Release),
		Assignee:        pointerNullString(object.Assignee),
		Metadata:        pointerNullString(object.Metadata),
		ArchivedAt:      pointerNullString(object.ArchivedAt),
		UpdatedAt:       object.UpdatedAt,
		ID:              object.ID,
		ExpectedVersion: int64(expectedVersion),
	})
	if err != nil {
		return fmt.Errorf("update object %q: %w", object.ID, mapError(err))
	}
	if affected > 0 {
		return nil
	}

	if _, lookupErr := t.q.GetObjectByID(ctx, object.ID); lookupErr != nil {
		return fmt.Errorf("update object %q: %w", object.ID, mapError(lookupErr))
	}
	return fmt.Errorf("update object %q at version %d: %w", object.ID, expectedVersion, core.ErrConflict)
}

func (t *txStore) InsertProject(ctx context.Context, project core.Project) error {
	err := t.q.InsertProject(ctx, sqlcdb.InsertProjectParams{
		Oid:     project.ID,
		Slug:    project.Slug,
		RepoUrl: pointerNullString(project.RepoURL),
	})
	if err != nil {
		return fmt.Errorf("insert project %q: %w", project.Key, mapError(err))
	}
	return nil
}

func (t *txStore) UpdateProject(ctx context.Context, project core.Project) error {
	affected, err := t.q.UpdateProject(ctx, sqlcdb.UpdateProjectParams{
		Slug:    project.Slug,
		RepoUrl: pointerNullString(project.RepoURL),
		Oid:     project.ID,
	})
	if err != nil {
		return fmt.Errorf("update project %q: %w", project.Key, mapError(err))
	}
	if affected == 0 {
		return fmt.Errorf("update project %q: %w", project.Key, core.ErrNotFound)
	}
	return nil
}

func (t *txStore) InsertIssue(ctx context.Context, issue core.Issue) error {
	err := t.q.InsertIssue(ctx, sqlcdb.InsertIssueParams{
		Oid:       issue.ID,
		IssueType: string(issue.IssueType),
	})
	if err != nil {
		return fmt.Errorf("insert issue %q: %w", issue.Key, mapError(err))
	}
	return nil
}

func (t *txStore) UpdateIssue(ctx context.Context, issue core.Issue) error {
	affected, err := t.q.UpdateIssue(ctx, sqlcdb.UpdateIssueParams{
		IssueType: string(issue.IssueType),
		Oid:       issue.ID,
	})
	if err != nil {
		return fmt.Errorf("update issue %q: %w", issue.Key, mapError(err))
	}
	if affected == 0 {
		return fmt.Errorf("update issue %q: %w", issue.Key, core.ErrNotFound)
	}
	return nil
}

func (t *txStore) InsertTask(ctx context.Context, task core.Task) error {
	err := t.q.InsertTask(ctx, sqlcdb.InsertTaskParams{
		Oid:         task.ID,
		TaskType:    string(task.TaskType),
		ExternalRef: pointerNullString(task.ExternalRef),
	})
	if err != nil {
		return fmt.Errorf("insert task %q: %w", task.Key, mapError(err))
	}
	return nil
}

func (t *txStore) UpdateTask(ctx context.Context, task core.Task) error {
	affected, err := t.q.UpdateTask(ctx, sqlcdb.UpdateTaskParams{
		TaskType:    string(task.TaskType),
		ExternalRef: pointerNullString(task.ExternalRef),
		Oid:         task.ID,
	})
	if err != nil {
		return fmt.Errorf("update task %q: %w", task.Key, mapError(err))
	}
	if affected == 0 {
		return fmt.Errorf("update task %q: %w", task.Key, core.ErrNotFound)
	}
	return nil
}

func (t *txStore) ClaimTask(ctx context.Context, oid string, assignee string, now string) error {
	affected, err := t.q.ClaimTask(ctx, sqlcdb.ClaimTaskParams{
		Assignee:  sql.NullString{String: assignee, Valid: true},
		UpdatedAt: now,
		Oid:       oid,
	})
	if err != nil {
		return fmt.Errorf("claim task %q: %w", oid, mapError(err))
	}
	if affected > 0 {
		return nil
	}

	object, lookupErr := t.q.GetObjectByID(ctx, oid)
	if lookupErr != nil {
		return fmt.Errorf("claim task %q: %w", oid, mapError(lookupErr))
	}
	if object.Type != string(core.TypeTask) {
		return fmt.Errorf("claim task %q: %w", oid, core.ErrNotFound)
	}
	return fmt.Errorf("claim task %q: %w", oid, core.ErrConflict)
}

func (t *txStore) ReleaseTask(ctx context.Context, oid string, now string) error {
	affected, err := t.q.ReleaseTask(ctx, sqlcdb.ReleaseTaskParams{
		UpdatedAt: now,
		Oid:       oid,
	})
	if err != nil {
		return fmt.Errorf("release task %q: %w", oid, mapError(err))
	}
	if affected == 0 {
		return fmt.Errorf("release task %q: %w", oid, core.ErrNotFound)
	}
	return nil
}

func (t *txStore) InsertSprint(ctx context.Context, sprint core.Sprint) error {
	err := t.q.InsertSprint(ctx, sqlcdb.InsertSprintParams{
		Oid:        sprint.ID,
		Goal:       sprint.Goal,
		Acceptance: pointerNullString(sprint.Acceptance),
		StartsAt:   pointerNullString(sprint.StartsAt),
		EndsAt:     pointerNullString(sprint.EndsAt),
	})
	if err != nil {
		return fmt.Errorf("insert sprint %q: %w", sprint.Key, mapError(err))
	}
	return nil
}

func (t *txStore) UpdateSprint(ctx context.Context, sprint core.Sprint) error {
	affected, err := t.q.UpdateSprint(ctx, sqlcdb.UpdateSprintParams{
		Goal:       sprint.Goal,
		Acceptance: pointerNullString(sprint.Acceptance),
		StartsAt:   pointerNullString(sprint.StartsAt),
		EndsAt:     pointerNullString(sprint.EndsAt),
		Oid:        sprint.ID,
	})
	if err != nil {
		return fmt.Errorf("update sprint %q: %w", sprint.Key, mapError(err))
	}
	if affected == 0 {
		return fmt.Errorf("update sprint %q: %w", sprint.Key, core.ErrNotFound)
	}
	return nil
}

func (t *txStore) InsertTestcase(ctx context.Context, testcase core.Testcase) error {
	err := t.q.InsertTestcase(ctx, sqlcdb.InsertTestcaseParams{
		Oid:  testcase.ID,
		Mode: string(testcase.Mode),
	})
	if err != nil {
		return fmt.Errorf("insert testcase %q: %w", testcase.Key, mapError(err))
	}
	return nil
}

func (t *txStore) UpdateTestcase(ctx context.Context, testcase core.Testcase) error {
	affected, err := t.q.UpdateTestcase(ctx, sqlcdb.UpdateTestcaseParams{
		Mode: string(testcase.Mode),
		Oid:  testcase.ID,
	})
	if err != nil {
		return fmt.Errorf("update testcase %q: %w", testcase.Key, mapError(err))
	}
	if affected == 0 {
		return fmt.Errorf("update testcase %q: %w", testcase.Key, core.ErrNotFound)
	}
	return nil
}

func (t *txStore) InsertTestsuite(ctx context.Context, suite core.Testsuite) error {
	if err := t.q.InsertTestsuite(ctx, suite.ID); err != nil {
		return fmt.Errorf("insert testsuite %q: %w", suite.Key, mapError(err))
	}
	return nil
}

func (t *txStore) AddSuiteCase(ctx context.Context, suiteOID string, caseOID string) error {
	position, err := t.q.GetNextSuiteCasePosition(ctx, suiteOID)
	if err != nil {
		return fmt.Errorf("next position for testsuite %q: %w", suiteOID, mapError(err))
	}
	err = t.q.AddSuiteCase(ctx, sqlcdb.AddSuiteCaseParams{
		SuiteOid: suiteOID,
		CaseOid:  caseOID,
		Position: position,
	})
	if err != nil {
		return fmt.Errorf("add testcase %q to testsuite %q: %w", caseOID, suiteOID, mapError(err))
	}
	return nil
}

func (t *txStore) RemoveSuiteCase(ctx context.Context, suiteOID string, caseOID string) error {
	affected, err := t.q.RemoveSuiteCase(ctx, sqlcdb.RemoveSuiteCaseParams{
		SuiteOid: suiteOID,
		CaseOid:  caseOID,
	})
	if err != nil {
		return fmt.Errorf("remove testcase %q from testsuite %q: %w", caseOID, suiteOID, mapError(err))
	}
	if affected == 0 {
		return fmt.Errorf("remove testcase %q from testsuite %q: %w", caseOID, suiteOID, core.ErrNotFound)
	}
	return nil
}

func (t *txStore) InsertTestrun(ctx context.Context, testrun core.Testrun) error {
	err := t.q.InsertTestrun(ctx, sqlcdb.InsertTestrunParams{
		ID:          testrun.ID,
		Key:         testrun.Key,
		Title:       testrun.Title,
		SuiteOid:    pointerNullString(testrun.SuiteOID),
		SprintOid:   pointerNullString(testrun.SprintOID),
		Release:     pointerNullString(testrun.Release),
		CommitSha:   pointerNullString(testrun.CommitSHA),
		Status:      string(testrun.Status),
		Executor:    testrun.Executor,
		Verdict:     pointerNullString(testrun.Verdict),
		Notes:       pointerNullString(testrun.Notes),
		CreatedAt:   testrun.CreatedAt,
		CompletedAt: pointerNullString(testrun.CompletedAt),
	})
	if err != nil {
		return fmt.Errorf("insert testrun %q: %w", testrun.Key, mapError(err))
	}
	return nil
}

func (t *txStore) UpdateTestrun(ctx context.Context, testrun core.Testrun) error {
	affected, err := t.q.UpdateTestrun(ctx, sqlcdb.UpdateTestrunParams{
		Title:       testrun.Title,
		SuiteOid:    pointerNullString(testrun.SuiteOID),
		SprintOid:   pointerNullString(testrun.SprintOID),
		Release:     pointerNullString(testrun.Release),
		CommitSha:   pointerNullString(testrun.CommitSHA),
		Status:      string(testrun.Status),
		Verdict:     pointerNullString(testrun.Verdict),
		Notes:       pointerNullString(testrun.Notes),
		CompletedAt: pointerNullString(testrun.CompletedAt),
		ID:          testrun.ID,
	})
	if err != nil {
		return fmt.Errorf("update testrun %q: %w", testrun.Key, mapError(err))
	}
	if affected == 0 {
		return fmt.Errorf("update testrun %q: %w", testrun.Key, core.ErrNotFound)
	}
	return nil
}

func (t *txStore) UpsertTestrunResult(ctx context.Context, result core.TestrunResult) error {
	err := t.q.UpsertTestrunResult(ctx, sqlcdb.UpsertTestrunResultParams{
		ID:        result.ID,
		RunID:     result.RunID,
		CaseOid:   result.CaseOID,
		Status:    string(result.Status),
		Notes:     pointerNullString(result.Notes),
		CreatedAt: result.CreatedAt,
	})
	if err != nil {
		return fmt.Errorf("upsert result for testrun %q: %w", result.RunID, mapError(err))
	}
	return nil
}

func (t *txStore) InsertWiki(ctx context.Context, wiki core.Wiki) error {
	if err := t.q.InsertWiki(ctx, sqlcdb.InsertWikiParams{Oid: wiki.ID, Slug: wiki.Slug}); err != nil {
		return fmt.Errorf("insert wiki %q: %w", wiki.Key, mapError(err))
	}
	return nil
}

func (t *txStore) InsertSkill(ctx context.Context, skill core.Skill) error {
	if err := t.q.InsertSkill(ctx, sqlcdb.InsertSkillParams{Oid: skill.ID, Slug: skill.Slug}); err != nil {
		return fmt.Errorf("insert skill %q: %w", skill.Key, mapError(err))
	}
	return nil
}

func (t *txStore) InsertProfile(ctx context.Context, profile core.Profile) error {
	err := t.q.InsertProfile(ctx, sqlcdb.InsertProfileParams{
		Oid:  profile.ID,
		Slug: profile.Slug,
		Role: pointerNullString(profile.Role),
	})
	if err != nil {
		return fmt.Errorf("insert profile %q: %w", profile.Key, mapError(err))
	}
	return nil
}

func (t *txStore) UpdateProfile(ctx context.Context, profile core.Profile) error {
	affected, err := t.q.UpdateProfile(ctx, sqlcdb.UpdateProfileParams{
		Slug: profile.Slug,
		Role: pointerNullString(profile.Role),
		Oid:  profile.ID,
	})
	if err != nil {
		return fmt.Errorf("update profile %q: %w", profile.Key, mapError(err))
	}
	if affected == 0 {
		return fmt.Errorf("update profile %q: %w", profile.Key, core.ErrNotFound)
	}
	return nil
}

func (t *txStore) AddProfileSkill(ctx context.Context, profileOID string, skillOID string) error {
	position, err := t.q.GetNextProfileSkillPosition(ctx, profileOID)
	if err != nil {
		return fmt.Errorf("next position for profile %q: %w", profileOID, mapError(err))
	}
	err = t.q.AddProfileSkill(ctx, sqlcdb.AddProfileSkillParams{
		ProfileOid: profileOID,
		SkillOid:   skillOID,
		Position:   position,
	})
	if err != nil {
		return fmt.Errorf("add skill %q to profile %q: %w", skillOID, profileOID, mapError(err))
	}
	return nil
}

func (t *txStore) RemoveProfileSkill(ctx context.Context, profileOID string, skillOID string) error {
	affected, err := t.q.RemoveProfileSkill(ctx, sqlcdb.RemoveProfileSkillParams{
		ProfileOid: profileOID,
		SkillOid:   skillOID,
	})
	if err != nil {
		return fmt.Errorf("remove skill %q from profile %q: %w", skillOID, profileOID, mapError(err))
	}
	if affected == 0 {
		return fmt.Errorf("remove skill %q from profile %q: %w", skillOID, profileOID, core.ErrNotFound)
	}
	return nil
}

func (t *txStore) InsertMemory(ctx context.Context, memory core.Memory) error {
	err := t.q.InsertMemory(ctx, sqlcdb.InsertMemoryParams{
		Oid:   memory.ID,
		Scope: memory.Scope,
	})
	if err != nil {
		return fmt.Errorf("insert memory %q: %w", memory.Key, mapError(err))
	}
	return nil
}

func (t *txStore) UpdateMemory(ctx context.Context, memory core.Memory) error {
	affected, err := t.q.UpdateMemory(ctx, sqlcdb.UpdateMemoryParams{
		Scope: memory.Scope,
		Oid:   memory.ID,
	})
	if err != nil {
		return fmt.Errorf("update memory %q: %w", memory.Key, mapError(err))
	}
	if affected == 0 {
		return fmt.Errorf("update memory %q: %w", memory.Key, core.ErrNotFound)
	}
	return nil
}

func (t *txStore) InsertGoal(ctx context.Context, goal core.Goal) error {
	if err := t.q.InsertGoal(ctx, goal.ID); err != nil {
		return fmt.Errorf("insert goal %q: %w", goal.Key, mapError(err))
	}
	return nil
}

func (t *txStore) InsertTag(ctx context.Context, tag core.Tag) error {
	err := t.q.InsertTag(ctx, sqlcdb.InsertTagParams{
		ID:        tag.ID,
		Name:      tag.Name,
		CreatedAt: tag.CreatedAt,
	})
	if err != nil {
		return fmt.Errorf("insert tag %q: %w", tag.Name, mapError(err))
	}
	return nil
}

func (t *txStore) AddObjectTag(ctx context.Context, oid string, tagID string, now string) error {
	err := t.q.AddObjectTag(ctx, sqlcdb.AddObjectTagParams{
		Oid:       oid,
		TagID:     tagID,
		CreatedAt: now,
	})
	if err != nil {
		return fmt.Errorf("add tag %q to object %q: %w", tagID, oid, mapError(err))
	}
	return nil
}

func (t *txStore) RemoveObjectTag(ctx context.Context, oid string, tagID string) error {
	affected, err := t.q.RemoveObjectTag(ctx, sqlcdb.RemoveObjectTagParams{
		Oid:   oid,
		TagID: tagID,
	})
	if err != nil {
		return fmt.Errorf("remove tag %q from object %q: %w", tagID, oid, mapError(err))
	}
	if affected == 0 {
		return fmt.Errorf("remove tag %q from object %q: %w", tagID, oid, core.ErrNotFound)
	}
	return nil
}

func (t *txStore) DeleteTagIfUnused(ctx context.Context, tagID string) error {
	if _, err := t.q.DeleteTagIfUnused(ctx, tagID); err != nil {
		return fmt.Errorf("delete unused tag %q: %w", tagID, mapError(err))
	}
	return nil
}

func (t *txStore) InsertComment(ctx context.Context, comment core.Comment) error {
	err := t.q.InsertComment(ctx, sqlcdb.InsertCommentParams{
		ID:        comment.ID,
		Key:       comment.Key,
		Oid:       comment.OID,
		Author:    comment.Author,
		Body:      comment.Body,
		CreatedAt: comment.CreatedAt,
		UpdatedAt: comment.UpdatedAt,
	})
	if err != nil {
		return fmt.Errorf("insert comment %q: %w", comment.Key, mapError(err))
	}
	return nil
}

func (t *txStore) UpdateCommentBody(ctx context.Context, id string, body string, now string) error {
	affected, err := t.q.UpdateCommentBody(ctx, sqlcdb.UpdateCommentBodyParams{
		Body:      body,
		UpdatedAt: now,
		ID:        id,
	})
	if err != nil {
		return fmt.Errorf("update comment %q: %w", id, mapError(err))
	}
	if affected == 0 {
		return fmt.Errorf("update comment %q: %w", id, core.ErrNotFound)
	}
	return nil
}

func (t *txStore) DeleteComment(ctx context.Context, id string) error {
	affected, err := t.q.DeleteComment(ctx, id)
	if err != nil {
		return fmt.Errorf("delete comment %q: %w", id, mapError(err))
	}
	if affected == 0 {
		return fmt.Errorf("delete comment %q: %w", id, core.ErrNotFound)
	}
	return nil
}

func (t *txStore) InsertContent(ctx context.Context, content core.Content) error {
	if !isValidContentType(content.ContentType) {
		return fmt.Errorf("insert content %q: invalid content type %q: %w", content.ID, content.ContentType, core.ErrInvalidInput)
	}

	err := t.q.InsertContent(ctx, sqlcdb.InsertContentParams{
		ID:          content.ID,
		Oid:         content.OID,
		Version:     int64(content.Version),
		ContentType: string(content.ContentType),
		Body:        content.Body,
		Author:      content.Author,
		CreatedAt:   content.CreatedAt,
	})
	if err != nil {
		return fmt.Errorf("insert content %q: %w", content.ID, mapError(err))
	}
	return nil
}

func (t *txStore) InsertLink(ctx context.Context, link core.Link) error {
	if !isValidLinkType(link.LinkType) {
		return fmt.Errorf("insert link %q: invalid link type %q: %w", link.ID, link.LinkType, core.ErrInvalidInput)
	}

	err := t.q.InsertLink(ctx, sqlcdb.InsertLinkParams{
		ID:        link.ID,
		SrcOid:    link.SrcOID,
		DstOid:    link.DstOID,
		LinkType:  string(link.LinkType),
		CreatedAt: link.CreatedAt,
	})
	if err != nil {
		return fmt.Errorf("insert link %q: %w", link.ID, mapError(err))
	}
	return nil
}

func (t *txStore) DeleteLink(ctx context.Context, srcOID string, linkType core.LinkType, dstOID string) error {
	if !isValidLinkType(linkType) {
		return fmt.Errorf("delete link: invalid link type %q: %w", linkType, core.ErrInvalidInput)
	}

	affected, err := t.q.DeleteLink(ctx, sqlcdb.DeleteLinkParams{
		SrcOid:   srcOID,
		LinkType: string(linkType),
		DstOid:   dstOID,
	})
	if err != nil {
		return fmt.Errorf("delete link %q -> %q: %w", srcOID, dstOID, mapError(err))
	}
	if affected == 0 {
		return fmt.Errorf("delete link %q -> %q: %w", srcOID, dstOID, core.ErrNotFound)
	}
	return nil
}

func (t *txStore) InsertActivity(ctx context.Context, activity core.Activity) error {
	err := t.q.InsertActivity(ctx, sqlcdb.InsertActivityParams{
		ID:        activity.ID,
		Oid:       pointerNullString(activity.OID),
		Actor:     activity.Actor,
		Action:    activity.Action,
		Field:     pointerNullString(activity.Field),
		OldVal:    pointerNullString(activity.OldVal),
		NewVal:    pointerNullString(activity.NewVal),
		Summary:   pointerNullString(activity.Summary),
		CreatedAt: activity.CreatedAt,
	})
	if err != nil {
		return fmt.Errorf("insert activity %q: %w", activity.ID, mapError(err))
	}
	return nil
}

func (t *txStore) EnsureUser(ctx context.Context, handle string, now string) error {
	err := t.q.EnsureUser(ctx, sqlcdb.EnsureUserParams{
		Handle:    handle,
		CreatedAt: now,
	})
	if err != nil {
		return fmt.Errorf("ensure user %q: %w", handle, mapError(err))
	}
	return nil
}

func objectFromRow(row sqlcdb.Object) core.Object {
	return objectFromFields(
		row.ID, row.Type, row.Key, row.Title, row.Namespace, row.Status, row.Release,
		row.Author, row.Assignee, row.Version, row.Metadata, row.ArchivedAt,
		row.CreatedAt, row.UpdatedAt,
	)
}

func objectFromFields(
	id string,
	objectType string,
	key string,
	title string,
	namespace sql.NullString,
	status string,
	release sql.NullString,
	author string,
	assignee sql.NullString,
	version int64,
	metadata sql.NullString,
	archivedAt sql.NullString,
	createdAt string,
	updatedAt string,
) core.Object {
	return core.Object{
		ID:         id,
		Type:       core.ObjectType(objectType),
		Key:        key,
		Title:      title,
		Namespace:  nullStringPointer(namespace),
		Status:     status,
		Release:    nullStringPointer(release),
		Author:     author,
		Assignee:   nullStringPointer(assignee),
		Version:    int(version),
		Metadata:   nullStringPointer(metadata),
		ArchivedAt: nullStringPointer(archivedAt),
		CreatedAt:  createdAt,
		UpdatedAt:  updatedAt,
	}
}

func testrunFromRow(row sqlcdb.Testrun) core.Testrun {
	return core.Testrun{
		ID:          row.ID,
		Key:         row.Key,
		Title:       row.Title,
		SuiteOID:    nullStringPointer(row.SuiteOid),
		SprintOID:   nullStringPointer(row.SprintOid),
		Release:     nullStringPointer(row.Release),
		CommitSHA:   nullStringPointer(row.CommitSha),
		Status:      core.TestrunStatus(row.Status),
		Executor:    row.Executor,
		Verdict:     nullStringPointer(row.Verdict),
		Notes:       nullStringPointer(row.Notes),
		CreatedAt:   row.CreatedAt,
		CompletedAt: nullStringPointer(row.CompletedAt),
	}
}

func commentFromFields(
	id string,
	key string,
	oid string,
	objectKey string,
	author string,
	body string,
	createdAt string,
	updatedAt string,
) core.Comment {
	return core.Comment{
		ID:        id,
		Key:       key,
		OID:       oid,
		ObjectKey: objectKey,
		Author:    author,
		Body:      body,
		CreatedAt: createdAt,
		UpdatedAt: updatedAt,
	}
}

func pointerNullString(value *string) sql.NullString {
	if value == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *value, Valid: true}
}

func nullStringPointer(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}

func optionalString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func optionalObjectType(value *core.ObjectType) any {
	if value == nil {
		return nil
	}
	return string(*value)
}

func optionalTaskType(value *core.TaskType) any {
	if value == nil {
		return nil
	}
	return string(*value)
}

func optionalTestcaseMode(value *core.TestcaseMode) any {
	if value == nil {
		return nil
	}
	return string(*value)
}

func optionalTestrunStatus(value *core.TestrunStatus) any {
	if value == nil {
		return nil
	}
	return string(*value)
}

func normalizeTestrunFilter(filter core.TestrunFilter) core.TestrunFilter {
	if filter.Limit <= 0 {
		filter.Limit = defaultPageLimit
	}
	if filter.Limit > maxPageLimit {
		filter.Limit = maxPageLimit
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	return filter
}

func isValidLinkType(linkType core.LinkType) bool {
	switch linkType {
	case core.LinkLinksTo, core.LinkBlocks, core.LinkDuplicates, core.LinkSupersedes:
		return true
	default:
		return false
	}
}

func isValidContentType(contentType core.ContentType) bool {
	switch contentType {
	case core.ContentMarkdown, core.ContentJSON, core.ContentText:
		return true
	default:
		return false
	}
}

func normalizeFilter(filter core.ListFilter) (core.ListFilter, error) {
	// La allowlist de SortBy evita SQL dinámico; el orden y la paginación se
	// aplican sobre el conjunto ya filtrado por la consulta tipada de sqlc.
	if filter.SortBy == "" {
		filter.SortBy = "created_at"
	}
	switch filter.SortBy {
	case "created_at", "updated_at", "key", "status", "title":
	default:
		return core.ListFilter{}, fmt.Errorf("sort by %q: %w", filter.SortBy, core.ErrInvalidInput)
	}

	if filter.Limit <= 0 {
		filter.Limit = defaultPageLimit
	}
	if filter.Limit > maxPageLimit {
		filter.Limit = maxPageLimit
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	return filter, nil
}

func sortObjects(objects []core.Object, sortBy string, descending bool) {
	sort.SliceStable(objects, func(i, j int) bool {
		comparison := compareObjects(objects[i], objects[j], sortBy)
		if descending {
			return comparison > 0
		}
		return comparison < 0
	})
}

func sortIssues(issues []core.Issue, sortBy string, descending bool) {
	sort.SliceStable(issues, func(i, j int) bool {
		comparison := compareObjects(issues[i].Object, issues[j].Object, sortBy)
		if descending {
			return comparison > 0
		}
		return comparison < 0
	})
}

func sortProjects(projects []core.Project, sortBy string, descending bool) {
	sort.SliceStable(projects, func(i, j int) bool {
		comparison := compareObjects(projects[i].Object, projects[j].Object, sortBy)
		if descending {
			return comparison > 0
		}
		return comparison < 0
	})
}

func sortSprints(sprints []core.Sprint, sortBy string, descending bool) {
	sort.SliceStable(sprints, func(i, j int) bool {
		comparison := compareObjects(sprints[i].Object, sprints[j].Object, sortBy)
		if descending {
			return comparison > 0
		}
		return comparison < 0
	})
}

func sortTasks(tasks []core.Task, sortBy string, descending bool) {
	sort.SliceStable(tasks, func(i, j int) bool {
		comparison := compareObjects(tasks[i].Object, tasks[j].Object, sortBy)
		if descending {
			return comparison > 0
		}
		return comparison < 0
	})
}

func sortTestcases(testcases []core.Testcase, sortBy string, descending bool) {
	sort.SliceStable(testcases, func(i, j int) bool {
		comparison := compareObjects(testcases[i].Object, testcases[j].Object, sortBy)
		if descending {
			return comparison > 0
		}
		return comparison < 0
	})
}

func sortTestsuites(suites []core.Testsuite, sortBy string, descending bool) {
	sort.SliceStable(suites, func(i, j int) bool {
		comparison := compareObjects(suites[i].Object, suites[j].Object, sortBy)
		if descending {
			return comparison > 0
		}
		return comparison < 0
	})
}

func sortWikis(wikis []core.Wiki, sortBy string, descending bool) {
	sort.SliceStable(wikis, func(i, j int) bool {
		comparison := compareObjects(wikis[i].Object, wikis[j].Object, sortBy)
		if descending {
			return comparison > 0
		}
		return comparison < 0
	})
}

func sortSkills(skills []core.Skill, sortBy string, descending bool) {
	sort.SliceStable(skills, func(i, j int) bool {
		comparison := compareObjects(skills[i].Object, skills[j].Object, sortBy)
		if descending {
			return comparison > 0
		}
		return comparison < 0
	})
}

func sortProfiles(profiles []core.Profile, sortBy string, descending bool) {
	sort.SliceStable(profiles, func(i, j int) bool {
		comparison := compareObjects(profiles[i].Object, profiles[j].Object, sortBy)
		if descending {
			return comparison > 0
		}
		return comparison < 0
	})
}

func sortMemories(memories []core.Memory, sortBy string, descending bool) {
	sort.SliceStable(memories, func(i, j int) bool {
		comparison := compareObjects(memories[i].Object, memories[j].Object, sortBy)
		if descending {
			return comparison > 0
		}
		return comparison < 0
	})
}

func sortGoals(goals []core.Goal, sortBy string, descending bool) {
	sort.SliceStable(goals, func(i, j int) bool {
		comparison := compareObjects(goals[i].Object, goals[j].Object, sortBy)
		if descending {
			return comparison > 0
		}
		return comparison < 0
	})
}

func compareObjects(left core.Object, right core.Object, sortBy string) int {
	var comparison int
	switch sortBy {
	case "key":
		comparison = strings.Compare(left.Key, right.Key)
	case "title":
		comparison = strings.Compare(left.Title, right.Title)
	case "status":
		comparison = strings.Compare(left.Status, right.Status)
	case "updated_at":
		comparison = strings.Compare(left.UpdatedAt, right.UpdatedAt)
	default:
		comparison = strings.Compare(left.CreatedAt, right.CreatedAt)
	}
	if comparison == 0 {
		comparison = strings.Compare(left.ID, right.ID)
	}
	return comparison
}

func paginate[T any](items []T, limit int, offset int) core.Page[T] {
	total := len(items)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}

	pageItems := items[offset:end]
	if pageItems == nil {
		pageItems = []T{}
	}
	return core.Page[T]{
		Items:  pageItems,
		Total:  total,
		Limit:  limit,
		Offset: offset,
	}
}

func mapError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("sqlite: %w", core.ErrNotFound)
	}

	var sqliteErr *sqlitedriver.Error
	if errors.As(err, &sqliteErr) {
		switch sqliteErr.Code() & 0xff {
		case 5, 6:
			return fmt.Errorf("sqlite: %w", core.ErrLocked)
		case 19:
			switch sqliteErr.Code() {
			case 1555, 2067:
				return fmt.Errorf("sqlite: %w", core.ErrConflict)
			default:
				return fmt.Errorf("sqlite: %w", core.ErrInvalidInput)
			}
		}
	}
	return err
}
