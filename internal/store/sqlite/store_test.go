package sqlite

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/wearemobi/shipyard/internal/core"
)

const testTimestamp = "2026-01-02T03:04:05Z"

func openTestStore(t *testing.T) *Store {
	t.Helper()

	return openTestStoreAt(t, filepath.Join(t.TempDir(), "shipyard.db"))
}

func openTestStoreAt(t *testing.T, dbPath string) *Store {
	t.Helper()

	store, err := Open(t.Context(), dbPath)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	})

	if err := store.Migrate(t.Context()); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
	return store
}

func seedUser(t *testing.T, store *Store, handle string) {
	t.Helper()

	err := store.Write(t.Context(), func(tx core.Transaction) error {
		return tx.EnsureUser(t.Context(), handle, testTimestamp)
	})
	if err != nil {
		t.Fatalf("EnsureUser(%q) error = %v", handle, err)
	}
}

func testObject(id string, key string, objectType core.ObjectType, title string, author string, status string, createdAt string) core.Object {
	return core.Object{
		ID:        id,
		Type:      objectType,
		Key:       key,
		Title:     title,
		Status:    status,
		Author:    author,
		Version:   1,
		CreatedAt: createdAt,
		UpdatedAt: createdAt,
	}
}

func insertObject(t *testing.T, store *Store, object core.Object) {
	t.Helper()

	err := store.Write(t.Context(), func(tx core.Transaction) error {
		return tx.InsertObject(t.Context(), object)
	})
	if err != nil {
		t.Fatalf("InsertObject(%q) error = %v", object.Key, err)
	}
}

func insertIssue(t *testing.T, store *Store, issue core.Issue) {
	t.Helper()

	err := store.Write(t.Context(), func(tx core.Transaction) error {
		if err := tx.InsertObject(t.Context(), issue.Object); err != nil {
			return err
		}
		return tx.InsertIssue(t.Context(), issue)
	})
	if err != nil {
		t.Fatalf("insert issue %q error = %v", issue.Key, err)
	}
}

func insertTask(t *testing.T, store *Store, task core.Task) {
	t.Helper()

	err := store.Write(t.Context(), func(tx core.Transaction) error {
		if err := tx.InsertObject(t.Context(), task.Object); err != nil {
			return err
		}
		return tx.InsertTask(t.Context(), task)
	})
	if err != nil {
		t.Fatalf("insert task %q error = %v", task.Key, err)
	}
}

func TestMigrateAndPragmas(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	ctx := t.Context()

	var journalMode string
	if err := store.db.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&journalMode); err != nil {
		t.Fatalf("PRAGMA journal_mode error = %v", err)
	}
	if !strings.EqualFold(journalMode, "wal") {
		t.Errorf("journal_mode = %q, want wal", journalMode)
	}

	var foreignKeys int
	if err := store.db.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&foreignKeys); err != nil {
		t.Fatalf("PRAGMA foreign_keys error = %v", err)
	}
	if foreignKeys != 1 {
		t.Errorf("foreign_keys = %d, want 1", foreignKeys)
	}

	var busyTimeout int
	if err := store.db.QueryRowContext(ctx, "PRAGMA busy_timeout").Scan(&busyTimeout); err != nil {
		t.Fatalf("PRAGMA busy_timeout error = %v", err)
	}
	if busyTimeout != 5000 {
		t.Errorf("busy_timeout = %d, want 5000", busyTimeout)
	}

	var schemaVersion int
	if err := store.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&schemaVersion); err != nil {
		t.Fatalf("PRAGMA user_version error = %v", err)
	}
	if schemaVersion != 1 {
		t.Errorf("user_version = %d, want 1", schemaVersion)
	}

	var statusCount int
	if err := store.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM type_statuses").Scan(&statusCount); err != nil {
		t.Fatalf("count type_statuses error = %v", err)
	}
	if statusCount != 21 {
		t.Errorf("type_statuses count = %d, want 21", statusCount)
	}

	var sequenceCount int
	if err := store.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sequences").Scan(&sequenceCount); err != nil {
		t.Fatalf("count sequences error = %v", err)
	}
	if sequenceCount != 5 {
		t.Errorf("sequences count = %d, want 5", sequenceCount)
	}

	for _, objectType := range []core.ObjectType{core.TypeProject, core.TypeIssue, core.TypeSpec, core.TypeTask, core.TypeSprint} {
		var nextValue int
		err := store.db.QueryRowContext(ctx, "SELECT next_val FROM sequences WHERE type = ?", string(objectType)).Scan(&nextValue)
		if err != nil {
			t.Fatalf("sequence %q error = %v", objectType, err)
		}
		if nextValue != 1 {
			t.Errorf("sequence %q = %d, want 1", objectType, nextValue)
		}
	}

	if err := store.Migrate(ctx); err != nil {
		t.Errorf("second Migrate() error = %v", err)
	}
}

