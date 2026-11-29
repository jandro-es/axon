package vault

import (
	"os"
	"path/filepath"
	"testing"
)

// IsSystemPath lower-cased each segment and looked it up, which is not how a
// case-insensitive filesystem compares names: APFS resolves ".ob\u017fidian" (long
// s, U+017F) to ".obsidian", and strings.ToLower leaves \u017f alone.
func TestIsSystemPathFoldsLikeTheFilesystem(t *testing.T) {
	tests := []struct {
		name string
		path string
		want bool
	}{
		{"long s folds to s", ".ob\u017fidian/plugins/x/main.js", true},
		{"long s in .trash", ".tra\u017fh/old.md", true},
		{"mixed case", ".ObSiDiAn/app.json", true},
		// Not aliases on APFS, but they are on HFS+ (ignorable code points) and
		// on NTFS/SMB shares (trailing dots and spaces) where vaults also live.
		{"zero-width joiner", ".cla\u200dude/CLAUDE.md", true},
		{"zero-width space", ".g\u200bit/config", true},
		{"fullwidth letters", ".\uff43\uff4c\uff41\uff55\uff44\uff45/x.md", true},
		{"trailing dot", ".claude./settings.json", true},
		{"trailing space", ".axon /review-queue.md", true},
		{"a look-alike that is a different name", ".obsidian-notes/x.md", false},
		{"no dot", "obsidian/x.md", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsSystemPath(tt.path); got != tt.want {
				t.Errorf("IsSystemPath(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

// System directories are not the only places an agent must not write. A new
// CLAUDE.md is loaded as instructions by the next session; a hidden file such
// as .mcp.json configures what that session can run.
func TestAgentPathReason(t *testing.T) {
	refused := []string{
		".claude/CLAUDE.md",
		"CLAUDE.md",
		"claude.md", // the same file on a case-insensitive volume
		"CLAUDE.local.md",
		"01-Projects/alpha/CLAUDE.md",
		"\u200bCLAUDE.md",
		".mcp.json",
		".env",
		"01-Projects/.hidden/note.md",
		"Daily/../.axon/review-queue.md",
	}
	for _, p := range refused {
		if AgentPathReason(p) == "" {
			t.Errorf("AgentPathReason(%q) allowed it, want a refusal", p)
		}
	}
	allowed := []string{
		"01-Projects/x.md",
		"Daily/2026-11-29.md",
		"03-Resources/claude-code-notes.md",
		"CLAUDE-plan.md",
		"notes/about CLAUDE.md files.md",
		"a.b/c.md",
	}
	for _, p := range allowed {
		if r := AgentPathReason(p); r != "" {
			t.Errorf("AgentPathReason(%q) = %q, want it allowed", p, r)
		}
	}
}

// Name rules cannot predict every way a filesystem aliases a directory. A
// symlink inside the vault that points at .obsidian passes every lexical check
// and the vault's own containment check (it stays inside the vault).
func TestFSAgentPathReasonChecksWhereThePathResolves(t *testing.T) {
	v := newTempVault(t, map[string]string{
		".obsidian/app.json": "{}",
		"notes/real.md":      "hi\n",
	})
	if err := os.Symlink(filepath.Join(v.Root(), ".obsidian"), filepath.Join(v.Root(), "config-alias")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	for _, p := range []string{"config-alias/plugins/x/main.js", "config-alias/app.json", "config-alias"} {
		if v.AgentPathReason(p) == "" {
			t.Errorf("%q resolves into .obsidian but was allowed", p)
		}
	}
	for _, p := range []string{"notes/real.md", "notes/new.md", "brand-new-folder/x.md"} {
		if r := v.AgentPathReason(p); r != "" {
			t.Errorf("%q refused: %s", p, r)
		}
	}
	// The lexical rules still apply through the FS-aware check.
	if v.AgentPathReason("CLAUDE.md") == "" {
		t.Error("FS-aware check dropped the lexical rules")
	}
}
