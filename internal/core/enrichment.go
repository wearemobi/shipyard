package core

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// CreateGoalInput defines the fields accepted when creating a Goal.
type CreateGoalInput struct {
	Title     string
	Body      *string
	Namespace *string
	Release   *string
	Assignee  *string
	Metadata  *string
}

// ObjectTags is the stable result of tag operations on one Object.
type ObjectTags struct {
	Object string   `json:"object"`
	Tags   []string `json:"tags"`
}

// AddCommentInput defines the fields accepted when commenting on an Object.
type AddCommentInput struct {
	ObjectKey string
	Body      string
}

const (
	commentSequenceType ObjectType = "comment"
	maxTagNameLength               = 64
)

// NormalizeTagName trims, lowercases and validates a plain tag label.
func NormalizeTagName(raw string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(raw))
	if name == "" {
		return "", fmt.Errorf("tag name is empty: %w", ErrInvalidInput)
	}
	if len(name) > maxTagNameLength {
		return "", fmt.Errorf("tag name %q exceeds %d characters: %w", raw, maxTagNameLength, ErrInvalidInput)
	}
	for index := 0; index < len(name); index++ {
		ch := name[index]
		if index == 0 {
			if (ch < 'a' || ch > 'z') && (ch < '0' || ch > '9') {
				return "", fmt.Errorf("tag name %q must start with a letter or digit: %w", raw, ErrInvalidInput)
			}
			continue
		}
		allowed := (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') ||
			ch == '.' || ch == '_' || ch == ':' || ch == '/' || ch == '-'
		if !allowed {
			return "", fmt.Errorf("tag name %q contains invalid character %q: %w", raw, ch, ErrInvalidInput)
		}
	}
	return name, nil
}

func normalizeFilterTag(filter *ListFilter) error {
	if filter == nil || filter.Tag == nil {
		return nil
	}
	normalized, err := NormalizeTagName(*filter.Tag)
	if err != nil {
		return fmt.Errorf("invalid tag filter: %w", err)
	}
	filter.Tag = &normalized
	return nil
}

func normalizeTagNames(names []string) ([]string, error) {
	if len(names) == 0 {
		return nil, fmt.Errorf("at least one tag is required: %w", ErrInvalidInput)
	}
	unique := make([]string, 0, len(names))
	seen := make(map[string]struct{}, len(names))
	for _, raw := range names {
		name, err := NormalizeTagName(raw)
		if err != nil {
			return nil, err
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		unique = append(unique, name)
	}
	return unique, nil
}

func sortedTagNames(tags []Tag) []string {
	names := make([]string, 0, len(tags))
	for _, tag := range tags {
		names = append(names, tag.Name)
	}
	sort.Strings(names)
	return names
}

// CreateGoal registers a Goal in active status with an optional versioned body.
func (a *App) CreateGoal(ctx context.Context, input CreateGoalInput) (*Detail[Goal], error) {
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return nil, fmt.Errorf("create goal: empty title: %w", ErrInvalidInput)
	}

	var detail *Detail[Goal]
	err := a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}
		if err := ensureUserHandle(ctx, tx, input.Assignee, now); err != nil {
			return err
		}

		object, err := a.insertObject(ctx, tx, objectDraft{
			Type:      TypeGoal,
			Title:     title,
			Status:    defaultStatus(TypeGoal),
			Namespace: input.Namespace,
			Release:   input.Release,
			Assignee:  input.Assignee,
			Metadata:  input.Metadata,
		}, actor, now)
		if err != nil {
			return err
		}

		goal := Goal{Object: *object}
		if err := tx.InsertGoal(ctx, goal); err != nil {
			return fmt.Errorf("insert goal %q: %w", object.Key, err)
		}

		var content *Content
		if input.Body != nil {
			content, err = insertContent(ctx, tx, object.ID, 1, ContentMarkdown, *input.Body, actor, now)
			if err != nil {
				return err
			}
		}

		if err := insertActivity(ctx, tx, &object.ID, actor, "create", nil, nil, nil, optionalOf(object.Key), now); err != nil {
			return err
		}

		detail = &Detail[Goal]{Item: goal, Content: content, Links: []Link{}}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return detail, nil
}

// GetGoal returns a Goal by key with its latest content and links.
func (a *App) GetGoal(ctx context.Context, key string) (*Detail[Goal], error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, fmt.Errorf("get goal: empty key: %w", ErrInvalidInput)
	}

	goal, err := a.store.GetGoalByKey(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("get goal %q: %w", key, err)
	}
	content, links, err := a.objectDetail(ctx, goal.ID, nil)
	if err != nil {
		return nil, fmt.Errorf("get goal %q: %w", key, err)
	}
	return &Detail[Goal]{Item: *goal, Content: content, Links: links}, nil
}

// ListGoals lists, sorts and pages goals according to filter.
func (a *App) ListGoals(ctx context.Context, filter ListFilter) (Page[Goal], error) {
	if err := normalizeFilterTag(&filter); err != nil {
		return Page[Goal]{}, fmt.Errorf("list goals: %w", err)
	}
	page, err := a.store.ListGoals(ctx, filter)
	if err != nil {
		return Page[Goal]{}, fmt.Errorf("list goals: %w", err)
	}
	return page, nil
}

