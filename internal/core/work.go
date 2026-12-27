package core

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// CreateProject registra un Project activo con slug único.
func (a *App) CreateProject(ctx context.Context, input CreateProjectInput) (*Project, error) {
	slug := strings.TrimSpace(input.Slug)
	title := strings.TrimSpace(input.Title)
	if slug == "" {
		return nil, fmt.Errorf("create project: empty slug: %w", ErrInvalidInput)
	}
	if title == "" {
		return nil, fmt.Errorf("create project: empty title: %w", ErrInvalidInput)
	}

	var project *Project
	err := a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}

		if _, lookupErr := tx.GetProjectByKeyOrSlug(ctx, slug); lookupErr == nil {
			return fmt.Errorf("create project %q: slug already exists: %w", slug, ErrConflict)
		} else if !errors.Is(lookupErr, ErrNotFound) {
			return fmt.Errorf("check project slug %q: %w", slug, lookupErr)
		}

		object, err := a.insertObject(ctx, tx, objectDraft{
			Type:      TypeProject,
			Title:     title,
			Status:    defaultStatus(TypeProject),
			Namespace: input.Namespace,
			Metadata:  input.Metadata,
		}, actor, now)
		if err != nil {
			return err
		}

		project = &Project{
			Object:  *object,
			Slug:    slug,
			RepoURL: cleanOptional(input.RepoURL),
		}
		if err := tx.InsertProject(ctx, *project); err != nil {
			return fmt.Errorf("insert project %q: %w", object.Key, err)
		}
		if err := insertActivity(ctx, tx, &object.ID, actor, "create", nil, nil, nil, optionalOf(object.Key), now); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return project, nil
}

// CreateIssue registra un Issue tipado, asegura usuarios y lo enlaza con su proyecto.
func (a *App) CreateIssue(ctx context.Context, input CreateIssueInput) (*Detail[Issue], error) {
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return nil, fmt.Errorf("create issue: empty title: %w", ErrInvalidInput)
	}
	if !isValidIssueType(input.IssueType) {
		return nil, fmt.Errorf("create issue: invalid issue type %q: %w", input.IssueType, ErrInvalidInput)
	}
	projectRef := strings.TrimSpace(input.ProjectRef)
	if projectRef == "" {
		return nil, fmt.Errorf("create issue: empty project reference: %w", ErrInvalidInput)
	}

	var detail *Detail[Issue]
	err := a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}
		if err := ensureUserHandle(ctx, tx, input.Assignee, now); err != nil {
			return err
		}

		project, err := tx.GetProjectByKeyOrSlug(ctx, projectRef)
		if err != nil {
			return fmt.Errorf("resolve project %q: %w", projectRef, err)
		}

		var sprint *Sprint
		if input.SprintKey != nil && strings.TrimSpace(*input.SprintKey) != "" {
			sprint, err = tx.GetSprintByKey(ctx, strings.TrimSpace(*input.SprintKey))
			if err != nil {
				return fmt.Errorf("resolve sprint %q: %w", *input.SprintKey, err)
			}
		}

		object, err := a.insertObject(ctx, tx, objectDraft{
			Type:      TypeIssue,
			Title:     title,
			Status:    defaultStatus(TypeIssue),
			Namespace: input.Namespace,
			Release:   input.Release,
			Assignee:  input.Assignee,
			Metadata:  input.Metadata,
		}, actor, now)
		if err != nil {
			return err
		}

		issue := Issue{Object: *object, IssueType: input.IssueType}
		if err := tx.InsertIssue(ctx, issue); err != nil {
			return fmt.Errorf("insert issue %q: %w", object.Key, err)
		}

		var content *Content
		if input.Body != nil {
			content, err = insertContent(ctx, tx, object.ID, 1, ContentMarkdown, *input.Body, actor, now)
			if err != nil {
				return err
			}
		}

		links := make([]Link, 0, 2)
		projectLink, err := insertLink(ctx, tx, object.ID, project.ID, LinkLinksTo, now)
		if err != nil {
			return err
		}
		links = append(links, *projectLink)
		if sprint != nil {
			sprintLink, err := insertLink(ctx, tx, object.ID, sprint.ID, LinkLinksTo, now)
			if err != nil {
				return err
			}
			links = append(links, *sprintLink)
		}

		if err := insertActivity(ctx, tx, &object.ID, actor, "create", nil, nil, nil, optionalOf(object.Key), now); err != nil {
			return err
		}

		detail = &Detail[Issue]{Item: issue, Content: content, Links: links}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return detail, nil
}