func TestCTIIntegrity(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	seedUser(t, store, "alice")
	ctx := t.Context()

	valid, err := store.IsValidStatus(ctx, core.TypeTask, "open")
	if err != nil {
		t.Fatalf("IsValidStatus(open) error = %v", err)
	}
	if !valid {
		t.Error("IsValidStatus(task, open) = false, want true")
	}
	valid, err = store.IsValidStatus(ctx, core.TypeTask, "unknown")
	if err != nil {
		t.Fatalf("IsValidStatus(unknown) error = %v", err)
	}
	if valid {
		t.Error("IsValidStatus(task, unknown) = true, want false")
	}

	tests := []struct {
		name string
		run  func(tx core.Transaction) error
		want error
	}{
		{
			name: "invalid status for type",
			run: func(tx core.Transaction) error {
				return tx.InsertObject(ctx, core.Object{
					ID: "obj-invalid-status", Type: core.TypeTask, Key: "TASK-900",
					Title: "Invalid status", Status: "unknown", Author: "alice",
					Version: 1, CreatedAt: testTimestamp, UpdatedAt: testTimestamp,
				})
			},
			want: core.ErrInvalidInput,
		},
		{
			name: "unknown author",
			run: func(tx core.Transaction) error {
				return tx.InsertObject(ctx, core.Object{
					ID: "obj-unknown-author", Type: core.TypeTask, Key: "TASK-901",
					Title: "Unknown author", Status: "open", Author: "ghost",
					Version: 1, CreatedAt: testTimestamp, UpdatedAt: testTimestamp,
				})
			},
			want: core.ErrInvalidInput,
		},
		{
			name: "unknown assignee",
			run: func(tx core.Transaction) error {
				ghost := "ghost"
				return tx.InsertObject(ctx, core.Object{
					ID: "obj-unknown-assignee", Type: core.TypeTask, Key: "TASK-902",
					Title: "Unknown assignee", Status: "open", Author: "alice", Assignee: &ghost,
					Version: 1, CreatedAt: testTimestamp, UpdatedAt: testTimestamp,
				})
			},
			want: core.ErrInvalidInput,
		},
		{
			name: "project child mismatch",
			run: func(tx core.Transaction) error {
				if err := tx.InsertObject(ctx, core.Object{
					ID: "obj-mismatch-project", Type: core.TypeIssue, Key: "ISSUE-900",
					Title: "Mismatch project", Status: "open", Author: "alice",
					Version: 1, CreatedAt: testTimestamp, UpdatedAt: testTimestamp,
				}); err != nil {
					return err
				}
				return tx.InsertProject(ctx, core.Project{
					Object: core.Object{ID: "obj-mismatch-project"},
					Slug:   "mismatch",
				})
			},
			want: core.ErrInvalidInput,
		},
		{
			name: "issue child mismatch",
			run: func(tx core.Transaction) error {
				if err := tx.InsertObject(ctx, core.Object{
					ID: "obj-mismatch-issue", Type: core.TypeTask, Key: "TASK-903",
					Title: "Mismatch issue", Status: "open", Author: "alice",
					Version: 1, CreatedAt: testTimestamp, UpdatedAt: testTimestamp,
				}); err != nil {
					return err
				}
				return tx.InsertIssue(ctx, core.Issue{
					Object:    core.Object{ID: "obj-mismatch-issue"},
					IssueType: core.IssueFeature,
				})
			},
			want: core.ErrInvalidInput,
		},
		{
			name: "task child mismatch",
			run: func(tx core.Transaction) error {
				if err := tx.InsertObject(ctx, core.Object{
					ID: "obj-mismatch-task", Type: core.TypeIssue, Key: "ISSUE-901",
					Title: "Mismatch task", Status: "open", Author: "alice",
					Version: 1, CreatedAt: testTimestamp, UpdatedAt: testTimestamp,
				}); err != nil {
					return err
				}
				return tx.InsertTask(ctx, core.Task{
					Object:   core.Object{ID: "obj-mismatch-task"},
					TaskType: core.TaskBuild,
				})
			},
			want: core.ErrInvalidInput,
		},
		{
			name: "sprint child mismatch",
			run: func(tx core.Transaction) error {
				if err := tx.InsertObject(ctx, core.Object{
					ID: "obj-mismatch-sprint", Type: core.TypeProject, Key: "PROJ-900",
					Title: "Mismatch sprint", Status: "active", Author: "alice",
					Version: 1, CreatedAt: testTimestamp, UpdatedAt: testTimestamp,
				}); err != nil {
					return err
				}
				return tx.InsertSprint(ctx, core.Sprint{
					Object: core.Object{ID: "obj-mismatch-sprint"},
					Goal:   "Mismatch",
				})
			},
			want: core.ErrInvalidInput,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			err := store.Write(ctx, testCase.run)
			if !errors.Is(err, testCase.want) {
				t.Fatalf("error = %v, want errors.Is(..., %v)", err, testCase.want)
			}
		})
	}

	err = store.Write(ctx, func(tx core.Transaction) error {
		if err := tx.InsertObject(ctx, testObject("obj-project", "PROJ-001", core.TypeProject, "Project", "alice", "active", testTimestamp)); err != nil {
			return err
		}
		if err := tx.InsertProject(ctx, core.Project{Object: core.Object{ID: "obj-project"}, Slug: "acme"}); err != nil {
			return err
		}
		if err := tx.InsertObject(ctx, testObject("obj-issue", "ISSUE-001", core.TypeIssue, "Issue", "alice", "open", testTimestamp)); err != nil {
			return err
		}
		if err := tx.InsertIssue(ctx, core.Issue{Object: core.Object{ID: "obj-issue"}, IssueType: core.IssueFeature}); err != nil {
			return err
		}
		if err := tx.InsertObject(ctx, testObject("obj-task", "TASK-001", core.TypeTask, "Task", "alice", "open", testTimestamp)); err != nil {
			return err
		}
		if err := tx.InsertTask(ctx, core.Task{Object: core.Object{ID: "obj-task"}, TaskType: core.TaskBuild}); err != nil {
			return err
		}
		if err := tx.InsertObject(ctx, testObject("obj-sprint", "SPRINT-001", core.TypeSprint, "Sprint", "alice", "planned", testTimestamp)); err != nil {
			return err
		}
		return tx.InsertSprint(ctx, core.Sprint{Object: core.Object{ID: "obj-sprint"}, Goal: "Ship v0.1"})
	})
	if err != nil {
		t.Fatalf("valid CTI inserts error = %v", err)
	}
}

