package core

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// CreateWikiInput defines the fields accepted when creating a Wiki page.
type CreateWikiInput struct {
	Slug       string
	Title      string
	Body       *string
	ProjectRef *string
	Namespace  *string
	Release    *string
	Assignee   *string
	Metadata   *string
}

// CreateSkillInput defines the fields accepted when creating a Skill.
type CreateSkillInput struct {
	Slug       string
	Title      string
	Body       *string
	ProjectRef *string
	Namespace  *string
	Release    *string
	Assignee   *string
	Metadata   *string
}

// CreateProfileInput defines the fields accepted when creating a Profile.
type CreateProfileInput struct {
	Slug       string
	Title      string
	Role       *string
	Body       *string
	ProjectRef *string
	Namespace  *string
	Release    *string
	Assignee   *string
	Metadata   *string
}

// CreateMemoryInput defines the fields accepted when creating a Memory.
type CreateMemoryInput struct {
	Title      string
	Scope      string
	Body       *string
	ProjectRef *string
	Namespace  *string
	Release    *string
	Assignee   *string
	Metadata   *string
}

func resolveProjectRef(ctx context.Context, tx Transaction, ref *string) (*Project, error) {
	cleaned := cleanOptional(ref)
	if cleaned == nil {
		return nil, nil
	}
	project, err := tx.GetProjectByKeyOrSlug(ctx, *cleaned)
	if err != nil {
		return nil, fmt.Errorf("resolve project %q: %w", *cleaned, err)
	}
	return project, nil
}

// CreateWiki registers a draft Wiki page with a unique slug.
func (a *App) CreateWiki(ctx context.Context, input CreateWikiInput) (*Detail[Wiki], error) {
	slug := strings.TrimSpace(input.Slug)
	title := strings.TrimSpace(input.Title)
	if slug == "" {
		return nil, fmt.Errorf("create wiki: empty slug: %w", ErrInvalidInput)
	}
	if title == "" {
		return nil, fmt.Errorf("create wiki: empty title: %w", ErrInvalidInput)
	}

	var detail *Detail[Wiki]
	err := a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}
		if err := ensureUserHandle(ctx, tx, input.Assignee, now); err != nil {
			return err
		}
		project, err := resolveProjectRef(ctx, tx, input.ProjectRef)
		if err != nil {
			return err
		}
		if _, lookupErr := tx.GetWikiByKeyOrSlug(ctx, slug); lookupErr == nil {
			return fmt.Errorf("create wiki %q: slug already exists: %w", slug, ErrConflict)
		} else if !errors.Is(lookupErr, ErrNotFound) {
			return fmt.Errorf("check wiki slug %q: %w", slug, lookupErr)
		}

		object, err := a.insertObject(ctx, tx, objectDraft{
			Type:      TypeWiki,
			Title:     title,
			Status:    defaultStatus(TypeWiki),
			Namespace: input.Namespace,
			Release:   input.Release,
			Assignee:  input.Assignee,
			Metadata:  input.Metadata,
		}, actor, now)
		if err != nil {
			return err
		}

		wiki := Wiki{Object: *object, Slug: slug}
		if err := tx.InsertWiki(ctx, wiki); err != nil {
			return fmt.Errorf("insert wiki %q: %w", object.Key, err)
		}

		var content *Content
		if input.Body != nil {
			content, err = insertContent(ctx, tx, object.ID, 1, ContentMarkdown, *input.Body, actor, now)
			if err != nil {
				return err
			}
		}

		links := make([]Link, 0, 1)
		if project != nil {
			link, err := insertLink(ctx, tx, object.ID, project.ID, LinkLinksTo, now)
			if err != nil {
				return fmt.Errorf("link wiki %q to project %q: %w", object.Key, project.Key, err)
			}
			links = append(links, *link)
		}

		if err := insertActivity(ctx, tx, &object.ID, actor, "create", nil, nil, nil, optionalOf(object.Key), now); err != nil {
			return err
		}

		detail = &Detail[Wiki]{Item: wiki, Content: content, Links: links}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return detail, nil
}

