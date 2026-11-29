package vault

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	sumStart = "<!-- axon:summary:start -->"
	sumEnd   = "<!-- axon:summary:end -->"
)

// The bug: Patch took the FIRST literal occurrence of the start marker,
// including one a human had written in prose, and replaced everything from
// there to the real block's end marker. The prose in between was deleted and
// no error was returned.
func TestPatchManagedBlockIgnoresMarkersMentionedInProse(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"inline in a sentence",
			"AXON writes between `" + sumStart + "` markers.\n\nMy own notes on this.\n\n" +
				sumStart + "\nold\n" + sumEnd + "\n\nAfter the block.\n"},
		{"sentence with both markers",
			"The block runs from " + sumStart + " to " + sumEnd + ", roughly.\n\nMy own notes.\n\n" +
				sumStart + "\nold\n" + sumEnd + "\n\nAfter the block.\n"},
		{"own-line markers inside a backtick fence",
			"How a block looks:\n\n```markdown\n" + sumStart + "\nexample\n" + sumEnd + "\n```\n\nMy own notes.\n\n" +
				sumStart + "\nold\n" + sumEnd + "\n\nAfter the block.\n"},
		{"own-line markers inside a tilde fence",
			"~~~\n" + sumStart + "\nexample\n" + sumEnd + "\n~~~\n\nMy own notes.\n\n" +
				sumStart + "\nold\n" + sumEnd + "\n\nAfter the block.\n"},
		{"a backtick fence does not close a tilde fence",
			"~~~\n```\n" + sumStart + "\nexample\n" + sumEnd + "\n```\n~~~\n\nMy own notes.\n\n" +
				sumStart + "\nold\n" + sumEnd + "\n\nAfter the block.\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := patchManagedBlock(tc.body, "summary", "NEW")
			if err != nil {
				t.Fatal(err)
			}
			want := strings.Replace(tc.body, sumStart+"\nold\n"+sumEnd, sumStart+"\nNEW\n"+sumEnd, 1)
			if got != want {
				t.Errorf("only the real block may change.\n--- got\n%s\n--- want\n%s", got, want)
			}
		})
	}
}

// A note that only TALKS about the marker has no block yet: one is appended,
// and the prose is left alone.
func TestPatchManagedBlockAppendsWhenOnlyMentioned(t *testing.T) {
	body := "Remember: `" + sumStart + "` opens the summary.\n"
	got, err := patchManagedBlock(body, "summary", "NEW")
	if err != nil {
		t.Fatal(err)
	}
	if want := body + sumStart + "\nNEW\n" + sumEnd + "\n"; got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// Two real blocks with the same name: there is no right one to replace, so
// refuse rather than guess.
func TestPatchManagedBlockRefusesDuplicateStartMarkers(t *testing.T) {
	body := "intro\n" + sumStart + "\none\n" + sumEnd + "\n\nmiddle prose\n\n" + sumStart + "\ntwo\n" + sumEnd + "\n"
	if _, err := patchManagedBlock(body, "summary", "NEW"); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("err = %v, want a duplicate-marker refusal", err)
	}
}

func TestFSPatchLeavesTheFileAloneOnDuplicateMarkers(t *testing.T) {
	content := "---\ntitle: T\n---\n" + sumStart + "\none\n" + sumEnd + "\nprose\n" + sumStart + "\ntwo\n" + sumEnd + "\n"
	v := newTempVault(t, map[string]string{"n.md": content})
	if err := v.Patch(context.Background(), "n.md", "summary", "NEW"); err == nil {
		t.Fatal("expected a refusal")
	}
	raw, _ := os.ReadFile(filepath.Join(v.Root(), "n.md"))
	if string(raw) != content {
		t.Errorf("file changed despite the refusal:\n%s", raw)
	}
}

func TestPatchManagedBlockStillRejectsUnterminated(t *testing.T) {
	// The end marker here is only mentioned inline, so the block never closes.
	body := sumStart + "\ncontent, and a mention of " + sumEnd + " inline\n"
	if _, err := patchManagedBlock(body, "summary", "NEW"); err == nil || !strings.Contains(err.Error(), "unterminated") {
		t.Fatalf("err = %v, want unterminated", err)
	}
}

// What AXON wrote into a block is data. A summary holding an unbalanced code
// fence must not hide the block's own end marker, or the block could never be
// patched again.
func TestPatchManagedBlockEndsDespiteFenceInsideTheBlock(t *testing.T) {
	body := "prose\n" + sumStart + "\nsummary with a stray fence:\n```\nunclosed\n" + sumEnd + "\ntail\n"
	got, err := patchManagedBlock(body, "summary", "NEW")
	if err != nil {
		t.Fatal(err)
	}
	if want := "prose\n" + sumStart + "\nNEW\n" + sumEnd + "\ntail\n"; got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}

func TestPatchManagedBlockHandlesCRLFAndIndentation(t *testing.T) {
	body := "prose\r\n  " + sumStart + "\r\nold\r\n  " + sumEnd + "\r\ntail\r\n"
	got, err := patchManagedBlock(body, "summary", "NEW")
	if err != nil {
		t.Fatal(err)
	}
	if want := "prose\r\n  " + sumStart + "\nNEW\n" + sumEnd + "\r\ntail\r\n"; got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}

// AppendToBlock and Merge read a block before patching it. If the reader and
// the writer disagree about where the block is, prose quoted from elsewhere is
// copied into the real block.
func TestExtractManagedBlockUsesTheSameBlockAsPatch(t *testing.T) {
	body := "Docs: `" + sumStart + "` then text then `" + sumEnd + "`.\n\n" + sumStart + "\nreal content\n" + sumEnd + "\n"
	if got := strings.TrimSpace(extractManagedBlock(body, "summary")); got != "real content" {
		t.Errorf("extracted %q, want the real block's content", got)
	}
	if got := extractManagedBlock("only a mention of `"+sumStart+"` and `"+sumEnd+"`\n", "summary"); got != "" {
		t.Errorf("extracted %q from a note with no real block", got)
	}
}

func TestAppendToBlockKeepsProseThatMentionsTheMarker(t *testing.T) {
	prose := "Tasks go between `<!-- axon:tasks:start -->` and `<!-- axon:tasks:end -->`.\n\nMy plan for the week.\n\n"
	v := newTempVault(t, map[string]string{
		"p.md": prose + "<!-- axon:tasks:start -->\n- [ ] first\n<!-- axon:tasks:end -->\n",
	})
	if err := v.AppendToBlock(context.Background(), "p.md", "tasks", "- [ ] second"); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(v.Root(), "p.md"))
	want := prose + "<!-- axon:tasks:start -->\n- [ ] first\n- [ ] second\n<!-- axon:tasks:end -->\n"
	if string(raw) != want {
		t.Errorf("got\n%s\nwant\n%s", raw, want)
	}
}
