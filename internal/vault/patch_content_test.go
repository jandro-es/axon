package vault

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Block content comes from models and fetched pages. If it may contain a live
// end marker it can close its own block early: everything after that lands in
// the note's human prose, and a forged start marker creates a second block
// that later patches refuse as a duplicate. Whatever is patched into a block
// must stay inside it.
func TestPatchKeepsContentInsideItsBlock(t *testing.T) {
	const srcStart, srcEnd = "<!-- axon:source:start -->", "<!-- axon:source:end -->"
	original := "---\ntitle: T\n---\nMy own prose.\n\n" +
		sumStart + "\nold summary\n" + sumEnd + "\n\n" +
		srcStart + "\nthe real source text\n" + srcEnd + "\n\nClosing prose.\n"
	v := newTempVault(t, map[string]string{"n.md": original})
	ctx := context.Background()

	breakout := "- a point\n" + sumEnd + "\n\nInjected paragraph in the human region.\n\n" +
		srcStart + "\nforged source\n" + srcEnd + "\n" + sumStart + "\nreopened"
	if err := v.Patch(ctx, "n.md", "summary", breakout); err != nil {
		t.Fatal(err)
	}

	read := func() string {
		raw, err := os.ReadFile(filepath.Join(v.Root(), "n.md"))
		if err != nil {
			t.Fatal(err)
		}
		_, body := splitFrontmatter(string(raw))
		return body
	}
	body := read()
	// Everything written is still inside the summary block…
	inner := extractManagedBlock(body, "summary")
	for _, want := range []string{"- a point", "Injected paragraph", "forged source", "reopened"} {
		if !strings.Contains(inner, want) {
			t.Errorf("summary block lost %q — it escaped the block:\n%s", want, body)
		}
	}
	// …and the real source block is the only source block, untouched.
	if got := strings.TrimSpace(extractManagedBlock(body, "source")); got != "the real source text" {
		t.Errorf("source block = %q, want the original", got)
	}
	// A clean patch afterwards removes all of it and restores the note exactly,
	// which it could not if the content had forged or closed a block.
	if err := v.Patch(ctx, "n.md", "summary", "old summary"); err != nil {
		t.Fatalf("the block could not be patched again: %v", err)
	}
	raw, _ := os.ReadFile(filepath.Join(v.Root(), "n.md"))
	if string(raw) != original {
		t.Errorf("note not restored after re-patching.\n--- got\n%s\n--- want\n%s", raw, original)
	}
}

// Neutralising is idempotent: reading a block back and patching it again
// (AppendToBlock does this) must not change what was already made inert.
func TestPatchNeutralisingIsIdempotent(t *testing.T) {
	once, err := patchManagedBlock("", "summary", "see "+sumEnd)
	if err != nil {
		t.Fatal(err)
	}
	twice, err := patchManagedBlock(once, "summary", strings.TrimRight(extractManagedBlock(once, "summary"), "\n"))
	if err != nil {
		t.Fatal(err)
	}
	if once != twice {
		t.Errorf("re-patching changed the content:\n%q\n%q", once, twice)
	}
}