// CreateSpec registra un Spec en estado draft con su cuerpo v1 en contents.
func (a *App) CreateSpec(ctx context.Context, input CreateSpecInput) (*Detail[Object], error) {
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return nil, fmt.Errorf("create spec: empty title: %w", ErrInvalidInput)
	}

	var detail *Detail[Object]
	err := a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}
		if err := ensureUserHandle(ctx, tx, input.Assignee, now); err != nil {
			return err
		}

		parents, err := resolveParents(ctx, tx, input.IssueKey, input.ProjectRef, nil)
		if err != nil {
			return err
		}

		object, err := a.insertObject(ctx, tx, objectDraft{
			Type:      TypeSpec,
			Title:     title,
			Status:    defaultStatus(TypeSpec),
			Namespace: input.Namespace,
			Release:   input.Release,
			Assignee:  input.Assignee,
			Metadata:  input.Metadata,
		}, actor, now)
		if err != nil {
			return err
		}

		var content *Content
		if input.Body != nil {
			content, err = insertContent(ctx, tx, object.ID, 1, ContentMarkdown, *input.Body, actor, now)
			if err != nil {
				return err
			}
		}

		links, err := linkParents(ctx, tx, object.ID, parents, now)
		if err != nil {
			return err
		}

		if err := insertActivity(ctx, tx, &object.ID, actor, "create", nil, nil, nil, optionalOf(object.Key), now); err != nil {
			return err
		}

		detail = &Detail[Object]{Item: *object, Content: content, Links: links}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return detail, nil
}

// CreateTask registra una Task tipada con su external_ref y enlaces a sus padres.
func (a *App) CreateTask(ctx context.Context, input CreateTaskInput) (*Detail[Task], error) {
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return nil, fmt.Errorf("create task: empty title: %w", ErrInvalidInput)
	}
	if !isValidTaskType(input.TaskType) {
		return nil, fmt.Errorf("create task: invalid task type %q: %w", input.TaskType, ErrInvalidInput)
	}

	var detail *Detail[Task]
	err := a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}
		if err := ensureUserHandle(ctx, tx, input.Assignee, now); err != nil {
			return err
		}

		parents, err := resolveParents(ctx, tx, input.IssueKey, input.ProjectRef, input.SpecKey)
		if err != nil {
			return err
		}

		var sprint *Sprint
		if input.SprintKey != nil && strings.TrimSpace(*input.SprintKey) != "" {
			sprint, err = tx.GetSprintByKey(ctx, strings.TrimSpace(*input.SprintKey))
			if err != nil {
				return fmt.Errorf("resolve sprint %q: %w", *input.SprintKey, err)
			}
		}

		object, err := a.insertObject(ctx, tx, objectDraft{
			Type:     TypeTask,
			Title:    title,
			Status:   defaultStatus(TypeTask),
			Assignee: input.Assignee,
			Metadata: input.Metadata,
		}, actor, now)
		if err != nil {
			return err
		}

		task := Task{
			Object:      *object,
			TaskType:    input.TaskType,
			ExternalRef: cleanOptional(input.ExternalRef),
		}
		if err := tx.InsertTask(ctx, task); err != nil {
			return fmt.Errorf("insert task %q: %w", object.Key, err)
		}

		var content *Content
		if input.Body != nil {
			content, err = insertContent(ctx, tx, object.ID, 1, ContentMarkdown, *input.Body, actor, now)
			if err != nil {
				return err
			}
		}

		links, err := linkParents(ctx, tx, object.ID, parents, now)
		if err != nil {
			return err
		}
		if sprint != nil {
			sprintLink, err := insertLink(ctx, tx, object.ID, sprint.ID, LinkLinksTo, now)
			if err != nil {
				return err
			}
			links = append(links, *sprintLink)
		}

		if err := insertActivity(ctx, tx, &object.ID, actor, "create", nil, nil, nil, optionalOf(object.Key), now); err != nil {
			return err
		}

		detail = &Detail[Task]{Item: task, Content: content, Links: links}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return detail, nil
}