func TestOptimisticLocking(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	seedUser(t, store, "alice")
	ctx := t.Context()

	object := testObject("obj-lock", "TASK-001", core.TypeTask, "Original", "alice", "open", testTimestamp)
	insertObject(t, store, object)

	object.Title = "Updated"
	object.UpdatedAt = "2026-01-02T04:00:00Z"
	err := store.Write(ctx, func(tx core.Transaction) error {
		return tx.UpdateObject(ctx, object, 1)
	})
	if err != nil {
		t.Fatalf("UpdateObject(expected 1) error = %v", err)
	}

	current, err := store.GetObjectByID(ctx, object.ID)
	if err != nil {
		t.Fatalf("GetObjectByID() error = %v", err)
	}
	if current.Version != 2 {
		t.Errorf("version = %d, want 2", current.Version)
	}
	if current.Title != "Updated" {
		t.Errorf("title = %q, want %q", current.Title, "Updated")
	}

	stale := *current
	stale.Title = "Stale write"
	err = store.Write(ctx, func(tx core.Transaction) error {
		return tx.UpdateObject(ctx, stale, 1)
	})
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("stale UpdateObject error = %v, want ErrConflict", err)
	}

	err = store.Write(ctx, func(tx core.Transaction) error {
		return tx.UpdateObject(ctx, stale, 2)
	})
	if err != nil {
		t.Fatalf("UpdateObject(expected 2) error = %v", err)
	}
}

