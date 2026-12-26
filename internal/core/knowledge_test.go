package core_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/wearemobi/shipyard/internal/core"
)

func TestKnowledgeCRUDAndLookup(t *testing.T) {
	ctx := context.Background()
	store := newStore(t)
	app := newApp(t, store, "alice")

	wiki, err := app.CreateWiki(ctx, core.CreateWikiInput{
		Slug:  "architecture",
		Title: "Architecture",
		Body:  ptr("# Architecture\n\nSystem overview."),
	})
	mustNoError(t, err, "create wiki")
	if wiki.Item.Key != "WIKI-001" || wiki.Item.Slug != "architecture" || wiki.Item.Status != "draft" {
		t.Fatalf("unexpected wiki: %+v", wiki.Item)
	}
	if wiki.Content == nil || !strings.Contains(wiki.Content.Body, "System overview") {
		t.Fatalf("unexpected wiki content: %+v", wiki.Content)
	}

	gotWikiByKey, err := app.GetWiki(ctx, "WIKI-001")
	mustNoError(t, err, "get wiki by key")
	gotWikiBySlug, err := app.GetWiki(ctx, "architecture")
	mustNoError(t, err, "get wiki by slug")
	if gotWikiByKey.Item.ID != gotWikiBySlug.Item.ID {
		t.Fatalf("wiki key/slug lookup mismatch: %s vs %s", gotWikiByKey.Item.ID, gotWikiBySlug.Item.ID)
	}

	wikis, err := app.ListWikis(ctx, core.ListFilter{})
	mustNoError(t, err, "list wikis")
	if wikis.Total != 1 || len(wikis.Items) != 1 || wikis.Items[0].Key != "WIKI-001" {
		t.Fatalf("unexpected wikis page: %+v", wikis)
	}

	skillA, err := app.CreateSkill(ctx, core.CreateSkillInput{Slug: "go-style", Title: "Go Style", Body: ptr("Use gofmt.")})
	mustNoError(t, err, "create skill A")
	skillB, err := app.CreateSkill(ctx, core.CreateSkillInput{Slug: "review", Title: "Review", Body: ptr("Check invariants.")})
	mustNoError(t, err, "create skill B")
	if skillA.Item.Key != "SKILL-001" || skillB.Item.Key != "SKILL-002" {
		t.Fatalf("unexpected skill keys: %s %s", skillA.Item.Key, skillB.Item.Key)
	}
	if _, err := app.GetSkill(ctx, "go-style"); err != nil {
		t.Fatalf("get skill by slug: %v", err)
	}
	skills, err := app.ListSkills(ctx, core.ListFilter{})
	mustNoError(t, err, "list skills")
	if skills.Total != 2 {
		t.Fatalf("skills total = %d, want 2", skills.Total)
	}

	profile, err := app.CreateProfile(ctx, core.CreateProfileInput{
		Slug:  "robin",
		Title: "Robin",
		Role:  ptr("architect"),
		Body:  ptr("Design before code."),
	})
	mustNoError(t, err, "create profile")
	if profile.Item.Key != "PROFILE-001" || profile.Item.Role == nil || *profile.Item.Role != "architect" {
		t.Fatalf("unexpected profile: %+v", profile.Item)
	}
	if _, err := app.GetProfile(ctx, "robin"); err != nil {
		t.Fatalf("get profile by slug: %v", err)
	}
	profiles, err := app.ListProfiles(ctx, core.ListFilter{})
	mustNoError(t, err, "list profiles")
	if profiles.Total != 1 || profiles.Items[0].Slug != "robin" {
		t.Fatalf("unexpected profiles: %+v", profiles)
	}

	memory, err := app.CreateMemory(ctx, core.CreateMemoryInput{
		Title: "Chose SQLite",
		Scope: "architecture",
		Body:  ptr("SQLite keeps the CLI local-first."),
	})
	mustNoError(t, err, "create memory")
	if memory.Item.Key != "MEMORY-001" || memory.Item.Scope != "architecture" || memory.Item.Status != "active" {
		t.Fatalf("unexpected memory: %+v", memory.Item)
	}
	gotMemory, err := app.GetMemory(ctx, "MEMORY-001")
	mustNoError(t, err, "get memory")
	if gotMemory.Item.ID != memory.Item.ID {
		t.Fatalf("memory mismatch: %s vs %s", gotMemory.Item.ID, memory.Item.ID)
	}
	memories, err := app.ListMemories(ctx, core.ListFilter{})
	mustNoError(t, err, "list memories")
	if memories.Total != 1 {
		t.Fatalf("memories total = %d, want 1", memories.Total)
	}

	// Duplicate slugs are rejected.
	_, err = app.CreateWiki(ctx, core.CreateWikiInput{Slug: "architecture", Title: "Dup"})
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("duplicate wiki slug error = %v, want ErrConflict", err)
	}
	_, err = app.CreateSkill(ctx, core.CreateSkillInput{Slug: "go-style", Title: "Dup"})
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("duplicate skill slug error = %v, want ErrConflict", err)
	}
	_, err = app.CreateProfile(ctx, core.CreateProfileInput{Slug: "robin", Title: "Dup"})
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("duplicate profile slug error = %v, want ErrConflict", err)
	}
}