// GetWiki returns a Wiki by key or slug with its latest content and links.
func (a *App) GetWiki(ctx context.Context, ref string) (*Detail[Wiki], error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, fmt.Errorf("get wiki: empty reference: %w", ErrInvalidInput)
	}

	wiki, err := a.store.GetWikiByKeyOrSlug(ctx, ref)
	if err != nil {
		return nil, fmt.Errorf("get wiki %q: %w", ref, err)
	}
	content, links, err := a.objectDetail(ctx, wiki.ID, nil)
	if err != nil {
		return nil, fmt.Errorf("get wiki %q: %w", ref, err)
	}
	return &Detail[Wiki]{Item: *wiki, Content: content, Links: links}, nil
}

// ListWikis lists wiki pages ordered and paginated by the given filter.
func (a *App) ListWikis(ctx context.Context, filter ListFilter) (Page[Wiki], error) {
	page, err := a.store.ListWikis(ctx, filter)
	if err != nil {
		return Page[Wiki]{}, fmt.Errorf("list wikis: %w", err)
	}
	return page, nil
}

// CreateSkill registers a draft Skill with a unique slug.
func (a *App) CreateSkill(ctx context.Context, input CreateSkillInput) (*Detail[Skill], error) {
	slug := strings.TrimSpace(input.Slug)
	title := strings.TrimSpace(input.Title)
	if slug == "" {
		return nil, fmt.Errorf("create skill: empty slug: %w", ErrInvalidInput)
	}
	if title == "" {
		return nil, fmt.Errorf("create skill: empty title: %w", ErrInvalidInput)
	}

	var detail *Detail[Skill]
	err := a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}
		if err := ensureUserHandle(ctx, tx, input.Assignee, now); err != nil {
			return err
		}
		project, err := resolveProjectRef(ctx, tx, input.ProjectRef)
		if err != nil {
			return err
		}
		if _, lookupErr := tx.GetSkillByKeyOrSlug(ctx, slug); lookupErr == nil {
			return fmt.Errorf("create skill %q: slug already exists: %w", slug, ErrConflict)
		} else if !errors.Is(lookupErr, ErrNotFound) {
			return fmt.Errorf("check skill slug %q: %w", slug, lookupErr)
		}

		object, err := a.insertObject(ctx, tx, objectDraft{
			Type:      TypeSkill,
			Title:     title,
			Status:    defaultStatus(TypeSkill),
			Namespace: input.Namespace,
			Release:   input.Release,
			Assignee:  input.Assignee,
			Metadata:  input.Metadata,
		}, actor, now)
		if err != nil {
			return err
		}

		skill := Skill{Object: *object, Slug: slug}
		if err := tx.InsertSkill(ctx, skill); err != nil {
			return fmt.Errorf("insert skill %q: %w", object.Key, err)
		}

		var content *Content
		if input.Body != nil {
			content, err = insertContent(ctx, tx, object.ID, 1, ContentMarkdown, *input.Body, actor, now)
			if err != nil {
				return err
			}
		}

		links := make([]Link, 0, 1)
		if project != nil {
			link, err := insertLink(ctx, tx, object.ID, project.ID, LinkLinksTo, now)
			if err != nil {
				return fmt.Errorf("link skill %q to project %q: %w", object.Key, project.Key, err)
			}
			links = append(links, *link)
		}

		if err := insertActivity(ctx, tx, &object.ID, actor, "create", nil, nil, nil, optionalOf(object.Key), now); err != nil {
			return err
		}

		detail = &Detail[Skill]{Item: skill, Content: content, Links: links}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return detail, nil
}

// GetSkill returns a Skill by key or slug with its latest content and links.
func (a *App) GetSkill(ctx context.Context, ref string) (*Detail[Skill], error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, fmt.Errorf("get skill: empty reference: %w", ErrInvalidInput)
	}

	skill, err := a.store.GetSkillByKeyOrSlug(ctx, ref)
	if err != nil {
		return nil, fmt.Errorf("get skill %q: %w", ref, err)
	}
	content, links, err := a.objectDetail(ctx, skill.ID, nil)
	if err != nil {
		return nil, fmt.Errorf("get skill %q: %w", ref, err)
	}
	return &Detail[Skill]{Item: *skill, Content: content, Links: links}, nil
}