func TestPaginationAndSort(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	seedUser(t, store, "alice")
	ctx := t.Context()

	issueTitles := map[string]string{
		"ISSUE-001": "Alpha",
		"ISSUE-002": "Bravo",
		"ISSUE-003": "Charlie",
	}
	for index, key := range []string{"ISSUE-001", "ISSUE-002", "ISSUE-003"} {
		createdAt := "2026-01-0" + string(rune('1'+index)) + "T00:00:00Z"
		issue := core.Issue{
			Object:    testObject("obj-"+key, key, core.TypeIssue, issueTitles[key], "alice", "open", createdAt),
			IssueType: core.IssueFeature,
		}
		insertIssue(t, store, issue)
	}

	taskTitles := map[string]string{
		"TASK-001": "Delta",
		"TASK-002": "Echo",
		"TASK-003": "Foxtrot",
	}
	for index, key := range []string{"TASK-001", "TASK-002", "TASK-003"} {
		createdAt := "2026-02-0" + string(rune('1'+index)) + "T00:00:00Z"
		task := core.Task{
			Object:   testObject("obj-"+key, key, core.TypeTask, taskTitles[key], "alice", "open", createdAt),
			TaskType: core.TaskBuild,
		}
		insertTask(t, store, task)
	}

	page, err := store.ListObjects(ctx, core.ListFilter{SortBy: "key", Limit: 4})
	if err != nil {
		t.Fatalf("ListObjects() error = %v", err)
	}
	if page.Total != 6 {
		t.Errorf("total = %d, want 6", page.Total)
	}
	if len(page.Items) != 4 {
		t.Fatalf("len(items) = %d, want 4", len(page.Items))
	}
	if page.Items[0].Key != "ISSUE-001" || page.Items[3].Key != "TASK-001" {
		t.Errorf("ordered keys = %q ... %q, want ISSUE-001 ... TASK-001", page.Items[0].Key, page.Items[3].Key)
	}

	secondPage, err := store.ListObjects(ctx, core.ListFilter{SortBy: "key", Limit: 4, Offset: 4})
	if err != nil {
		t.Fatalf("ListObjects(offset 4) error = %v", err)
	}
	if secondPage.Total != 6 || len(secondPage.Items) != 2 {
		t.Errorf("second page = (total %d, items %d), want (6, 2)", secondPage.Total, len(secondPage.Items))
	}

	descending, err := store.ListObjects(ctx, core.ListFilter{SortBy: "title", SortDesc: true, Limit: 1})
	if err != nil {
		t.Fatalf("ListObjects(sort title desc) error = %v", err)
	}
	if len(descending.Items) != 1 || descending.Items[0].Title != "Foxtrot" {
		t.Errorf("first descending title = %+v, want Foxtrot", descending.Items)
	}

	tasks, err := store.ListTasks(ctx, core.ListFilter{SortBy: "title", SortDesc: true, Limit: 2}, nil)
	if err != nil {
		t.Fatalf("ListTasks() error = %v", err)
	}
	if tasks.Total != 3 || len(tasks.Items) != 2 {
		t.Errorf("tasks page = (total %d, items %d), want (3, 2)", tasks.Total, len(tasks.Items))
	}
	if tasks.Items[0].Title != "Foxtrot" || tasks.Items[1].Title != "Echo" {
		t.Errorf("ordered task titles = %q, %q, want Foxtrot, Echo", tasks.Items[0].Title, tasks.Items[1].Title)
	}

	build := core.TaskBuild
	filtered, err := store.ListTasks(ctx, core.ListFilter{SortBy: "key"}, &build)
	if err != nil {
		t.Fatalf("ListTasks(build) error = %v", err)
	}
	if filtered.Total != 3 {
		t.Errorf("build tasks total = %d, want 3", filtered.Total)
	}

	search, err := store.SearchObjects(ctx, "Char", core.ListFilter{SortBy: "key"})
	if err != nil {
		t.Fatalf("SearchObjects(Char) error = %v", err)
	}
	if search.Total != 1 || search.Items[0].Key != "ISSUE-003" {
		t.Errorf("search results = %+v, want ISSUE-003", search.Items)
	}

	searchKeys, err := store.SearchObjects(ctx, "TASK", core.ListFilter{SortBy: "key", Limit: 2})
	if err != nil {
		t.Fatalf("SearchObjects(TASK) error = %v", err)
	}
	if searchKeys.Total != 3 || len(searchKeys.Items) != 2 {
		t.Errorf("search TASK page = (total %d, items %d), want (3, 2)", searchKeys.Total, len(searchKeys.Items))
	}

	_, err = store.ListObjects(ctx, core.ListFilter{SortBy: "body; DROP TABLE objects"})
	if !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("invalid SortBy error = %v, want ErrInvalidInput", err)
	}
}