func TestProfileSkillsAndRenderBundle(t *testing.T) {
	ctx := context.Background()
	store := newStore(t)
	app := newApp(t, store, "alice")

	profile, err := app.CreateProfile(ctx, core.CreateProfileInput{
		Slug:  "franky",
		Title: "Franky",
		Role:  ptr("builder"),
		Body:  ptr("Ship clean code."),
	})
	mustNoError(t, err, "create profile")

	skillA, err := app.CreateSkill(ctx, core.CreateSkillInput{Slug: "go", Title: "Go", Body: ptr("Use go test.")})
	mustNoError(t, err, "create skill A")
	_, err = app.CreateSkill(ctx, core.CreateSkillInput{Slug: "git", Title: "Git", Body: ptr("Use conventional commits.")})
	mustNoError(t, err, "create skill B")

	first, err := app.AddSkillToProfile(ctx, profile.Item.Key, skillA.Item.Key)
	mustNoError(t, err, "add skill A")
	if len(first.Skills) != 1 || first.Skills[0].Slug != "go" {
		t.Fatalf("after skill A: skills = %+v, want [go]", first.Skills)
	}

	updated, err := app.AddSkillToProfile(ctx, "franky", "git")
	mustNoError(t, err, "add skill B by slug")
	if len(updated.Skills) != 2 {
		t.Fatalf("skills len = %d, want 2", len(updated.Skills))
	}
	if updated.Skills[0].Slug != "go" || updated.Skills[1].Slug != "git" {
		t.Fatalf("skill order = [%s %s], want [go git]", updated.Skills[0].Slug, updated.Skills[1].Slug)
	}

	bundle, err := app.RenderProfileBundle(ctx, "PROFILE-001")
	mustNoError(t, err, "render bundle")
	for _, want := range []string{
		"# Profile: Franky",
		"- Slug: franky",
		"- Role: builder",
		"## Profile Instructions",
		"Ship clean code.",
		"## Skill: Go (go)",
		"Use go test.",
		"## Skill: Git (git)",
		"Use conventional commits.",
	} {
		if !strings.Contains(bundle, want) {
			t.Fatalf("bundle missing %q:\n%s", want, bundle)
		}
	}
	if strings.Index(bundle, "## Skill: Go (go)") > strings.Index(bundle, "## Skill: Git (git)") {
		t.Fatalf("bundle skill order is wrong:\n%s", bundle)
	}

	afterRemove, err := app.RemoveSkillFromProfile(ctx, "franky", "SKILL-001")
	mustNoError(t, err, "remove skill")
	if len(afterRemove.Skills) != 1 || afterRemove.Skills[0].Slug != "git" {
		t.Fatalf("skills after remove = %+v, want only git", afterRemove.Skills)
	}

	bundle2, err := app.RenderProfileBundle(ctx, "franky")
	mustNoError(t, err, "render bundle after remove")
	if strings.Contains(bundle2, "## Skill: Go (go)") {
		t.Fatalf("removed skill still present in bundle:\n%s", bundle2)
	}
	if !strings.Contains(bundle2, "## Skill: Git (git)") {
		t.Fatalf("remaining skill missing in bundle:\n%s", bundle2)
	}
}

func TestKnowledgeUpdateObjectReuse(t *testing.T) {
	ctx := context.Background()
	store := newStore(t)
	app := newApp(t, store, "alice")

	memory, err := app.CreateMemory(ctx, core.CreateMemoryInput{Title: "Decision", Scope: "workspace", Body: ptr("v1")})
	mustNoError(t, err, "create memory")

	updated, err := app.UpdateObject(ctx, core.UpdateObjectInput{
		Key:    memory.Item.Key,
		Title:  ptr("Decision Updated"),
		Status: ptr("superseded"),
		Body:   ptr("v2"),
	})
	mustNoError(t, err, "update memory via UpdateObject")
	if updated.Item.Title != "Decision Updated" || updated.Item.Status != "superseded" {
		t.Fatalf("unexpected updated object: %+v", updated.Item)
	}
	if updated.Content == nil || updated.Content.Version != 2 || updated.Content.Body != "v2" {
		t.Fatalf("unexpected updated content: %+v", updated.Content)
	}

	wiki, err := app.CreateWiki(ctx, core.CreateWikiInput{Slug: "runbook", Title: "Runbook", Body: ptr("v1")})
	mustNoError(t, err, "create wiki")
	_, err = app.UpdateObject(ctx, core.UpdateObjectInput{Key: wiki.Item.Key, Status: ptr("published"), Body: ptr("v2")})
	mustNoError(t, err, "update wiki via UpdateObject")

	skill, err := app.CreateSkill(ctx, core.CreateSkillInput{Slug: "s1", Title: "Skill", Body: ptr("v1")})
	mustNoError(t, err, "create skill")
	_, err = app.UpdateObject(ctx, core.UpdateObjectInput{Key: skill.Item.Key, Status: ptr("active"), Body: ptr("v2")})
	mustNoError(t, err, "update skill via UpdateObject")

	profile, err := app.CreateProfile(ctx, core.CreateProfileInput{Slug: "p1", Title: "Profile", Body: ptr("v1")})
	mustNoError(t, err, "create profile")
	_, err = app.UpdateObject(ctx, core.UpdateObjectInput{Key: profile.Item.Key, Status: ptr("active"), Body: ptr("v2")})
	mustNoError(t, err, "update profile via UpdateObject")
}