// AddTags attaches one or more plain labels to any Object idempotently.
func (a *App) AddTags(ctx context.Context, objectKey string, names []string) (*ObjectTags, error) {
	objectKey = strings.TrimSpace(objectKey)
	if objectKey == "" {
		return nil, fmt.Errorf("add tags: empty object key: %w", ErrInvalidInput)
	}
	normalized, err := normalizeTagNames(names)
	if err != nil {
		return nil, fmt.Errorf("add tags: %w", err)
	}

	var result *ObjectTags
	err = a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}

		object, err := tx.GetObjectByKey(ctx, objectKey)
		if err != nil {
			return fmt.Errorf("resolve object %q: %w", objectKey, err)
		}
		existing, err := tx.ListObjectTags(ctx, object.ID)
		if err != nil {
			return fmt.Errorf("list tags for %q: %w", objectKey, err)
		}
		attached := make(map[string]struct{}, len(existing))
		for _, tag := range existing {
			attached[tag.Name] = struct{}{}
		}

		for _, name := range normalized {
			tag, err := tx.GetTagByName(ctx, name)
			if errors.Is(err, ErrNotFound) {
				id, idErr := newID()
				if idErr != nil {
					return idErr
				}
				tag = &Tag{ID: id, Name: name, CreatedAt: now}
				if insertErr := tx.InsertTag(ctx, *tag); insertErr != nil {
					return fmt.Errorf("insert tag %q: %w", name, insertErr)
				}
			} else if err != nil {
				return fmt.Errorf("resolve tag %q: %w", name, err)
			}

			if _, ok := attached[name]; ok {
				continue
			}
			if err := tx.AddObjectTag(ctx, object.ID, tag.ID, now); err != nil {
				return fmt.Errorf("attach tag %q to %q: %w", name, objectKey, err)
			}
			attached[name] = struct{}{}
			field := "tags"
			summary := fmt.Sprintf("tag %s added", name)
			if err := insertActivity(ctx, tx, &object.ID, actor, "tag", &field, nil, optionalOf(name), &summary, now); err != nil {
				return err
			}
		}

		current, err := tx.ListObjectTags(ctx, object.ID)
		if err != nil {
			return fmt.Errorf("list tags for %q: %w", objectKey, err)
		}
		result = &ObjectTags{Object: object.Key, Tags: sortedTagNames(current)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// RemoveTags detaches labels from an Object and prunes tags left unused.
func (a *App) RemoveTags(ctx context.Context, objectKey string, names []string) (*ObjectTags, error) {
	objectKey = strings.TrimSpace(objectKey)
	if objectKey == "" {
		return nil, fmt.Errorf("remove tags: empty object key: %w", ErrInvalidInput)
	}
	normalized, err := normalizeTagNames(names)
	if err != nil {
		return nil, fmt.Errorf("remove tags: %w", err)
	}

	var result *ObjectTags
	err = a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}

		object, err := tx.GetObjectByKey(ctx, objectKey)
		if err != nil {
			return fmt.Errorf("resolve object %q: %w", objectKey, err)
		}
		existing, err := tx.ListObjectTags(ctx, object.ID)
		if err != nil {
			return fmt.Errorf("list tags for %q: %w", objectKey, err)
		}
		attached := make(map[string]string, len(existing))
		for _, tag := range existing {
			attached[tag.Name] = tag.ID
		}

		for _, name := range normalized {
			tagID, ok := attached[name]
			if !ok {
				return fmt.Errorf("tag %q is not attached to %q: %w", name, objectKey, ErrNotFound)
			}
			if err := tx.RemoveObjectTag(ctx, object.ID, tagID); err != nil {
				return fmt.Errorf("detach tag %q from %q: %w", name, objectKey, err)
			}
			if err := tx.DeleteTagIfUnused(ctx, tagID); err != nil {
				return fmt.Errorf("prune tag %q: %w", name, err)
			}
			delete(attached, name)
			field := "tags"
			summary := fmt.Sprintf("tag %s removed", name)
			if err := insertActivity(ctx, tx, &object.ID, actor, "tag", &field, optionalOf(name), nil, &summary, now); err != nil {
				return err
			}
		}

		current, err := tx.ListObjectTags(ctx, object.ID)
		if err != nil {
			return fmt.Errorf("list tags for %q: %w", objectKey, err)
		}
		result = &ObjectTags{Object: object.Key, Tags: sortedTagNames(current)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// ListObjectTags returns the sorted tags attached to an Object.
func (a *App) ListObjectTags(ctx context.Context, objectKey string) (*ObjectTags, error) {
	objectKey = strings.TrimSpace(objectKey)
	if objectKey == "" {
		return nil, fmt.Errorf("list object tags: empty object key: %w", ErrInvalidInput)
	}
	object, err := a.store.GetObjectByKey(ctx, objectKey)
	if err != nil {
		return nil, fmt.Errorf("resolve object %q: %w", objectKey, err)
	}
	tags, err := a.store.ListObjectTags(ctx, object.ID)
	if err != nil {
		return nil, fmt.Errorf("list tags for %q: %w", objectKey, err)
	}
	return &ObjectTags{Object: object.Key, Tags: sortedTagNames(tags)}, nil
}

// ListTags returns all tags with usage counts ordered by name.
func (a *App) ListTags(ctx context.Context) ([]TagUsage, error) {
	usage, err := a.store.ListTags(ctx)
	if err != nil {
		return nil, fmt.Errorf("list tags: %w", err)
	}
	if usage == nil {
		usage = []TagUsage{}
	}
	return usage, nil
}

// AddComment attaches a flat comment to any Object and logs activity on it.
func (a *App) AddComment(ctx context.Context, input AddCommentInput) (*Comment, error) {
	objectKey := strings.TrimSpace(input.ObjectKey)
	if objectKey == "" {
		return nil, fmt.Errorf("add comment: empty object key: %w", ErrInvalidInput)
	}
	if strings.TrimSpace(input.Body) == "" {
		return nil, fmt.Errorf("add comment: empty body: %w", ErrInvalidInput)
	}

	var comment *Comment
	err := a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}

		object, err := tx.GetObjectByKey(ctx, objectKey)
		if err != nil {
			return fmt.Errorf("resolve object %q: %w", objectKey, err)
		}
		sequence, err := tx.NextSequence(ctx, commentSequenceType)
		if err != nil {
			return fmt.Errorf("next comment sequence: %w", err)
		}
		id, err := newID()
		if err != nil {
			return err
		}
		key := fmt.Sprintf("COMMENT-%03d", sequence)
		comment = &Comment{
			ID:        id,
			Key:       key,
			OID:       object.ID,
			ObjectKey: object.Key,
			Author:    actor,
			Body:      input.Body,
			CreatedAt: now,
			UpdatedAt: now,
		}
		if err := tx.InsertComment(ctx, *comment); err != nil {
			return fmt.Errorf("insert comment %q: %w", key, err)
		}
		summary := fmt.Sprintf("%s added", key)
		if err := insertActivity(ctx, tx, &object.ID, actor, "comment", nil, nil, nil, &summary, now); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return comment, nil
}

// GetComment returns a comment by its COMMENT-NNN key.
func (a *App) GetComment(ctx context.Context, key string) (*Comment, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, fmt.Errorf("get comment: empty key: %w", ErrInvalidInput)
	}
	comment, err := a.store.GetCommentByKey(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("get comment %q: %w", key, err)
	}
	return comment, nil
}

