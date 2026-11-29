package review

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jandro-es/axon/internal/vault"
)

const (
	secA = "Link suggestions (2026-08-19 00:11)"
	secB = "Link suggestions (2026-08-20 00:59)"
)

// batchVault is a vault whose queue has two link-suggestion sections that
// share an identical line, a section of another kind, and some notes missing.
func batchVault(t *testing.T) *vault.FS {
	t.Helper()
	v := vault.NewFS(t.TempDir())
	queue := "# Review queue\n" +
		"\n## " + secA + "\n" +
		"- [ ] [[notes/a]] ↔ [[notes/b]] (0.81)\n" +
		"- [ ] [[notes/c]] ↔ [[notes/d]] (0.79)\n" +
		"- [x] [[notes/e]] ↔ [[notes/f]] (0.77) — ✗ dismissed 2026-11-28\n" +
		"- [ ] [[notes/gone]] ↔ [[notes/b]] (0.75)\n" +
		"\n## " + secB + "\n" +
		"- [ ] [[notes/a]] ↔ [[notes/b]] (0.81)\n" + // same text as a line in secA
		"- [ ] [[notes/c]] ↔ [[notes/e]] (0.70)\n" +
		"\n## Link suggestions for [[notes/d]] (2026-08-21 09:00)\n" +
		"- [ ] link to [[notes/a]]\n" +
		"- [ ] link to [[notes/c]]\n" +
		"\n## Inbox triage (2026-08-21 12:30)\n" +
		"- [ ] triage [[notes/f]] → 02-Areas (tags: x)\n"
	if err := os.MkdirAll(filepath.Join(v.Root(), ".axon"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(v.Root(), ".axon", "review-queue.md"), []byte(queue), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"a", "b", "c", "d", "e", "f"} { // notes/gone is absent
		if _, err := v.Create("notes/"+n+".md", "---\ntitle: "+n+"\n---\nprose of "+n+"\n"); err != nil {
			t.Fatal(err)
		}
	}
	return v
}

func queueText(t *testing.T, v *vault.FS) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(v.Root(), ".axon", "review-queue.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func noteBody(t *testing.T, v *vault.FS, path string) string {
	t.Helper()
	n, err := v.Read(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	return n.Body
}

func pendingIn(t *testing.T, v *vault.FS, section string) int {
	t.Helper()
	n := 0
	for _, it := range mustLoad(t, v) {
		if it.Section == section && !it.Checked {
			n++
		}
	}
	return n
}

func TestAcceptSectionAppliesEveryPendingSuggestion(t *testing.T) {
	v := batchVault(t)
	res, err := AcceptSection(context.Background(), v, secA)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Accepted) != 2 {
		t.Fatalf("accepted %d, want 2 (a↔b and c↔d): %+v", len(res.Accepted), res)
	}
	if !strings.Contains(noteBody(t, v, "notes/a.md"), "- [[notes/b]]") || !strings.Contains(noteBody(t, v, "notes/c.md"), "- [[notes/d]]") {
		t.Errorf("links not applied to the notes")
	}
	for _, n := range []string{"a", "c"} {
		if !strings.Contains(noteBody(t, v, "notes/"+n+".md"), "prose of "+n) {
			t.Errorf("notes/%s lost its prose", n)
		}
	}
	q := queueText(t, v)
	if strings.Count(q, "✓ applied") != 2 {
		t.Errorf("queue should carry two applied marks:\n%s", q)
	}
	// The already-dismissed line is left exactly as it was.
	if !strings.Contains(q, "- [x] [[notes/e]] ↔ [[notes/f]] (0.77) — ✗ dismissed 2026-11-28\n") {
		t.Errorf("a resolved line was rewritten:\n%s", q)
	}
}

// One suggestion whose note has since been moved or deleted must not stop the
// rest: it stays pending and is reported.
func TestAcceptSectionKeepsGoingPastAFailure(t *testing.T) {
	v := batchVault(t)
	res, err := AcceptSection(context.Background(), v, secA)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Failed) != 1 || !strings.Contains(res.Failed[0].Line, "notes/gone") || res.Failed[0].Error == "" {
		t.Fatalf("failed = %+v, want the one suggestion whose note is gone, with its error", res.Failed)
	}
	// The reason is shown to the owner in a toast: say what is wrong in their
	// terms, without the vault's location on disk.
	if e := res.Failed[0].Error; !strings.Contains(e, "notes/gone") || !strings.Contains(e, "no longer exists") || strings.Contains(e, v.Root()) {
		t.Errorf("failure reason = %q, want a plain \"no longer exists\" naming the note, with no filesystem path", e)
	}
	if got := pendingIn(t, v, secA); got != 1 {
		t.Errorf("%d pending in the section afterwards, want 1 (the failed one stays for the owner)", got)
	}
	if !strings.Contains(queueText(t, v), "- [ ] [[notes/gone]] ↔ [[notes/b]] (0.75)\n") {
		t.Error("the failed suggestion's line was changed")
	}
}