func TestClaimTaskConcurrency(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	seedUser(t, store, "alice")
	seedUser(t, store, "bob")
	ctx := t.Context()

	task := core.Task{
		Object:   testObject("obj-claim", "TASK-001", core.TypeTask, "Claim me", "alice", "open", testTimestamp),
		TaskType: core.TaskBuild,
	}
	insertTask(t, store, task)

	start := make(chan struct{})
	results := make(chan error, 2)
	var waitGroup sync.WaitGroup

	for _, actor := range []string{"alice", "bob"} {
		waitGroup.Add(1)
		go func(actor string) {
			defer waitGroup.Done()
			<-start
			results <- store.Write(ctx, func(tx core.Transaction) error {
				return tx.ClaimTask(ctx, task.ID, actor, testTimestamp)
			})
		}(actor)
	}

	close(start)
	waitGroup.Wait()
	close(results)

	var successes, conflicts int
	for err := range results {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, core.ErrConflict):
			conflicts++
		default:
			t.Errorf("ClaimTask() error = %v, want nil or ErrConflict", err)
		}
	}

	if successes != 1 || conflicts != 1 {
		t.Fatalf("claim results = (%d successes, %d conflicts), want (1, 1)", successes, conflicts)
	}

	claimed, err := store.GetObjectByID(ctx, task.ID)
	if err != nil {
		t.Fatalf("GetObjectByID() error = %v", err)
	}
	if claimed.Assignee == nil || (*claimed.Assignee != "alice" && *claimed.Assignee != "bob") {
		t.Errorf("assignee = %v, want alice or bob", claimed.Assignee)
	}
	if claimed.Version != 2 {
		t.Errorf("version = %d, want 2", claimed.Version)
	}
}

func TestLinkUniqueness(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	seedUser(t, store, "alice")
	ctx := t.Context()

	insertIssue(t, store, core.Issue{
		Object:    testObject("obj-src", "ISSUE-001", core.TypeIssue, "Source", "alice", "open", testTimestamp),
		IssueType: core.IssueFeature,
	})
	insertIssue(t, store, core.Issue{
		Object:    testObject("obj-dst", "ISSUE-002", core.TypeIssue, "Destination", "alice", "open", testTimestamp),
		IssueType: core.IssueBug,
	})

	link := core.Link{
		ID:        "link-1",
		SrcOID:    "obj-src",
		DstOID:    "obj-dst",
		LinkType:  core.LinkLinksTo,
		CreatedAt: testTimestamp,
	}
	err := store.Write(ctx, func(tx core.Transaction) error {
		return tx.InsertLink(ctx, link)
	})
	if err != nil {
		t.Fatalf("InsertLink() error = %v", err)
	}

	duplicate := link
	duplicate.ID = "link-2"
	err = store.Write(ctx, func(tx core.Transaction) error {
		return tx.InsertLink(ctx, duplicate)
	})
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("duplicate InsertLink() error = %v, want ErrConflict", err)
	}

	invalid := link
	invalid.ID = "link-3"
	invalid.LinkType = "invalid_relation"
	err = store.Write(ctx, func(tx core.Transaction) error {
		return tx.InsertLink(ctx, invalid)
	})
	if !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("invalid link type error = %v, want ErrInvalidInput", err)
	}

	links, err := store.ListLinks(ctx, "obj-src")
	if err != nil {
		t.Fatalf("ListLinks() error = %v", err)
	}
	if len(links) != 1 {
		t.Fatalf("len(links) = %d, want 1", len(links))
	}
	if links[0].SrcKey != "ISSUE-001" {
		t.Fatalf("SrcKey = %q, want ISSUE-001", links[0].SrcKey)
	}
	if links[0].DstKey != "ISSUE-002" {
		t.Fatalf("DstKey = %q, want ISSUE-002", links[0].DstKey)
	}

	err = store.Write(ctx, func(tx core.Transaction) error {
		return tx.DeleteLink(ctx, link.SrcOID, link.LinkType, link.DstOID)
	})
	if err != nil {
		t.Fatalf("DeleteLink() error = %v", err)
	}

	err = store.Write(ctx, func(tx core.Transaction) error {
		return tx.DeleteLink(ctx, link.SrcOID, link.LinkType, link.DstOID)
	})
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("second DeleteLink() error = %v, want ErrNotFound", err)
	}
}

