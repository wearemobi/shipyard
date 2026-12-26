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

func TestCLIProjectFiltersAndCreateLinks(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	code, stdout, stderr := runCLI(t, "init", "--user", "alice", "--json")
	_ = requireSuccess[initResult](t, code, stdout, stderr)

	code, stdout, stderr = runCLI(t, "project", "create", "p1", "--name", "P1", "--json")
	p1 := requireSuccess[core.Project](t, code, stdout, stderr)
	code, stdout, stderr = runCLI(t, "project", "create", "p2", "--name", "P2", "--json")
	p2 := requireSuccess[core.Project](t, code, stdout, stderr)

	linkedTo := func(links []core.Link, dstOID string) bool {
		for _, link := range links {
			if link.LinkType == core.LinkLinksTo && link.DstOID == dstOID {
				return true
			}
		}
		return false
	}

	code, stdout, stderr = runCLI(t, "wiki", "create", "w1", "--title", "W1", "--project", "p1", "--json")
	wiki1 := requireSuccess[core.Detail[core.Wiki]](t, code, stdout, stderr)
	if !linkedTo(wiki1.Links, p1.ID) {
		t.Fatalf("wiki create links = %+v, want link to p1", wiki1.Links)
	}
	code, stdout, stderr = runCLI(t, "wiki", "create", "w2", "--title", "W2", "--project", "p2", "--json")
	wiki2 := requireSuccess[core.Detail[core.Wiki]](t, code, stdout, stderr)
	if !linkedTo(wiki2.Links, p2.ID) {
		t.Fatalf("wiki2 create links = %+v, want link to p2", wiki2.Links)
	}

	code, stdout, stderr = runCLI(t, "skill", "create", "s1", "--title", "S1", "--project", "p1", "--json")
	skill1 := requireSuccess[core.Detail[core.Skill]](t, code, stdout, stderr)
	if !linkedTo(skill1.Links, p1.ID) {
		t.Fatalf("skill create links = %+v, want link to p1", skill1.Links)
	}
	code, stdout, stderr = runCLI(t, "skill", "create", "s2", "--title", "S2", "--project", "p2", "--json")
	_ = requireSuccess[core.Detail[core.Skill]](t, code, stdout, stderr)

	code, stdout, stderr = runCLI(t, "profile", "create", "pr1", "--title", "PR1", "--project", "p1", "--json")
	profile1 := requireSuccess[core.ProfileDetail](t, code, stdout, stderr)
	if !linkedTo(profile1.Links, p1.ID) {
		t.Fatalf("profile create links = %+v, want link to p1", profile1.Links)
	}
	code, stdout, stderr = runCLI(t, "profile", "create", "pr2", "--title", "PR2", "--project", "p2", "--json")
	_ = requireSuccess[core.ProfileDetail](t, code, stdout, stderr)

	code, stdout, stderr = runCLI(t, "memory", "create", "--title", "M1", "--scope", "team", "--project", "p1", "--json")
	memory1 := requireSuccess[core.Detail[core.Memory]](t, code, stdout, stderr)
	if !linkedTo(memory1.Links, p1.ID) {
		t.Fatalf("memory create links = %+v, want link to p1", memory1.Links)
	}
	code, stdout, stderr = runCLI(t, "memory", "create", "--title", "M2", "--scope", "workspace", "--project", "p2", "--json")
	_ = requireSuccess[core.Detail[core.Memory]](t, code, stdout, stderr)

	for _, tc := range []struct {
		command string
		p1Key   string
		p2Key   string
	}{
		{"wiki", "WIKI-001", "WIKI-002"},
		{"skill", "SKILL-001", "SKILL-002"},
		{"profile", "PROFILE-001", "PROFILE-002"},
		{"memory", "MEMORY-001", "MEMORY-002"},
	} {
		code, stdout, stderr = runCLI(t, tc.command, "list", "--project", "p1", "--json")
		page := requireSuccess[core.Page[core.Object]](t, code, stdout, stderr)
		if page.Total != 1 || len(page.Items) != 1 || page.Items[0].Key != tc.p1Key {
			t.Fatalf("%s list --project p1 = %+v, want %s", tc.command, page, tc.p1Key)
		}

		code, stdout, stderr = runCLI(t, tc.command, "list", "--project", "p2", "--json")
		page = requireSuccess[core.Page[core.Object]](t, code, stdout, stderr)
		if page.Total != 1 || len(page.Items) != 1 || page.Items[0].Key != tc.p2Key {
			t.Fatalf("%s list --project p2 = %+v, want %s", tc.command, page, tc.p2Key)
		}
	}

	code, stdout, stderr = runCLI(t, "memory", "list", "--project", "p1", "--scope", "team", "--json")
	scoped := requireSuccess[core.Page[core.Object]](t, code, stdout, stderr)
	if scoped.Total != 1 || scoped.Items[0].Key != "MEMORY-001" {
		t.Fatalf("memory list --scope team = %+v, want MEMORY-001", scoped)
	}
	code, stdout, stderr = runCLI(t, "memory", "list", "--project", "p1", "--scope", "workspace", "--json")
	scoped = requireSuccess[core.Page[core.Object]](t, code, stdout, stderr)
	if scoped.Total != 0 {
		t.Fatalf("memory list --scope workspace total = %d, want 0", scoped.Total)
	}

	code, stdout, _ = runCLI(t, "wiki", "create", "w3", "--title", "W3", "--project", "missing", "--json")
	if code != 3 {
		t.Fatalf("wiki create with missing project exit = %d, want 3", code)
	}
	if resp := decodeResponse[struct{}](t, stdout); resp.Error == nil || resp.Error.Code != "NOT_FOUND" {
		t.Fatalf("wiki create with missing project error = %+v, want NOT_FOUND", resp.Error)
	}
	code, stdout, stderr = runCLI(t, "wiki", "list", "--json")
	wikis := requireSuccess[core.Page[core.Object]](t, code, stdout, stderr)
	if wikis.Total != 2 {
		t.Fatalf("wiki total after failed create = %d, want 2", wikis.Total)
	}
}
