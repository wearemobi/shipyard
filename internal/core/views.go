package core

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

// Board agrupa los objetos activos por columna de status y opcionalmente por sprint.
func (a *App) Board(ctx context.Context, filter ListFilter) (*BoardView, error) {
	if filter.Limit <= 0 {
		filter.Limit = 500
	}

	page, err := a.store.ListObjects(ctx, filter)
	if err != nil {
		return nil, fmt.Errorf("board: %w", err)
	}

	view := &BoardView{Cols: []BoardColumn{}}
	if filter.SprintID != nil && strings.TrimSpace(*filter.SprintID) != "" {
		object, err := a.store.GetObjectByID(ctx, strings.TrimSpace(*filter.SprintID))
		if err != nil {
			return nil, fmt.Errorf("board sprint %q: %w", *filter.SprintID, err)
		}
		if object.Type != TypeSprint {
			return nil, fmt.Errorf("board sprint %q: object is %q: %w", *filter.SprintID, object.Type, ErrInvalidInput)
		}
		sprint, err := a.store.GetSprintByKey(ctx, object.Key)
		if err != nil {
			return nil, fmt.Errorf("board sprint %q: %w", object.Key, err)
		}
		view.Sprint = sprint
	}

	grouped := make(map[string][]Object, len(page.Items))
	for _, object := range page.Items {
		grouped[object.Status] = append(grouped[object.Status], object)
	}

	view.Cols = buildBoardColumns(grouped, filter.Type)
	return view, nil
}

// ReviewQueue lista las tareas en revisión o las tareas de review aún abiertas.
func (a *App) ReviewQueue(ctx context.Context, assignee *string) ([]Task, error) {
	filter := ListFilter{Limit: 500, SortBy: "updated_at", SortDesc: true}
	if assignee != nil {
		filter.Assignee = cleanOptional(assignee)
	}

	page, err := a.store.ListTasks(ctx, filter, nil)
	if err != nil {
		return nil, fmt.Errorf("review queue: %w", err)
	}

	seen := make(map[string]struct{}, len(page.Items))
	queue := make([]Task, 0, len(page.Items))
	for _, task := range page.Items {
		if task.Status == "in_review" || (task.TaskType == TaskReview && (task.Status == "open" || task.Status == "in_progress")) {
			if _, ok := seen[task.ID]; ok {
				continue
			}
			seen[task.ID] = struct{}{}
			queue = append(queue, task)
		}
	}
	return queue, nil
}

// Search busca coincidencias en key, title y metadata con paginación.
func (a *App) Search(ctx context.Context, query string, filter ListFilter) (Page[Object], error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return Page[Object]{}, fmt.Errorf("search: empty query: %w", ErrInvalidInput)
	}

	page, err := a.store.SearchObjects(ctx, query, filter)
	if err != nil {
		return Page[Object]{}, fmt.Errorf("search %q: %w", query, err)
	}
	return page, nil
}

// Log devuelve la timeline general o la de un objeto concreto.
func (a *App) Log(ctx context.Context, key *string, limit int) ([]Activity, error) {
	var oid *string
	if key != nil && strings.TrimSpace(*key) != "" {
		object, err := a.store.GetObjectByKey(ctx, strings.TrimSpace(*key))
		if err != nil {
			return nil, fmt.Errorf("log object %q: %w", *key, err)
		}
		oid = &object.ID
	}

	activities, err := a.store.ListActivity(ctx, oid, limit)
	if err != nil {
		return nil, fmt.Errorf("log: %w", err)
	}
	return activities, nil
}

var globalStatusOrder = []string{
	"triage",
	"draft",
	"planned",
	"open",
	"active",
	"in_progress",
	"in_review",
	"paused",
	"approved",
	"done",
	"canceled",
	"closed",
	"superseded",
	"archived",
}

func boardStatusOrder(objectType *ObjectType) []string {
	if objectType == nil {
		return globalStatusOrder
	}

	switch *objectType {
	case TypeProject:
		return []string{"active", "paused", "archived"}
	case TypeIssue:
		return []string{"triage", "open", "in_progress", "done", "canceled"}
	case TypeSpec:
		return []string{"draft", "approved", "in_progress", "done", "superseded"}
	case TypeTask:
		return []string{"open", "in_progress", "in_review", "done", "canceled"}
	case TypeSprint:
		return []string{"planned", "active", "closed"}
	default:
		return globalStatusOrder
	}
}

func buildBoardColumns(grouped map[string][]Object, objectType *ObjectType) []BoardColumn {
	columns := make([]BoardColumn, 0, len(grouped))
	for _, status := range boardStatusOrder(objectType) {
		items, ok := grouped[status]
		if !ok {
			continue
		}
		columns = append(columns, BoardColumn{Status: status, Items: items})
		delete(grouped, status)
	}

	remaining := make([]string, 0, len(grouped))
	for status := range grouped {
		remaining = append(remaining, status)
	}
	sort.Strings(remaining)
	for _, status := range remaining {
		columns = append(columns, BoardColumn{Status: status, Items: grouped[status]})
	}
	return columns
}