// Two sections can hold the same line. Accepting one section must not resolve
// the other's copy.
func TestAcceptSectionTouchesOnlyItsOwnSection(t *testing.T) {
	v := batchVault(t)
	if _, err := AcceptSection(context.Background(), v, secB); err != nil {
		t.Fatal(err)
	}
	if got := pendingIn(t, v, secB); got != 0 {
		t.Errorf("%d still pending in the accepted section, want 0", got)
	}
	if got := pendingIn(t, v, secA); got != 3 {
		t.Errorf("%d pending in the other section, want its 3 untouched", got)
	}
	q := queueText(t, v)
	a := q[strings.Index(q, "## "+secA):strings.Index(q, "## "+secB)]
	if strings.Contains(a, "✓ applied") {
		t.Errorf("the other section's identical line was marked:\n%s", a)
	}
}

// "link to" suggestions under a per-note heading are batchable too.
func TestAcceptSectionHandlesPerNoteLinkSections(t *testing.T) {
	v := batchVault(t)
	res, err := AcceptSection(context.Background(), v, "Link suggestions for [[notes/d]] (2026-08-21 09:00)")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Accepted) != 2 {
		t.Fatalf("accepted %d, want 2", len(res.Accepted))
	}
	body := noteBody(t, v, "notes/d.md")
	if !strings.Contains(body, "- [[notes/a]]") || !strings.Contains(body, "- [[notes/c]]") {
		t.Errorf("both links should be in notes/d:\n%s", body)
	}
}

// Batch accept is for link suggestions. Moving notes, merging them or
// rewriting memory in bulk is not something one click should do.
func TestAcceptSectionRefusesOtherKinds(t *testing.T) {
	v := batchVault(t)
	before := queueText(t, v)
	_, err := AcceptSection(context.Background(), v, "Inbox triage (2026-08-21 12:30)")
	if err == nil || !strings.Contains(err.Error(), "no pending link suggestions") {
		t.Fatalf("err = %v, want a refusal: the section has no link suggestions", err)
	}
	if queueText(t, v) != before {
		t.Error("the queue changed despite the refusal")
	}
	if !v.Exists("notes/f.md") {
		t.Error("the triage item was applied")
	}
}

func TestAcceptSectionUnknownOrEmpty(t *testing.T) {
	v := batchVault(t)
	for _, sec := range []string{"", "No such section (2026-01-01)"} {
		if _, err := AcceptSection(context.Background(), v, sec); err == nil {
			t.Errorf("section %q: expected an error", sec)
		}
	}
	// A second accept of the same section has nothing left to do.
	if _, err := AcceptSection(context.Background(), v, secB); err != nil {
		t.Fatal(err)
	}
	if _, err := AcceptSection(context.Background(), v, secB); err == nil {
		t.Error("re-accepting a cleared section should report there is nothing to accept")
	}
}

// Accepting a batch is the same as accepting each item: the resolved lines
// must parse back as resolved items with stable IDs.
func TestAcceptSectionLinesStayParseable(t *testing.T) {
	v := batchVault(t)
	ids := map[string]bool{}
	for _, it := range mustLoad(t, v) {
		if it.Section == secB {
			ids[it.ID] = true
		}
	}
	if _, err := AcceptSection(context.Background(), v, secB); err != nil {
		t.Fatal(err)
	}
	for _, it := range mustLoad(t, v) {
		if it.Section != secB {
			continue
		}
		if !it.Checked || !ids[it.ID] {
			t.Errorf("item %+v: want checked with its original id", it)
		}
	}
}