// ListSkills lists skills ordered and paginated by the given filter.
func (a *App) ListSkills(ctx context.Context, filter ListFilter) (Page[Skill], error) {
	page, err := a.store.ListSkills(ctx, filter)
	if err != nil {
		return Page[Skill]{}, fmt.Errorf("list skills: %w", err)
	}
	return page, nil
}

// CreateProfile registers a draft Profile with a unique slug.
func (a *App) CreateProfile(ctx context.Context, input CreateProfileInput) (*ProfileDetail, error) {
	slug := strings.TrimSpace(input.Slug)
	title := strings.TrimSpace(input.Title)
	if slug == "" {
		return nil, fmt.Errorf("create profile: empty slug: %w", ErrInvalidInput)
	}
	if title == "" {
		return nil, fmt.Errorf("create profile: empty title: %w", ErrInvalidInput)
	}

	var detail *ProfileDetail
	err := a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}
		if err := ensureUserHandle(ctx, tx, input.Assignee, now); err != nil {
			return err
		}
		project, err := resolveProjectRef(ctx, tx, input.ProjectRef)
		if err != nil {
			return err
		}
		if _, lookupErr := tx.GetProfileByKeyOrSlug(ctx, slug); lookupErr == nil {
			return fmt.Errorf("create profile %q: slug already exists: %w", slug, ErrConflict)
		} else if !errors.Is(lookupErr, ErrNotFound) {
			return fmt.Errorf("check profile slug %q: %w", slug, lookupErr)
		}

		object, err := a.insertObject(ctx, tx, objectDraft{
			Type:      TypeProfile,
			Title:     title,
			Status:    defaultStatus(TypeProfile),
			Namespace: input.Namespace,
			Release:   input.Release,
			Assignee:  input.Assignee,
			Metadata:  input.Metadata,
		}, actor, now)
		if err != nil {
			return err
		}

		profile := Profile{Object: *object, Slug: slug, Role: cleanOptional(input.Role)}
		if err := tx.InsertProfile(ctx, profile); err != nil {
			return fmt.Errorf("insert profile %q: %w", object.Key, err)
		}

		var content *Content
		if input.Body != nil {
			content, err = insertContent(ctx, tx, object.ID, 1, ContentMarkdown, *input.Body, actor, now)
			if err != nil {
				return err
			}
		}

		links := make([]Link, 0, 1)
		if project != nil {
			link, err := insertLink(ctx, tx, object.ID, project.ID, LinkLinksTo, now)
			if err != nil {
				return fmt.Errorf("link profile %q to project %q: %w", object.Key, project.Key, err)
			}
			links = append(links, *link)
		}

		if err := insertActivity(ctx, tx, &object.ID, actor, "create", nil, nil, nil, optionalOf(object.Key), now); err != nil {
			return err
		}

		detail = &ProfileDetail{Item: profile, Content: content, Links: links, Skills: []Skill{}}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return detail, nil
}

// GetProfile returns a Profile by key or slug with its body, links, and ordered skills.
func (a *App) GetProfile(ctx context.Context, ref string) (*ProfileDetail, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, fmt.Errorf("get profile: empty reference: %w", ErrInvalidInput)
	}

	profile, err := a.store.GetProfileByKeyOrSlug(ctx, ref)
	if err != nil {
		return nil, fmt.Errorf("get profile %q: %w", ref, err)
	}
	content, links, err := a.objectDetail(ctx, profile.ID, nil)
	if err != nil {
		return nil, fmt.Errorf("get profile %q: %w", ref, err)
	}
	skills, err := a.store.ListProfileSkills(ctx, profile.ID)
	if err != nil {
		return nil, fmt.Errorf("get profile %q skills: %w", ref, err)
	}
	return &ProfileDetail{Item: *profile, Content: content, Links: links, Skills: skills}, nil
}