// CreateSprint registra un Sprint planificado con objetivo obligatorio.
func (a *App) CreateSprint(ctx context.Context, input CreateSprintInput) (*Detail[Sprint], error) {
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return nil, fmt.Errorf("create sprint: empty title: %w", ErrInvalidInput)
	}
	goal := strings.TrimSpace(input.Goal)
	if goal == "" {
		return nil, fmt.Errorf("create sprint: empty goal: %w", ErrInvalidInput)
	}

	var detail *Detail[Sprint]
	err := a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}

		object, err := a.insertObject(ctx, tx, objectDraft{
			Type:     TypeSprint,
			Title:    title,
			Status:   defaultStatus(TypeSprint),
			Release:  input.Release,
			Metadata: input.Metadata,
		}, actor, now)
		if err != nil {
			return err
		}

		sprint := Sprint{
			Object:     *object,
			Goal:       goal,
			Acceptance: cleanOptional(input.Acceptance),
			StartsAt:   cleanOptional(input.StartsAt),
			EndsAt:     cleanOptional(input.EndsAt),
		}
		if err := tx.InsertSprint(ctx, sprint); err != nil {
			return fmt.Errorf("insert sprint %q: %w", object.Key, err)
		}
		if err := insertActivity(ctx, tx, &object.ID, actor, "create", nil, nil, nil, optionalOf(object.Key), now); err != nil {
			return err
		}

		detail = &Detail[Sprint]{Item: sprint}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return detail, nil
}

// UpdateObject aplica cambios con control optimista, versiona el cuerpo y audita cada campo.
func (a *App) UpdateObject(ctx context.Context, input UpdateObjectInput) (*Detail[Object], error) {
	key := strings.TrimSpace(input.Key)
	if key == "" {
		return nil, fmt.Errorf("update object: empty key: %w", ErrInvalidInput)
	}
	if input.ContentType != nil && input.Body == nil {
		return nil, fmt.Errorf("update object %q: content type requires a body: %w", key, ErrInvalidInput)
	}

	var detail *Detail[Object]
	err := a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}

		current, err := tx.GetObjectByKey(ctx, key)
		if err != nil {
			return fmt.Errorf("resolve object %q: %w", key, err)
		}
		if input.ExpectedVersion != nil && *input.ExpectedVersion != current.Version {
			return fmt.Errorf("update object %q: expected version %d, found %d: %w",
				key, *input.ExpectedVersion, current.Version, ErrConflict)
		}

		updated := *current
		changes := make([]fieldChange, 0, 8)

		if input.Title != nil {
			title := strings.TrimSpace(*input.Title)
			if title == "" {
				return fmt.Errorf("update object %q: empty title: %w", key, ErrInvalidInput)
			}
			if title != updated.Title {
				changes = append(changes, fieldChange{Field: "title", Old: optionalOf(updated.Title), New: optionalOf(title)})
				updated.Title = title
			}
		}

		if input.Status != nil {
			status := strings.TrimSpace(*input.Status)
			if status == "" {
				return fmt.Errorf("update object %q: empty status: %w", key, ErrInvalidInput)
			}
			valid, err := tx.IsValidStatus(ctx, current.Type, status)
			if err != nil {
				return fmt.Errorf("validate status %q for %q: %w", status, current.Type, err)
			}
			if !valid {
				statuses, listErr := tx.ListValidStatuses(ctx, current.Type)
				if listErr != nil {
					return fmt.Errorf("list valid statuses for %q: %w", current.Type, listErr)
				}
				return fmt.Errorf("update object %q: invalid status %q for %q (valid: %s): %w", key, status, current.Type, strings.Join(statuses, ", "), ErrInvalidInput)
			}
			if status != updated.Status {
				changes = append(changes, fieldChange{Field: "status", Old: optionalOf(updated.Status), New: optionalOf(status)})
				updated.Status = status
			}
		}

		if err := applyOptionalChange(&updated.Namespace, input.Namespace, "namespace", &changes); err != nil {
			return fmt.Errorf("update object %q: %w", key, err)
		}
		if err := applyOptionalChange(&updated.Release, input.Release, "release", &changes); err != nil {
			return fmt.Errorf("update object %q: %w", key, err)
		}
		if err := applyOptionalChange(&updated.Assignee, input.Assignee, "assignee", &changes); err != nil {
			return fmt.Errorf("update object %q: %w", key, err)
		}
		if err := applyOptionalChange(&updated.Metadata, input.Metadata, "metadata", &changes); err != nil {
			return fmt.Errorf("update object %q: %w", key, err)
		}

		if err := ensureUserHandle(ctx, tx, updated.Assignee, now); err != nil {
			return err
		}

		typedChanges, err := applyTypedChanges(ctx, tx, current, &updated, input, &changes)
		if err != nil {
			return fmt.Errorf("update object %q: %w", key, err)
		}

		var newContent *Content
		if input.Body != nil {
			contentType := ContentMarkdown
			latest, err := detailContent(ctx, tx, current.ID, nil)
			if err != nil {
				return err
			}
			nextVersion := 1
			if latest != nil {
				nextVersion = latest.Version + 1
				contentType = latest.ContentType
			}
			if input.ContentType != nil {
				if !isValidContentType(*input.ContentType) {
					return fmt.Errorf("update object %q: invalid content type %q: %w", key, *input.ContentType, ErrInvalidInput)
				}
				contentType = *input.ContentType
			}
			if latest == nil || latest.Body != *input.Body || latest.ContentType != contentType {
				newContent, err = insertContent(ctx, tx, current.ID, nextVersion, contentType, *input.Body, actor, now)
				if err != nil {
					return err
				}
				var oldVersion *string
				if latest != nil {
					oldVersion = optionalOf(fmt.Sprintf("%d", latest.Version))
				}
				changes = append(changes, fieldChange{
					Field: "body",
					Old:   oldVersion,
					New:   optionalOf(fmt.Sprintf("%d", newContent.Version)),
				})
			}
		}

		links, err := tx.ListLinks(ctx, current.ID)
		if err != nil {
			return fmt.Errorf("list links for %q: %w", key, err)
		}

		if len(changes) == 0 {
			content, err := detailContent(ctx, tx, current.ID, nil)
			if err != nil {
				return err
			}
			detail = &Detail[Object]{Item: updated, Content: content, Links: links}
			return nil
		}

		updated.Version = current.Version + 1
		updated.UpdatedAt = now
		if err := tx.UpdateObject(ctx, updated, current.Version); err != nil {
			return fmt.Errorf("update object %q: %w", key, err)
		}
		if err := persistTypedChanges(ctx, tx, updated, typedChanges); err != nil {
			return fmt.Errorf("update object %q: %w", key, err)
		}

		for _, change := range changes {
			field := change.Field
			if err := insertActivity(ctx, tx, &current.ID, actor, "update", &field, change.Old, change.New, nil, now); err != nil {
				return err
			}
		}

		content, err := detailContent(ctx, tx, current.ID, nil)
		if err != nil {
			return err
		}
		if newContent != nil {
			content = newContent
		}
		detail = &Detail[Object]{Item: updated, Content: content, Links: links}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return detail, nil
}

