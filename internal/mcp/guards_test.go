package mcp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// daily_append built its path as "Daily/" + date + ".md" from an unvalidated
// date and never consulted the system-path guard, so a date of
// "../.claude/CLAUDE" appended to .claude/CLAUDE.md and "../.axon/review-queue"
// forged review items.
func TestDailyAppendRejectsADateThatIsNotADate(t *testing.T) {
	ctx := context.Background()
	for _, date := range []string{
		"../.claude/CLAUDE",
		"../.axon/review-queue",
		"../01-Projects/plan",
		"2026-11-29/../../CLAUDE",
		"2026-13-45",
		"2026-02-30",
		"29-11-2026",
		"2026-11-29 ",
		"tomorrow",
	} {
		tools, v, _ := newTestTools(t, map[string]string{
			".claude/CLAUDE.md":     "original instructions\n",
			".axon/review-queue.md": "# queue\n",
			"01-Projects/plan.md":   "my plan\n",
		})
		if _, err := tools.DailyAppend(ctx, DailyAppendIn{Content: "- injected", Date: date}, "2026-11-29"); err == nil {
			t.Errorf("date %q was accepted", date)
		}
		for _, p := range []string{".claude/CLAUDE.md", ".axon/review-queue.md", "01-Projects/plan.md"} {
			raw, _ := os.ReadFile(filepath.Join(v.Root(), filepath.FromSlash(p)))
			if strings.Contains(string(raw), "injected") {
				t.Errorf("date %q wrote into %s", date, p)
			}
		}
		if _, err := os.Stat(filepath.Join(v.Root(), "CLAUDE.md")); err == nil {
			t.Errorf("date %q created a root CLAUDE.md", date)
		}
	}
}

func TestDailyAppendAcceptsARealDate(t *testing.T) {
	tools, _, _ := newTestTools(t, nil)
	out, err := tools.DailyAppend(context.Background(), DailyAppendIn{Content: "- ok", Date: "2026-02-28"}, "2026-11-29")
	if err != nil || out.Path != "Daily/2026-02-28.md" {
		t.Fatalf("out = %+v, err = %v", out, err)
	}
}

// The guard also has to hold in dry-run: a report-only agentic run must not
// be told "would append to .claude/CLAUDE.md".
func TestDailyAppendRejectsBadDateInDryRun(t *testing.T) {
	tools, _, _ := newTestTools(t, nil)
	tools.deps.DryRun = true
	if _, err := tools.DailyAppend(context.Background(), DailyAppendIn{Content: "x", Date: "../.claude/CLAUDE"}, "2026-11-29"); err == nil {
		t.Error("dry-run accepted a traversal date")
	}
}

// Paths the old guard let through: a spelling the filesystem folds onto a
// system directory, instruction files outside .claude/, hidden config files.
func TestToolsRefuseAgentPathsBeyondSystemDirs(t *testing.T) {
	ctx := context.Background()
	tools, v, _ := newTestTools(t, map[string]string{
		"note.md":            "hi\n",
		".obsidian/app.json": "{}",
	})
	writes := []string{
		".ob\u017fidian/plugins/x/main.js", // long s: APFS resolves this to .obsidian
		"CLAUDE.md",
		"claude.md",
		"01-Projects/CLAUDE.local.md",
		".mcp.json",
		".env",
	}
	for _, p := range writes {
		if _, err := tools.Write(ctx, WriteIn{Path: p, Body: "payload"}); err == nil {
			t.Errorf("vault_write %q must be refused", p)
		}
		if _, err := tools.Patch(ctx, PatchIn{Path: p, Marker: "summary", Content: "payload"}); err == nil {
			t.Errorf("vault_patch %q must be refused", p)
		}
		if _, err := tools.Move(ctx, MoveIn{From: "note.md", To: p}); err == nil {
			t.Errorf("vault_move to %q must be refused", p)
		}
	}
	entries, _ := os.ReadDir(filepath.Join(v.Root(), ".obsidian"))
	if len(entries) != 1 {
		t.Errorf(".obsidian gained entries: %v", entries)
	}
	if _, err := os.Stat(filepath.Join(v.Root(), "note.md")); err != nil {
		t.Errorf("note.md was moved despite the refusals: %v", err)
	}
}

// A symlink inside the vault that points at a system directory passes every
// name check; the guard has to look at where the path lands.
func TestToolsRefuseAPathThatResolvesIntoASystemDir(t *testing.T) {
	ctx := context.Background()
	tools, v, _ := newTestTools(t, map[string]string{".obsidian/app.json": "{}"})
	if err := os.Symlink(filepath.Join(v.Root(), ".obsidian"), filepath.Join(v.Root(), "config-alias")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := tools.Write(ctx, WriteIn{Path: "config-alias/plugins/x/main.js", Body: "payload"}); err == nil {
		t.Error("vault_write through a symlink into .obsidian must be refused")
	}
	if _, err := os.Stat(filepath.Join(v.Root(), ".obsidian", "plugins")); err == nil {
		t.Error("the write landed inside .obsidian")
	}
}

// action_complete takes a path too. The review queue is a file of checkboxes,
// so an unguarded action_complete could tick review items as done.
func TestActionCompleteRefusesSystemPaths(t *testing.T) {
	tools, _, _ := newTestTools(t, map[string]string{".axon/review-queue.md": "- [ ] pair [[a]] ↔ [[b]]\n"})
	_, err := tools.ActionComplete(context.Background(), ActionCompleteIn{Path: ".axon/review-queue.md", Hash: "deadbeef"})
	if err == nil || !strings.Contains(err.Error(), "system directory") {
		t.Errorf("err = %v, want a system-directory refusal", err)
	}
}