// ListComments returns comments attached to an Object in chronological order.
func (a *App) ListComments(ctx context.Context, objectKey string) ([]Comment, error) {
	objectKey = strings.TrimSpace(objectKey)
	if objectKey == "" {
		return nil, fmt.Errorf("list comments: empty object key: %w", ErrInvalidInput)
	}
	object, err := a.store.GetObjectByKey(ctx, objectKey)
	if err != nil {
		return nil, fmt.Errorf("resolve object %q: %w", objectKey, err)
	}
	comments, err := a.store.ListComments(ctx, object.ID)
	if err != nil {
		return nil, fmt.Errorf("list comments for %q: %w", objectKey, err)
	}
	if comments == nil {
		comments = []Comment{}
	}
	return comments, nil
}

// UpdateComment edits a comment body and logs activity on its target Object.
func (a *App) UpdateComment(ctx context.Context, key string, body string) (*Comment, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, fmt.Errorf("update comment: empty key: %w", ErrInvalidInput)
	}
	if strings.TrimSpace(body) == "" {
		return nil, fmt.Errorf("update comment %q: empty body: %w", key, ErrInvalidInput)
	}

	var updated *Comment
	err := a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}
		current, err := tx.GetCommentByKey(ctx, key)
		if err != nil {
			return fmt.Errorf("resolve comment %q: %w", key, err)
		}
		if err := tx.UpdateCommentBody(ctx, current.ID, body, now); err != nil {
			return fmt.Errorf("update comment %q: %w", key, err)
		}
		summary := fmt.Sprintf("%s updated", key)
		if err := insertActivity(ctx, tx, &current.OID, actor, "comment", nil, nil, nil, &summary, now); err != nil {
			return err
		}
		reloaded, err := tx.GetCommentByKey(ctx, key)
		if err != nil {
			return fmt.Errorf("reload comment %q: %w", key, err)
		}
		updated = reloaded
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// DeleteComment removes a comment and logs activity on its target Object.
func (a *App) DeleteComment(ctx context.Context, key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return fmt.Errorf("delete comment: empty key: %w", ErrInvalidInput)
	}

	err := a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}
		current, err := tx.GetCommentByKey(ctx, key)
		if err != nil {
			return fmt.Errorf("resolve comment %q: %w", key, err)
		}
		if err := tx.DeleteComment(ctx, current.ID); err != nil {
			return fmt.Errorf("delete comment %q: %w", key, err)
		}
		summary := fmt.Sprintf("%s deleted", key)
		if err := insertActivity(ctx, tx, &current.OID, actor, "comment", nil, nil, nil, &summary, now); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("delete comment %q: %w", key, err)
	}
	return nil
}