// ClaimTask asigna atómicamente una tarea libre al actor actual.
func (a *App) ClaimTask(ctx context.Context, key string) (*Task, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, fmt.Errorf("claim task: empty key: %w", ErrInvalidInput)
	}

	var task *Task
	err := a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}

		object, err := tx.GetObjectByKey(ctx, key)
		if err != nil {
			return fmt.Errorf("resolve task %q: %w", key, err)
		}
		if object.Type != TypeTask {
			return fmt.Errorf("claim task %q: object is %q: %w", key, object.Type, ErrNotFound)
		}
		if object.Assignee != nil {
			return fmt.Errorf("claim task %q: already assigned to %q: %w", key, *object.Assignee, ErrConflict)
		}

		if err := tx.ClaimTask(ctx, object.ID, actor, now); err != nil {
			return fmt.Errorf("claim task %q: %w", key, err)
		}

		claimed, err := tx.GetTaskByKey(ctx, key)
		if err != nil {
			return fmt.Errorf("reload task %q: %w", key, err)
		}
		task = claimed

		field := "assignee"
		summary := fmt.Sprintf("%s claimed by %s", key, actor)
		return insertActivity(ctx, tx, &object.ID, actor, "claim", &field, nil, optionalOf(actor), &summary, now)
	})
	if err != nil {
		return nil, err
	}
	return task, nil
}

// ReleaseTask libera la asignación actual y registra el evento release.
func (a *App) ReleaseTask(ctx context.Context, key string) (*Task, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, fmt.Errorf("release task: empty key: %w", ErrInvalidInput)
	}

	var task *Task
	err := a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}

		object, err := tx.GetObjectByKey(ctx, key)
		if err != nil {
			return fmt.Errorf("resolve task %q: %w", key, err)
		}
		if object.Type != TypeTask {
			return fmt.Errorf("release task %q: object is %q: %w", key, object.Type, ErrNotFound)
		}
		if object.Assignee == nil {
			return fmt.Errorf("release task %q: task is not claimed: %w", key, ErrConflict)
		}
		previous := *object.Assignee

		if err := tx.ReleaseTask(ctx, object.ID, now); err != nil {
			return fmt.Errorf("release task %q: %w", key, err)
		}

		released, err := tx.GetTaskByKey(ctx, key)
		if err != nil {
			return fmt.Errorf("reload task %q: %w", key, err)
		}
		task = released

		field := "assignee"
		summary := fmt.Sprintf("%s released by %s", key, actor)
		return insertActivity(ctx, tx, &object.ID, actor, "release", &field, optionalOf(previous), nil, &summary, now)
	})
	if err != nil {
		return nil, err
	}
	return task, nil
}