// ListProfiles lists profiles ordered and paginated by the given filter.
func (a *App) ListProfiles(ctx context.Context, filter ListFilter) (Page[Profile], error) {
	page, err := a.store.ListProfiles(ctx, filter)
	if err != nil {
		return Page[Profile]{}, fmt.Errorf("list profiles: %w", err)
	}
	return page, nil
}

// AddSkillToProfile attaches a skill to a profile bundle in stable order.
func (a *App) AddSkillToProfile(ctx context.Context, profileRef string, skillRef string) (*ProfileDetail, error) {
	profileRef = strings.TrimSpace(profileRef)
	skillRef = strings.TrimSpace(skillRef)
	if profileRef == "" || skillRef == "" {
		return nil, fmt.Errorf("add skill to profile: empty reference: %w", ErrInvalidInput)
	}

	err := a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}
		profile, err := tx.GetProfileByKeyOrSlug(ctx, profileRef)
		if err != nil {
			return fmt.Errorf("resolve profile %q: %w", profileRef, err)
		}
		skill, err := tx.GetSkillByKeyOrSlug(ctx, skillRef)
		if err != nil {
			return fmt.Errorf("resolve skill %q: %w", skillRef, err)
		}
		if err := tx.AddProfileSkill(ctx, profile.ID, skill.ID); err != nil {
			return err
		}
		summary := fmt.Sprintf("%s attached to %s", skill.Key, profile.Key)
		return insertActivity(ctx, tx, &profile.ID, actor, "link", optionalOf("profile_skill"), nil, optionalOf(skill.Key), &summary, now)
	})
	if err != nil {
		return nil, err
	}
	return a.GetProfile(ctx, profileRef)
}

// RemoveSkillFromProfile detaches a skill from a profile bundle.
func (a *App) RemoveSkillFromProfile(ctx context.Context, profileRef string, skillRef string) (*ProfileDetail, error) {
	profileRef = strings.TrimSpace(profileRef)
	skillRef = strings.TrimSpace(skillRef)
	if profileRef == "" || skillRef == "" {
		return nil, fmt.Errorf("remove skill from profile: empty reference: %w", ErrInvalidInput)
	}

	err := a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}
		profile, err := tx.GetProfileByKeyOrSlug(ctx, profileRef)
		if err != nil {
			return fmt.Errorf("resolve profile %q: %w", profileRef, err)
		}
		skill, err := tx.GetSkillByKeyOrSlug(ctx, skillRef)
		if err != nil {
			return fmt.Errorf("resolve skill %q: %w", skillRef, err)
		}
		if err := tx.RemoveProfileSkill(ctx, profile.ID, skill.ID); err != nil {
			return err
		}
		summary := fmt.Sprintf("%s removed from %s", skill.Key, profile.Key)
		return insertActivity(ctx, tx, &profile.ID, actor, "unlink", optionalOf("profile_skill"), optionalOf(skill.Key), nil, &summary, now)
	})
	if err != nil {
		return nil, err
	}
	return a.GetProfile(ctx, profileRef)
}