func TestListActivityIncludesObjectKey(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	seedUser(t, store, "alice")
	ctx := t.Context()

	issue := core.Issue{
		Object:    testObject("obj-issue-1", "ISSUE-001", core.TypeIssue, "Issue one", "alice", "open", testTimestamp),
		IssueType: core.IssueFeature,
	}
	insertIssue(t, store, issue)

	issueOID := issue.ID
	err := store.Write(ctx, func(tx core.Transaction) error {
		summary := "ISSUE-001"
		return tx.InsertActivity(ctx, core.Activity{
			ID:        "act-1",
			OID:       &issueOID,
			Actor:     "alice",
			Action:    "create",
			Summary:   &summary,
			CreatedAt: testTimestamp,
		})
	})
	if err != nil {
		t.Fatalf("InsertActivity() error = %v", err)
	}

	// Activity with no object reference should return a nil ObjectKey.
	err = store.Write(ctx, func(tx core.Transaction) error {
		return tx.InsertActivity(ctx, core.Activity{
			ID:        "act-2",
			Actor:     "alice",
			Action:    "system",
			CreatedAt: "2026-01-02T03:04:06Z",
		})
	})
	if err != nil {
		t.Fatalf("InsertActivity(nil oid) error = %v", err)
	}

	activities, err := store.ListActivity(ctx, nil, 10)
	if err != nil {
		t.Fatalf("ListActivity() error = %v", err)
	}
	if len(activities) != 2 {
		t.Fatalf("len(activities) = %d, want 2", len(activities))
	}

	// Newest first.
	if activities[0].ID != "act-2" {
		t.Fatalf("activities[0].ID = %q, want act-2", activities[0].ID)
	}
	if activities[0].ObjectKey != nil {
		t.Fatalf("activities[0].ObjectKey = %v, want nil", *activities[0].ObjectKey)
	}

	if activities[1].ID != "act-1" {
		t.Fatalf("activities[1].ID = %q, want act-1", activities[1].ID)
	}
	if activities[1].ObjectKey == nil || *activities[1].ObjectKey != "ISSUE-001" {
		t.Fatalf("activities[1].ObjectKey = %v, want ISSUE-001", activities[1].ObjectKey)
	}
}

func TestListValidStatuses(t *testing.T) {
	t.Parallel()

	store := openTestStore(t)
	ctx := t.Context()

	statuses, err := store.ListValidStatuses(ctx, core.TypeTask)
	if err != nil {
		t.Fatalf("ListValidStatuses(task) error = %v", err)
	}
	want := []string{"open", "in_progress", "in_review", "done", "canceled"}
	if strings.Join(statuses, ",") != strings.Join(want, ",") {
		t.Fatalf("task statuses = %v, want %v", statuses, want)
	}

	issueStatuses, err := store.ListValidStatuses(ctx, core.TypeIssue)
	if err != nil {
		t.Fatalf("ListValidStatuses(issue) error = %v", err)
	}
	wantIssue := []string{"triage", "open", "in_progress", "done", "canceled"}
	if strings.Join(issueStatuses, ",") != strings.Join(wantIssue, ",") {
		t.Fatalf("issue statuses = %v, want %v", issueStatuses, wantIssue)
	}
}