// GetProject devuelve un Project por key o slug junto con su cuerpo y enlaces.
func (a *App) GetProject(ctx context.Context, ref string) (*Detail[Project], error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, fmt.Errorf("get project: empty reference: %w", ErrInvalidInput)
	}

	project, err := a.store.GetProjectByKeyOrSlug(ctx, ref)
	if err != nil {
		return nil, fmt.Errorf("get project %q: %w", ref, err)
	}

	content, links, err := a.objectDetail(ctx, project.ID, nil)
	if err != nil {
		return nil, fmt.Errorf("get project %q: %w", ref, err)
	}
	return &Detail[Project]{Item: *project, Content: content, Links: links}, nil
}

// GetIssue devuelve un Issue tipado con la revisión solicitada o la última.
func (a *App) GetIssue(ctx context.Context, key string, contentVersion *int) (*Detail[Issue], error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, fmt.Errorf("get issue: empty key: %w", ErrInvalidInput)
	}

	issue, err := a.store.GetIssueByKey(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("get issue %q: %w", key, err)
	}

	content, links, err := a.objectDetail(ctx, issue.ID, contentVersion)
	if err != nil {
		return nil, fmt.Errorf("get issue %q: %w", key, err)
	}
	return &Detail[Issue]{Item: *issue, Content: content, Links: links}, nil
}

// GetTask devuelve una Task tipada con la revisión solicitada o la última.
func (a *App) GetTask(ctx context.Context, key string, contentVersion *int) (*Detail[Task], error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, fmt.Errorf("get task: empty key: %w", ErrInvalidInput)
	}

	task, err := a.store.GetTaskByKey(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("get task %q: %w", key, err)
	}

	content, links, err := a.objectDetail(ctx, task.ID, contentVersion)
	if err != nil {
		return nil, fmt.Errorf("get task %q: %w", key, err)
	}
	return &Detail[Task]{Item: *task, Content: content, Links: links}, nil
}

// GetSprint devuelve un Sprint tipado con sus enlaces.
func (a *App) GetSprint(ctx context.Context, key string) (*Detail[Sprint], error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, fmt.Errorf("get sprint: empty key: %w", ErrInvalidInput)
	}

	sprint, err := a.store.GetSprintByKey(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("get sprint %q: %w", key, err)
	}

	content, links, err := a.objectDetail(ctx, sprint.ID, nil)
	if err != nil {
		return nil, fmt.Errorf("get sprint %q: %w", key, err)
	}
	return &Detail[Sprint]{Item: *sprint, Content: content, Links: links}, nil
}

// GetObject devuelve un Object genérico con la revisión solicitada o la última.
func (a *App) GetObject(ctx context.Context, key string, contentVersion *int) (*Detail[Object], error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, fmt.Errorf("get object: empty key: %w", ErrInvalidInput)
	}

	object, err := a.store.GetObjectByKey(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("get object %q: %w", key, err)
	}

	content, links, err := a.objectDetail(ctx, object.ID, contentVersion)
	if err != nil {
		return nil, fmt.Errorf("get object %q: %w", key, err)
	}
	return &Detail[Object]{Item: *object, Content: content, Links: links}, nil
}

// ListProjectsPage lista, ordena y pagina proyectos segun el filtro.
func (a *App) ListProjectsPage(ctx context.Context, filter ListFilter) (Page[Project], error) {
	if err := normalizeFilterTag(&filter); err != nil {
		return Page[Project]{}, fmt.Errorf("list projects: %w", err)
	}
	page, err := a.store.ListProjectsPage(ctx, filter)
	if err != nil {
		return Page[Project]{}, fmt.Errorf("list projects: %w", err)
	}
	return page, nil
}

// ListProjects lista los proyectos activos.
func (a *App) ListProjects(ctx context.Context) ([]Project, error) {
	projects, err := a.store.ListProjects(ctx)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	return projects, nil
}