// RenderProfileBundle renders a Markdown bundle ready to inject into an agent.
func (a *App) RenderProfileBundle(ctx context.Context, profileRef string) (string, error) {
	detail, err := a.GetProfile(ctx, profileRef)
	if err != nil {
		return "", fmt.Errorf("render profile bundle: %w", err)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# Profile: %s\n\n", detail.Item.Title)
	fmt.Fprintf(&b, "- Key: %s\n", detail.Item.Key)
	fmt.Fprintf(&b, "- Slug: %s\n", detail.Item.Slug)
	if detail.Item.Role != nil && strings.TrimSpace(*detail.Item.Role) != "" {
		fmt.Fprintf(&b, "- Role: %s\n", strings.TrimSpace(*detail.Item.Role))
	}
	b.WriteString("\n")

	if detail.Content != nil && strings.TrimSpace(detail.Content.Body) != "" {
		b.WriteString("## Profile Instructions\n\n")
		b.WriteString(strings.TrimSpace(detail.Content.Body))
		b.WriteString("\n")
	}

	for _, skill := range detail.Skills {
		fmt.Fprintf(&b, "\n## Skill: %s (%s)\n\n", skill.Title, skill.Slug)
		content, err := detailContent(ctx, a.store, skill.ID, nil)
		if err != nil {
			return "", fmt.Errorf("render profile bundle %q: load skill %q: %w", detail.Item.Key, skill.Key, err)
		}
		if content != nil && strings.TrimSpace(content.Body) != "" {
			b.WriteString(strings.TrimSpace(content.Body))
			b.WriteString("\n")
		} else {
			b.WriteString("_No content._\n")
		}
	}

	return b.String(), nil
}

// CreateMemory registers an active Memory record with an optional scope.
func (a *App) CreateMemory(ctx context.Context, input CreateMemoryInput) (*Detail[Memory], error) {
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return nil, fmt.Errorf("create memory: empty title: %w", ErrInvalidInput)
	}
	scope := strings.TrimSpace(input.Scope)
	if scope == "" {
		scope = "workspace"
	}

	var detail *Detail[Memory]
	err := a.store.Write(ctx, func(tx Transaction) error {
		now := timestamp()
		actor, err := a.ensureActor(ctx, tx, now)
		if err != nil {
			return err
		}
		if err := ensureUserHandle(ctx, tx, input.Assignee, now); err != nil {
			return err
		}
		project, err := resolveProjectRef(ctx, tx, input.ProjectRef)
		if err != nil {
			return err
		}

		object, err := a.insertObject(ctx, tx, objectDraft{
			Type:      TypeMemory,
			Title:     title,
			Status:    defaultStatus(TypeMemory),
			Namespace: input.Namespace,
			Release:   input.Release,
			Assignee:  input.Assignee,
			Metadata:  input.Metadata,
		}, actor, now)
		if err != nil {
			return err
		}

		memory := Memory{Object: *object, Scope: scope}
		if err := tx.InsertMemory(ctx, memory); err != nil {
			return fmt.Errorf("insert memory %q: %w", object.Key, err)
		}

		var content *Content
		if input.Body != nil {
			content, err = insertContent(ctx, tx, object.ID, 1, ContentMarkdown, *input.Body, actor, now)
			if err != nil {
				return err
			}
		}

		links := make([]Link, 0, 1)
		if project != nil {
			link, err := insertLink(ctx, tx, object.ID, project.ID, LinkLinksTo, now)
			if err != nil {
				return fmt.Errorf("link memory %q to project %q: %w", object.Key, project.Key, err)
			}
			links = append(links, *link)
		}

		if err := insertActivity(ctx, tx, &object.ID, actor, "create", nil, nil, nil, optionalOf(object.Key), now); err != nil {
			return err
		}

		detail = &Detail[Memory]{Item: memory, Content: content, Links: links}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return detail, nil
}

// GetMemory returns a Memory by key with its latest content and links.
func (a *App) GetMemory(ctx context.Context, key string) (*Detail[Memory], error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, fmt.Errorf("get memory: empty key: %w", ErrInvalidInput)
	}

	memory, err := a.store.GetMemoryByKey(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("get memory %q: %w", key, err)
	}
	content, links, err := a.objectDetail(ctx, memory.ID, nil)
	if err != nil {
		return nil, fmt.Errorf("get memory %q: %w", key, err)
	}
	return &Detail[Memory]{Item: *memory, Content: content, Links: links}, nil
}

// ListMemories lists memories ordered and paginated by the given filter.
func (a *App) ListMemories(ctx context.Context, filter ListFilter) (Page[Memory], error) {
	page, err := a.store.ListMemories(ctx, filter)
	if err != nil {
		return Page[Memory]{}, fmt.Errorf("list memories: %w", err)
	}
	return page, nil
}