func TestBackupCreatesConsistentCopy(t *testing.T) {
	t.Parallel()

	store := openTestStoreAt(t, filepath.Join(t.TempDir(), "shipyard.db"))
	seedUser(t, store, "alice")
	insertObject(t, store, testObject("obj-backup", "TASK-001", core.TypeTask, "Back me up", "alice", "open", testTimestamp))

	dest := filepath.Join(t.TempDir(), "nested", "backups", "copy.db")
	if err := store.Backup(t.Context(), dest); err != nil {
		t.Fatalf("Backup() error = %v", err)
	}

	info, err := os.Stat(dest)
	if err != nil {
		t.Fatalf("Stat(%q) error = %v", dest, err)
	}
	if info.Size() == 0 {
		t.Fatalf("backup size = 0, want a non-empty SQLite file")
	}

	copyStore, err := Open(t.Context(), dest)
	if err != nil {
		t.Fatalf("Open(backup) error = %v", err)
	}
	t.Cleanup(func() {
		if err := copyStore.Close(); err != nil {
			t.Errorf("Close(backup) error = %v", err)
		}
	})

	var integrity string
	if err := copyStore.db.QueryRowContext(t.Context(), "PRAGMA integrity_check").Scan(&integrity); err != nil {
		t.Fatalf("PRAGMA integrity_check error = %v", err)
	}
	if integrity != "ok" {
		t.Fatalf("integrity_check = %q, want ok", integrity)
	}

	object, err := copyStore.GetObjectByKey(t.Context(), "TASK-001")
	if err != nil {
		t.Fatalf("GetObjectByKey(backup) error = %v", err)
	}
	if object.Title != "Back me up" {
		t.Errorf("backup title = %q, want %q", object.Title, "Back me up")
	}

	// The source keeps accepting writes after a hot backup.
	insertObject(t, store, testObject("obj-after", "TASK-002", core.TypeTask, "After backup", "alice", "open", testTimestamp))

	// The copy stays frozen at backup time.
	if _, err := copyStore.GetObjectByKey(t.Context(), "TASK-002"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("GetObjectByKey(TASK-002) error = %v, want ErrNotFound", err)
	}
}

func TestBackupRejectsInvalidDestinations(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	dbPath := filepath.Join(dir, "shipyard.db")
	store := openTestStoreAt(t, dbPath)
	seedUser(t, store, "alice")

	t.Run("empty path", func(t *testing.T) {
		err := store.Backup(t.Context(), "   ")
		if !errors.Is(err, core.ErrInvalidInput) {
			t.Fatalf("Backup(empty) error = %v, want ErrInvalidInput", err)
		}
	})

	t.Run("active database", func(t *testing.T) {
		err := store.Backup(t.Context(), dbPath)
		if !errors.Is(err, core.ErrInvalidInput) {
			t.Fatalf("Backup(active db) error = %v, want ErrInvalidInput", err)
		}
	})

	t.Run("existing file", func(t *testing.T) {
		existing := filepath.Join(t.TempDir(), "existing.db")
		if err := os.WriteFile(existing, []byte("keep me"), 0o644); err != nil {
			t.Fatalf("WriteFile(%q) error = %v", existing, err)
		}

		err := store.Backup(t.Context(), existing)
		if !errors.Is(err, core.ErrConflict) {
			t.Fatalf("Backup(existing) error = %v, want ErrConflict", err)
		}

		content, readErr := os.ReadFile(existing)
		if readErr != nil {
			t.Fatalf("ReadFile(%q) error = %v", existing, readErr)
		}
		if string(content) != "keep me" {
			t.Fatalf("existing file content = %q, want it untouched", content)
		}
	})

	t.Run("directory", func(t *testing.T) {
		err := store.Backup(t.Context(), t.TempDir())
		if !errors.Is(err, core.ErrInvalidInput) {
			t.Fatalf("Backup(directory) error = %v, want ErrInvalidInput", err)
		}
	})
}

func TestBackupRejectsRelativePathToActiveDatabase(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	store := openTestStoreAt(t, filepath.Join(dir, "shipyard.db"))

	err := store.Backup(t.Context(), "./shipyard.db")
	if !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("Backup(./shipyard.db) error = %v, want ErrInvalidInput", err)
	}
}