// ListSprintsPage lista, ordena y pagina sprints segun el filtro.
func (a *App) ListSprintsPage(ctx context.Context, filter ListFilter) (Page[Sprint], error) {
	if err := normalizeFilterTag(&filter); err != nil {
		return Page[Sprint]{}, fmt.Errorf("list sprints: %w", err)
	}
	page, err := a.store.ListSprintsPage(ctx, filter)
	if err != nil {
		return Page[Sprint]{}, fmt.Errorf("list sprints: %w", err)
	}
	return page, nil
}

// ListSprints lista los sprints registrados.
func (a *App) ListSprints(ctx context.Context) ([]Sprint, error) {
	sprints, err := a.store.ListSprints(ctx)
	if err != nil {
		return nil, fmt.Errorf("list sprints: %w", err)
	}
	return sprints, nil
}

// ListObjects lista, ordena y pagina objetos según el filtro.
func (a *App) ListObjects(ctx context.Context, filter ListFilter) (Page[Object], error) {
	if err := normalizeFilterTag(&filter); err != nil {
		return Page[Object]{}, fmt.Errorf("list objects: %w", err)
	}
	page, err := a.store.ListObjects(ctx, filter)
	if err != nil {
		return Page[Object]{}, fmt.Errorf("list objects: %w", err)
	}
	return page, nil
}

// ListIssues lista, ordena y pagina issues tipados segun el filtro.
func (a *App) ListIssues(ctx context.Context, filter ListFilter) (Page[Issue], error) {
	if err := normalizeFilterTag(&filter); err != nil {
		return Page[Issue]{}, fmt.Errorf("list issues: %w", err)
	}
	page, err := a.store.ListIssues(ctx, filter)
	if err != nil {
		return Page[Issue]{}, fmt.Errorf("list issues: %w", err)
	}
	return page, nil
}

// ListTasks lista, ordena y pagina tareas según el filtro y el tipo opcional.
func (a *App) ListTasks(ctx context.Context, filter ListFilter, taskType *TaskType) (Page[Task], error) {
	if taskType != nil && !isValidTaskType(*taskType) {
		return Page[Task]{}, fmt.Errorf("list tasks: invalid task type %q: %w", *taskType, ErrInvalidInput)
	}
	objectType := TypeTask
	filter.Type = &objectType
	if err := normalizeFilterTag(&filter); err != nil {
		return Page[Task]{}, fmt.Errorf("list tasks: %w", err)
	}

	page, err := a.store.ListTasks(ctx, filter, taskType)
	if err != nil {
		return Page[Task]{}, fmt.Errorf("list tasks: %w", err)
	}
	return page, nil
}

func (a *App) objectDetail(ctx context.Context, oid string, contentVersion *int) (*Content, []Link, error) {
	content, err := detailContent(ctx, a.store, oid, contentVersion)
	if err != nil {
		return nil, nil, err
	}
	links, err := a.store.ListLinks(ctx, oid)
	if err != nil {
		return nil, nil, fmt.Errorf("list links for %q: %w", oid, err)
	}
	return content, links, nil
}

type parentRef struct {
	OID string
}

func resolveParents(ctx context.Context, tx Transaction, issueKey, projectRef, specKey *string) ([]parentRef, error) {
	parents := make([]parentRef, 0, 3)

	if specKey != nil && strings.TrimSpace(*specKey) != "" {
		spec, err := tx.GetObjectByKey(ctx, strings.TrimSpace(*specKey))
		if err != nil {
			return nil, fmt.Errorf("resolve spec %q: %w", *specKey, err)
		}
		if spec.Type != TypeSpec {
			return nil, fmt.Errorf("resolve spec %q: object is %q: %w", *specKey, spec.Type, ErrInvalidInput)
		}
		parents = append(parents, parentRef{OID: spec.ID})
	}

	if issueKey != nil && strings.TrimSpace(*issueKey) != "" {
		issue, err := tx.GetObjectByKey(ctx, strings.TrimSpace(*issueKey))
		if err != nil {
			return nil, fmt.Errorf("resolve issue %q: %w", *issueKey, err)
		}
		if issue.Type != TypeIssue {
			return nil, fmt.Errorf("resolve issue %q: object is %q: %w", *issueKey, issue.Type, ErrInvalidInput)
		}
		parents = append(parents, parentRef{OID: issue.ID})
	}

	if projectRef != nil && strings.TrimSpace(*projectRef) != "" {
		project, err := tx.GetProjectByKeyOrSlug(ctx, strings.TrimSpace(*projectRef))
		if err != nil {
			return nil, fmt.Errorf("resolve project %q: %w", *projectRef, err)
		}
		parents = append(parents, parentRef{OID: project.ID})
	}

	return parents, nil
}

