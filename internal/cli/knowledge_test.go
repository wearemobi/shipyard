package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wearemobi/shipyard/internal/core"
)

func TestCLIKnowledgeFlow(t *testing.T) {
	initWorkspace(t)

	// Wiki: create (human), show --md, show --json, list, update.
	code, stdout, stderr := runCLI(t, "wiki", "create", "arch", "--title", "Architecture", "--body", "# Arch\n\nv1")
	if code != 0 {
		t.Fatalf("wiki create exit %d stderr=%s stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "KEY:") || !strings.Contains(stdout, "WIKI-001") {
		t.Fatalf("expected human wiki output, got %q", stdout)
	}

	code, stdout, stderr = runCLI(t, "wiki", "show", "WIKI-001", "--md")
	if code != 0 {
		t.Fatalf("wiki show --md exit %d stderr=%s", code, stderr)
	}
	if want := "# WIKI-001: Architecture\n\n# Arch\n\nv1\n"; stdout != want {
		t.Fatalf("unexpected wiki markdown %q", stdout)
	}

	code, stdout, stderr = runCLI(t, "wiki", "show", "arch", "--json")
	wiki := requireSuccess[core.Detail[core.Wiki]](t, code, stdout, stderr)
	if wiki.Item.Key != "WIKI-001" || wiki.Item.Slug != "arch" {
		t.Fatalf("unexpected wiki show json: %+v", wiki.Item)
	}

	code, stdout, stderr = runCLI(t, "wiki", "list", "--json")
	wikis := requireSuccess[core.Page[core.Wiki]](t, code, stdout, stderr)
	if len(wikis.Items) != 1 || wikis.Items[0].Slug != "arch" {
		t.Fatalf("unexpected wiki list: %+v", wikis.Items)
	}

	code, stdout, stderr = runCLI(t, "wiki", "update", "arch", "--title", "Architecture v2", "--body", "v2", "--json")
	updatedWiki := requireSuccess[core.Detail[core.Wiki]](t, code, stdout, stderr)
	if updatedWiki.Item.Title != "Architecture v2" || updatedWiki.Item.Version != 2 {
		t.Fatalf("unexpected updated wiki: %+v", updatedWiki.Item)
	}

	// Skill: create from --body-file (SKILL.md style), list, show.
	skillPath := filepath.Join(t.TempDir(), "SKILL.md")
	if err := os.WriteFile(skillPath, []byte("# Skill\n\nDo the thing.\n"), 0o600); err != nil {
		t.Fatalf("write skill file: %v", err)
	}
	code, stdout, stderr = runCLI(t, "skill", "create", "builder", "--title", "Builder", "--body-file", skillPath, "--json")
	skill := requireSuccess[core.Detail[core.Skill]](t, code, stdout, stderr)
	if skill.Item.Key != "SKILL-001" || skill.Content == nil || !strings.Contains(skill.Content.Body, "Do the thing.") {
		t.Fatalf("unexpected skill create: %+v content=%+v", skill.Item, skill.Content)
	}

	code, stdout, stderr = runCLI(t, "skill", "list", "--json")
	skills := requireSuccess[core.Page[core.Skill]](t, code, stdout, stderr)
	if len(skills.Items) != 1 || skills.Items[0].Key != "SKILL-001" {
		t.Fatalf("unexpected skill list: %+v", skills.Items)
	}

	code, stdout, stderr = runCLI(t, "skill", "show", "builder", "--md")
	if code != 0 || !strings.Contains(stdout, "# SKILL-001: Builder") {
		t.Fatalf("skill show --md failed: code=%d stdout=%q stderr=%s", code, stdout, stderr)
	}

	// Profile: create, add-skill, remove-skill, show --bundle, show --json.
	code, stdout, stderr = runCLI(t, "profile", "create", "shipwright", "--title", "Shipwright", "--role", "builder", "--body", "Follow the spec.", "--json")
	profile := requireSuccess[core.ProfileDetail](t, code, stdout, stderr)
	if profile.Item.Key != "PROFILE-001" || profile.Item.Role == nil || *profile.Item.Role != "builder" {
		t.Fatalf("unexpected profile create: %+v", profile.Item)
	}

	code, stdout, stderr = runCLI(t, "profile", "add-skill", "shipwright", "builder", "--json")
	withSkill := requireSuccess[core.ProfileDetail](t, code, stdout, stderr)
	if len(withSkill.Skills) != 1 || withSkill.Skills[0].Key != "SKILL-001" {
		t.Fatalf("expected attached skill, got %+v", withSkill.Skills)
	}

	code, stdout, stderr = runCLI(t, "profile", "show", "shipwright", "--bundle")
	if code != 0 {
		t.Fatalf("profile show --bundle exit %d stderr=%s", code, stderr)
	}
	if !strings.Contains(stdout, "# Profile: Shipwright") || !strings.Contains(stdout, "## Skill: Builder (builder)") || !strings.Contains(stdout, "Do the thing.") {
		t.Fatalf("unexpected profile bundle output: %q", stdout)
	}

	code, stdout, stderr = runCLI(t, "profile", "remove-skill", "PROFILE-001", "SKILL-001", "--json")
	withoutSkill := requireSuccess[core.ProfileDetail](t, code, stdout, stderr)
	if len(withoutSkill.Skills) != 0 {
		t.Fatalf("expected no skills after remove, got %+v", withoutSkill.Skills)
	}

	// Memory: create, list, show --md/--json, update.
	code, stdout, stderr = runCLI(t, "memory", "create", "--title", "Decision", "--scope", "workspace", "--body", "Use SQLite.", "--json")
	memory := requireSuccess[core.Detail[core.Memory]](t, code, stdout, stderr)
	if memory.Item.Key != "MEMORY-001" || memory.Item.Scope != "workspace" {
		t.Fatalf("unexpected memory create: %+v", memory.Item)
	}

	code, stdout, stderr = runCLI(t, "memory", "list", "--scope", "workspace", "--json")
	memories := requireSuccess[core.Page[core.Memory]](t, code, stdout, stderr)
	if len(memories.Items) != 1 || memories.Items[0].Key != "MEMORY-001" {
		t.Fatalf("unexpected memory list: %+v", memories.Items)
	}

	code, stdout, stderr = runCLI(t, "memory", "show", "MEMORY-001", "--md")
	if code != 0 || !strings.Contains(stdout, "# MEMORY-001: Decision") || !strings.Contains(stdout, "Use SQLite.") {
		t.Fatalf("memory show --md failed: code=%d stdout=%q stderr=%s", code, stdout, stderr)
	}

	code, stdout, stderr = runCLI(t, "memory", "update", "MEMORY-001", "--title", "Decision 2", "--scope", "repo", "--body", "Use SQLite FTS.", "--json")
	updatedMemory := requireSuccess[core.Detail[core.Memory]](t, code, stdout, stderr)
	if updatedMemory.Item.Title != "Decision 2" || updatedMemory.Item.Scope != "repo" || updatedMemory.Item.Version != 2 {
		t.Fatalf("unexpected memory update: %+v", updatedMemory.Item)
	}
}

func TestCLIKnowledgeDeterministicErrors(t *testing.T) {
	initWorkspace(t)

	// INVALID_INPUT
	code, stdout, _ := runCLI(t, "wiki", "create", "bad", "--json")
	if code != 2 {
		t.Fatalf("expected INVALID_INPUT exit 2, got %d stdout=%s", code, stdout)
	}
	resp := decodeResponse[struct{}](t, stdout)
	if resp.Error == nil || resp.Error.Code != "INVALID_INPUT" {
		t.Fatalf("expected INVALID_INPUT, got %+v", resp.Error)
	}

	// NOT_FOUND
	code, stdout, _ = runCLI(t, "skill", "show", "missing", "--json")
	if code != 3 {
		t.Fatalf("expected NOT_FOUND exit 3, got %d stdout=%s", code, stdout)
	}
	resp = decodeResponse[struct{}](t, stdout)
	if resp.Error == nil || resp.Error.Code != "NOT_FOUND" {
		t.Fatalf("expected NOT_FOUND, got %+v", resp.Error)
	}

	// CONFLICT (duplicate slug)
	code, _, _ = runCLI(t, "profile", "create", "dup", "--title", "Dup")
	if code != 0 {
		t.Fatalf("expected first profile create success, got %d", code)
	}
	code, stdout, _ = runCLI(t, "profile", "create", "dup", "--title", "Dup 2", "--json")
	if code != 4 {
		t.Fatalf("expected CONFLICT exit 4, got %d stdout=%s", code, stdout)
	}
	resp = decodeResponse[struct{}](t, stdout)
	if resp.Error == nil || resp.Error.Code != "CONFLICT" {
		t.Fatalf("expected CONFLICT, got %+v", resp.Error)
	}
}