func linkParents(ctx context.Context, tx Transaction, srcOID string, parents []parentRef, now string) ([]Link, error) {
	links := make([]Link, 0, len(parents))
	for _, parent := range parents {
		link, err := insertLink(ctx, tx, srcOID, parent.OID, LinkLinksTo, now)
		if err != nil {
			return nil, err
		}
		links = append(links, *link)
	}
	return links, nil
}

type typedChanges struct {
	project  *Project
	issue    *Issue
	task     *Task
	sprint   *Sprint
	testcase *Testcase
	memory   *Memory
	profile  *Profile
}

func applyOptionalChange(dst **string, src *string, field string, changes *[]fieldChange) error {
	if src == nil {
		return nil
	}
	next := cleanOptional(src)
	if sameOptional(*dst, next) {
		return nil
	}
	*changes = append(*changes, fieldChange{Field: field, Old: stringValue(*dst), New: stringValue(next)})
	*dst = next
	return nil
}

func applyTypedChanges(
	ctx context.Context,
	tx Transaction,
	current *Object,
	updated *Object,
	input UpdateObjectInput,
	changes *[]fieldChange,
) (*typedChanges, error) {
	result := &typedChanges{}

	if input.IssueType != nil && current.Type != TypeIssue {
		return nil, fmt.Errorf("issue type does not apply to %q: %w", current.Type, ErrInvalidInput)
	}
	if input.ExternalRef != nil && current.Type != TypeTask {
		return nil, fmt.Errorf("external reference does not apply to %q: %w", current.Type, ErrInvalidInput)
	}
	if input.RepoURL != nil && current.Type != TypeProject {
		return nil, fmt.Errorf("repository URL does not apply to %q: %w", current.Type, ErrInvalidInput)
	}
	if input.Mode != nil && current.Type != TypeTestcase {
		return nil, fmt.Errorf("testcase mode does not apply to %q: %w", current.Type, ErrInvalidInput)
	}
	if (input.Goal != nil || input.Acceptance != nil || input.StartsAt != nil || input.EndsAt != nil) && current.Type != TypeSprint {
		return nil, fmt.Errorf("sprint fields do not apply to %q: %w", current.Type, ErrInvalidInput)
	}
	if input.Scope != nil && current.Type != TypeMemory {
		return nil, fmt.Errorf("scope does not apply to %q: %w", current.Type, ErrInvalidInput)
	}
	if input.Role != nil && current.Type != TypeProfile {
		return nil, fmt.Errorf("role does not apply to %q: %w", current.Type, ErrInvalidInput)
	}

	switch current.Type {
	case TypeProject:
		project, err := tx.GetProjectByKeyOrSlug(ctx, current.Key)
		if err != nil {
			return nil, fmt.Errorf("load project %q: %w", current.Key, err)
		}
		if input.RepoURL != nil {
			next := cleanOptional(input.RepoURL)
			if !sameOptional(project.RepoURL, next) {
				*changes = append(*changes, fieldChange{Field: "repo_url", Old: stringValue(project.RepoURL), New: stringValue(next)})
				project.RepoURL = next
			}
		}
		project.Object = *updated
		result.project = project

	case TypeIssue:
		issue, err := tx.GetIssueByKey(ctx, current.Key)
		if err != nil {
			return nil, fmt.Errorf("load issue %q: %w", current.Key, err)
		}
		if input.IssueType != nil {
			if !isValidIssueType(*input.IssueType) {
				return nil, fmt.Errorf("invalid issue type %q: %w", *input.IssueType, ErrInvalidInput)
			}
			if *input.IssueType != issue.IssueType {
				*changes = append(*changes, fieldChange{Field: "issue_type", Old: optionalOf(string(issue.IssueType)), New: optionalOf(string(*input.IssueType))})
				issue.IssueType = *input.IssueType
			}
		}
		issue.Object = *updated
		result.issue = issue

	case TypeTask:
		task, err := tx.GetTaskByKey(ctx, current.Key)
		if err != nil {
			return nil, fmt.Errorf("load task %q: %w", current.Key, err)
		}
		if input.ExternalRef != nil {
			next := cleanOptional(input.ExternalRef)
			if !sameOptional(task.ExternalRef, next) {
				*changes = append(*changes, fieldChange{Field: "external_ref", Old: stringValue(task.ExternalRef), New: stringValue(next)})
				task.ExternalRef = next
			}
		}
		task.Object = *updated
		result.task = task

	case TypeSprint:
		sprint, err := tx.GetSprintByKey(ctx, current.Key)
		if err != nil {
			return nil, fmt.Errorf("load sprint %q: %w", current.Key, err)
		}
		if input.Goal != nil {
			goal := strings.TrimSpace(*input.Goal)
			if goal == "" {
				return nil, fmt.Errorf("empty goal: %w", ErrInvalidInput)
			}
			if goal != sprint.Goal {
				*changes = append(*changes, fieldChange{Field: "goal", Old: optionalOf(sprint.Goal), New: optionalOf(goal)})
				sprint.Goal = goal
			}
		}
		if err := applyOptionalChange(&sprint.Acceptance, input.Acceptance, "acceptance", changes); err != nil {
			return nil, err
		}
		if err := applyOptionalChange(&sprint.StartsAt, input.StartsAt, "starts_at", changes); err != nil {
			return nil, err
		}
		if err := applyOptionalChange(&sprint.EndsAt, input.EndsAt, "ends_at", changes); err != nil {
			return nil, err
		}
		sprint.Object = *updated
		result.sprint = sprint

	case TypeMemory:
		memory, err := tx.GetMemoryByKey(ctx, current.Key)
		if err != nil {
			return nil, fmt.Errorf("load memory %q: %w", current.Key, err)
		}
		if input.Scope != nil {
			scope := strings.TrimSpace(*input.Scope)
			if scope == "" {
				return nil, fmt.Errorf("empty scope: %w", ErrInvalidInput)
			}
			if scope != memory.Scope {
				*changes = append(*changes, fieldChange{Field: "scope", Old: optionalOf(memory.Scope), New: optionalOf(scope)})
				memory.Scope = scope
			}
		}
		memory.Object = *updated
		result.memory = memory

	case TypeProfile:
		profile, err := tx.GetProfileByKeyOrSlug(ctx, current.Key)
		if err != nil {
			return nil, fmt.Errorf("load profile %q: %w", current.Key, err)
		}
		if input.Role != nil {
			next := cleanOptional(input.Role)
			if !sameOptional(profile.Role, next) {
				*changes = append(*changes, fieldChange{Field: "role", Old: stringValue(profile.Role), New: stringValue(next)})
				profile.Role = next
			}
		}
		profile.Object = *updated
		result.profile = profile

	case TypeTestcase:
		testcase, err := tx.GetTestcaseByKey(ctx, current.Key)
		if err != nil {
			return nil, fmt.Errorf("load testcase %q: %w", current.Key, err)
		}
		if input.Mode != nil {
			if !isValidTestcaseMode(*input.Mode) {
				return nil, fmt.Errorf("invalid testcase mode %q: %w", *input.Mode, ErrInvalidInput)
			}
			if *input.Mode != testcase.Mode {
				*changes = append(*changes, fieldChange{
					Field: "mode",
					Old:   optionalOf(string(testcase.Mode)),
					New:   optionalOf(string(*input.Mode)),
				})
				testcase.Mode = *input.Mode
			}
		}
		testcase.Object = *updated
		result.testcase = testcase

	case TypeSpec, TypeWiki, TypeSkill, TypeGoal, TypeTestsuite:
		// These types only expose base attributes and versioned contents through
		// UpdateObject; type-specific fields are managed by their dedicated flows.

	default:
		return nil, fmt.Errorf("unsupported object type %q: %w", current.Type, ErrInvalidInput)
	}

	return result, nil
}

func persistTypedChanges(ctx context.Context, tx Transaction, object Object, changes *typedChanges) error {
	switch object.Type {
	case TypeProject:
		if changes.project != nil {
			return tx.UpdateProject(ctx, *changes.project)
		}
	case TypeIssue:
		if changes.issue != nil {
			return tx.UpdateIssue(ctx, *changes.issue)
		}
	case TypeTask:
		if changes.task != nil {
			return tx.UpdateTask(ctx, *changes.task)
		}
	case TypeMemory:
		if changes.memory != nil {
			return tx.UpdateMemory(ctx, *changes.memory)
		}
	case TypeProfile:
		if changes.profile != nil {
			return tx.UpdateProfile(ctx, *changes.profile)
		}
	case TypeSprint:
		if changes.sprint != nil {
			return tx.UpdateSprint(ctx, *changes.sprint)
		}
	case TypeTestcase:
		if changes.testcase != nil {
			return tx.UpdateTestcase(ctx, *changes.testcase)
		}
	}
	return nil
}
