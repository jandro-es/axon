// Package review parses AXON's review queue (.axon/review-queue.md) into
// typed items and resolves them through the vault's wikilink-safe ops
// (ADR-020): accepted links land in axon:links managed blocks, accepted
// triage proposals perform the wikilink-safe move, and the queue line flips
// via the .axon/-guarded RewriteSystemFile. Prose is never touched.
package review

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/jandro-es/axon/internal/identity"
	"github.com/jandro-es/axon/internal/vault"
)

const (
	queuePath = ".axon/review-queue.md"
	// archivePath receives resolved lines older than archiveAfterDays when a
	// resolution rewrites the queue (FR-103). Append-only, human-prunable,
	// parsed by nothing.
	archivePath      = ".axon/review-queue-archive.md"
	archiveAfterDays = 7
)

// Item is one review-queue entry.
type Item struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"` // link | pair | triage | resurface | contradicts | merge | reconcile | stalled | action | recipe | fix | info
	Section string   `json:"section"`
	Line    string   `json:"line"`
	Checked bool     `json:"checked"`
	Note    string   `json:"note,omitempty"`   // the note an accept writes to / moves
	Target  string   `json:"target,omitempty"` // the note an accept links to
	Folder  string   `json:"folder,omitempty"` // triage destination
	Tags    []string `json:"tags,omitempty"`
}

var (
	sectionRe     = regexp.MustCompile(`^## (.+)$`)
	sectionForRe  = regexp.MustCompile(`^## Link suggestions for \[\[([^\]]+)\]\]`)
	lineRe        = regexp.MustCompile(`^- \[([ x])\] (.*)$`)
	linkToRe      = regexp.MustCompile(`^link to \[\[([^\]]+)\]\]`)
	pairRe        = regexp.MustCompile(`^\[\[([^\]]+)\]\] ↔ \[\[([^\]]+)\]\]`)
	triageRe      = regexp.MustCompile(`^triage \[\[([^\]]+)\]\] → (\S+) \(tags: ([^)]*)\)`)
	resurfaceRe   = regexp.MustCompile(`^resurface \[\[([^\]]+)\]\] — related to recent \[\[([^\]]+)\]\]`)
	contradictsRe = regexp.MustCompile(`^contradicts \[\[([^\]]+)\]\] ⚡ \[\[([^\]]+)\]\]`)
	mergeRe       = regexp.MustCompile(`^merge \[\[([^\]]+)\]\] \+ \[\[([^\]]+)\]\]`)
	reconcileRe   = regexp.MustCompile(`^reconcile: "(.+)" supersedes "(.+)"$`)
	stalledRe     = regexp.MustCompile(`^stalled action "(.+)" in \[\[([^\]]+)\]\] \(\d+d\)`)
	actionRe      = regexp.MustCompile(`^action "(.+)" from \[\[([^\]]+)\]\]`)
	recipeRe      = regexp.MustCompile(`^recipe "(.+)" \(from ([a-z0-9-]+)\)`)
	fixRe         = regexp.MustCompile("^fix ([a-z0-9-]+) — \"(.+)\" → `(.+)`$")
)

// Load parses the queue file. A missing file is an empty queue.
func Load(ctx context.Context, v *vault.FS) ([]Item, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(v.Root(), filepath.FromSlash(queuePath)))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read review queue: %w", err)
	}

	var items []Item
	section, sectionNote := "", ""
	for _, raw := range strings.Split(string(data), "\n") {
		if m := sectionRe.FindStringSubmatch(raw); m != nil {
			section = m[1]
			sectionNote = ""
			if fm := sectionForRe.FindStringSubmatch(raw); fm != nil {
				sectionNote = fm[1]
			}
			continue
		}
		m := lineRe.FindStringSubmatch(raw)
		if m == nil {
			continue
		}
		it := Item{
			Section: section,
			Line:    raw,
			Checked: m[1] == "x",
			Kind:    "info",
		}
		body := m[2]
		switch {
		case linkToRe.MatchString(body):
			lm := linkToRe.FindStringSubmatch(body)
			if sectionNote != "" {
				it.Kind, it.Note, it.Target = "link", sectionNote, lm[1]
			}
		case pairRe.MatchString(body):
			pm := pairRe.FindStringSubmatch(body)
			it.Kind, it.Note, it.Target = "pair", pm[1], pm[2]
		case triageRe.MatchString(body):
			tm := triageRe.FindStringSubmatch(body)
			it.Kind, it.Note, it.Folder = "triage", tm[1], tm[2]
			for _, tag := range strings.Split(tm[3], ",") {
				if tag = strings.TrimSpace(tag); tag != "" {
					it.Tags = append(it.Tags, tag)
				}
			}
		case resurfaceRe.MatchString(body):
			rm := resurfaceRe.FindStringSubmatch(body)
			it.Kind, it.Target, it.Note = "resurface", rm[1], rm[2]
		case contradictsRe.MatchString(body):
			cm := contradictsRe.FindStringSubmatch(body)
			it.Kind, it.Note, it.Target = "contradicts", cm[1], cm[2]
		case mergeRe.MatchString(body):
			mm := mergeRe.FindStringSubmatch(body)
			it.Kind, it.Note, it.Target = "merge", mm[1], mm[2]
		case reconcileRe.MatchString(body):
			rm := reconcileRe.FindStringSubmatch(body)
			it.Kind, it.Note, it.Target = "reconcile", rm[1], rm[2]
		case stalledRe.MatchString(body):
			sm := stalledRe.FindStringSubmatch(body)
			it.Kind, it.Target, it.Note = "stalled", sm[1], sm[2] // Target=text, Note=note path
		case actionRe.MatchString(body):
			am := actionRe.FindStringSubmatch(body)
			it.Kind, it.Target, it.Note = "action", am[1], am[2] // Target=text, Note=note path
		case recipeRe.MatchString(body):
			rm := recipeRe.FindStringSubmatch(body)
			it.Kind, it.Target, it.Note = "recipe", rm[1], rm[2] // Target=text, Note=recipe name
		case fixRe.MatchString(body):
			fm := fixRe.FindStringSubmatch(body)
			// fm[2] is the detail: matched so the regex anchors on the whole
			// rendered line, but not stored — nothing in the accept path needs
			// it, and the owner reads it from the line itself.
			it.Kind, it.Note, it.Target = "fix", fm[1], fm[3]
		}
		// The ID hashes the normalized body (checkbox + resolution suffix
		// stripped) so an item keeps its identity across resolution — a
		// stale click gets "already resolved", not "not found".
		sum := sha256.Sum256([]byte(it.Section + "\x00" + normalizeLine(body)))
		it.ID = hex.EncodeToString(sum[:])[:12]
		items = append(items, it)
	}
	return items, nil
}

// Accept applies a pending item through wikilink-safe ops and resolves its
// queue line.
func Accept(ctx context.Context, v *vault.FS, id string) (Item, error) {
	it, err := find(ctx, v, id)
	if err != nil {
		return Item{}, err
	}
	suffix := "✓ applied"
	switch it.Kind {
	case "link", "pair", "resurface", "contradicts":
		if err := appendToLinksBlock(ctx, v, it.Note, it.Target); err != nil {
			return Item{}, err
		}
	case "triage":
		dest := it.Folder + "/" + path.Base(it.Note) + ".md"
		if err := v.Move(ctx, it.Note+".md", dest); err != nil {
			return Item{}, err
		}
	case "reconcile":
		if _, err := identity.Reconcile(ctx, v, it.Target, it.Note, time.Now().UTC().Format("2006-01-02")); err != nil {
			return Item{}, err
		}
		suffix = "✓ reconciled"
	case "merge":
		survivor, merr := v.Merge(ctx, it.Note+".md", it.Target+".md")
		if merr != nil {
			return Item{}, merr
		}
		suffix = "✓ merged into [[" + survivor + "]]"
	case "stalled":
		if err := v.TagAction(ctx, it.Note+".md", it.Target, "someday"); err != nil {
			return Item{}, err
		}
		suffix = "✓ demoted to #someday"
	case "action":
		if err := v.AppendToBlock(ctx, it.Note+".md", "tasks", "- [ ] "+it.Target); err != nil {
			return Item{}, err
		}
		suffix = "✓ added to [[" + it.Note + "]]"
	case "recipe", "fix":
		// Acknowledge-only: a recipe proposal (ADR-039) and a self-check fix
		// (FR-207) never mutate on accept — the resolution itself is the
		// outcome. For `fix` this is the whole safety property: AXON surfaces
		// the remediation, the owner decides whether to run it.
		suffix = "✓ noted"
	default:
		return Item{}, fmt.Errorf("item %s (%s) is not actionable — dismiss it instead", id, it.Kind)
	}
	return mark(ctx, v, it, suffix)
}

// Dismiss resolves a pending item without applying it.
func Dismiss(ctx context.Context, v *vault.FS, id string) (Item, error) {
	it, err := find(ctx, v, id)
	if err != nil {
		return Item{}, err
	}
	return mark(ctx, v, it, "✗ dismissed")
}

func find(ctx context.Context, v *vault.FS, id string) (Item, error) {
	items, err := Load(ctx, v)
	if err != nil {
		return Item{}, err
	}
	for _, it := range items {
		if it.ID == id {
			if it.Checked {
				return Item{}, fmt.Errorf("item %s is already resolved", id)
			}
			return it, nil
		}
	}
	return Item{}, fmt.Errorf("item %s not found", id)
}

// appendToLinksBlock adds "- [[target]]" to the note's axon:links managed
// block (created if absent; idempotent). Prose is never touched (cardinal
// rule 2): Patch replaces only the managed region.
func appendToLinksBlock(ctx context.Context, v *vault.FS, note, target string) error {
	notePath := note + ".md"
	if !v.Exists(notePath) {
		// The common case for an old proposal, and the message reaches the
		// owner as-is: say it plainly, without the vault's location on disk.
		return fmt.Errorf("note %q no longer exists (moved or deleted since this was proposed)", note)
	}
	n, err := v.Read(ctx, notePath)
	if err != nil {
		return fmt.Errorf("accept target note: %w", err)
	}
	existing := extractBlock(n.Body, "links")
	linkLine := "- [[" + target + "]]"
	if strings.Contains(existing, linkLine) {
		return nil // already linked: accept is idempotent
	}
	content := linkLine
	if strings.TrimSpace(existing) != "" {
		content = strings.TrimSpace(existing) + "\n" + linkLine
	}
	return v.Patch(ctx, notePath, "links", content)
}

// resolutionRe matches the suffix mark() appends, so IDs survive resolution.
var resolutionRe = regexp.MustCompile(` — [✓✗] (applied|dismissed) \d{4}-\d{2}-\d{2}$`)

// resolvedDateRe extracts the resolution date mark() appends.
var resolvedDateRe = regexp.MustCompile(` — [✓✗] (?:applied|dismissed) (\d{4}-\d{2}-\d{2})$`)

// normalizeLine strips the resolution suffix from a line body for hashing.
func normalizeLine(body string) string {
	return resolutionRe.ReplaceAllString(body, "")
}

// extractBlock returns the inner content of an axon:<name> managed block.
func extractBlock(body, name string) string {
	start := "<!-- axon:" + name + ":start -->"
	end := "<!-- axon:" + name + ":end -->"
	i := strings.Index(body, start)
	if i < 0 {
		return ""
	}
	rest := body[i+len(start):]
	j := strings.Index(rest, end)
	if j < 0 {
		return ""
	}
	return rest[:j]
}

// mark flips the item's queue line to checked with a resolution suffix.
func mark(ctx context.Context, v *vault.FS, it Item, suffix string) (Item, error) {
	if err := ctx.Err(); err != nil {
		return Item{}, err
	}
	abs := filepath.Join(v.Root(), filepath.FromSlash(queuePath))
	data, err := os.ReadFile(abs)
	if err != nil {
		return Item{}, err
	}
	newLine := strings.Replace(it.Line, "- [ ]", "- [x]", 1) +
		" — " + suffix + " " + time.Now().UTC().Format("2006-01-02")
	content := strings.Replace(string(data), it.Line, newLine, 1)
	if content == string(data) {
		return Item{}, fmt.Errorf("item %s: queue line changed underneath — reload", it.ID)
	}
	if err := saveQueue(v, content); err != nil {
		return Item{}, err
	}
	it.Checked = true
	it.Line = newLine
	return it, nil
}

// saveQueue persists rewritten queue content, compacting on the way.
//
// Compaction (FR-103): resolved lines past the threshold move to the archive
// during the rewrite a resolution already performs. Archive-append precedes
// the queue rewrite — a crash between the two duplicates an archive line at
// worst, never loses one.
func saveQueue(v *vault.FS, content string) error {
	if kept, archived := compact(content, time.Now().UTC()); archived != "" {
		stamp := "\n<!-- archived " + time.Now().UTC().Format(time.RFC3339) + " -->\n"
		if err := v.Append(archivePath, stamp+archived); err != nil {
			return err
		}
		content = kept
	}
	return v.RewriteSystemFile(queuePath, content)
}

// compact splits queue content into what stays and what archives: resolved
// lines older than archiveAfterDays move out, grouped under their original
// section header; section headers left with no items are dropped from the
// kept content. Pending lines, fresh resolutions, and resolved lines whose
// date does not parse are kept — never archive on guesswork.
func compact(content string, now time.Time) (kept, archived string) {
	cutoff := now.AddDate(0, 0, -archiveAfterDays)
	type section struct {
		header  string
		keep    []string
		archive []string
	}
	cur := &section{} // preamble: lines before the first header
	sections := []*section{cur}
	for _, line := range strings.Split(content, "\n") {
		if sectionRe.MatchString(line) {
			cur = &section{header: line}
			sections = append(sections, cur)
			continue
		}
		if m := lineRe.FindStringSubmatch(line); m != nil && m[1] == "x" {
			if dm := resolvedDateRe.FindStringSubmatch(m[2]); dm != nil {
				if d, derr := time.Parse("2006-01-02", dm[1]); derr == nil && d.Before(cutoff) {
					cur.archive = append(cur.archive, line)
					continue
				}
			}
		}
		cur.keep = append(cur.keep, line)
	}

	var keepB, archB strings.Builder
	for _, s := range sections {
		if len(s.archive) > 0 {
			if s.header != "" {
				archB.WriteString(s.header + "\n")
			}
			archB.WriteString(strings.Join(s.archive, "\n") + "\n")
		}
		hasItem := false
		for _, l := range s.keep {
			if lineRe.MatchString(l) {
				hasItem = true
				break
			}
		}
		if s.header != "" && !hasItem {
			continue // emptied section: drop header and residual blanks
		}
		if s.header != "" {
			keepB.WriteString(s.header + "\n")
		}
		if len(s.keep) > 0 {
			keepB.WriteString(strings.Join(s.keep, "\n") + "\n")
		}
	}
	return keepB.String(), archB.String()
}

// Outcome is a resolved resurface/contradicts item's verdict, read back so the
// resurfacer can advance its spaced-repetition schedule (R9). Recent is the
// recently-touched note; Dormant is the older one.
type Outcome struct {
	Recent  string `json:"recent"`
	Dormant string `json:"dormant"`
	Kind    string `json:"kind"`    // resurface | contradicts
	Applied bool   `json:"applied"` // ✓ applied (accept) vs ✗ dismissed
	Date    string `json:"date"`    // YYYY-MM-DD resolution date
}

// Outcomes returns every RESOLVED resurface/contradicts item across the live
// queue and the archive, so a caller can react to accepts/dismisses even after
// compaction moved a line out (FR-151). Missing files → no outcomes.
func Outcomes(ctx context.Context, v *vault.FS) ([]Outcome, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var out []Outcome
	for _, rel := range []string{queuePath, archivePath} {
		data, err := os.ReadFile(filepath.Join(v.Root(), filepath.FromSlash(rel)))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, fmt.Errorf("read %s: %w", rel, err)
		}
		for _, raw := range strings.Split(string(data), "\n") {
			m := lineRe.FindStringSubmatch(raw)
			if m == nil || m[1] != "x" { // only resolved lines
				continue
			}
			body := m[2]
			dm := resolvedDateRe.FindStringSubmatch(body)
			if dm == nil {
				continue // resolved but no parseable date — skip, never guess
			}
			o := Outcome{Applied: strings.Contains(body, "✓ applied"), Date: dm[1]}
			switch {
			case resurfaceRe.MatchString(body):
				rm := resurfaceRe.FindStringSubmatch(body)
				o.Kind, o.Dormant, o.Recent = "resurface", rm[1], rm[2]
			case contradictsRe.MatchString(body):
				cm := contradictsRe.FindStringSubmatch(body)
				o.Kind, o.Recent, o.Dormant = "contradicts", cm[1], cm[2]
			default:
				continue
			}
			out = append(out, o)
		}
	}
	return out, nil
}

// BatchFailure is one suggestion a batch accept could not apply. It stays
// pending in the queue.
type BatchFailure struct {
	ID    string `json:"id"`
	Line  string `json:"line"`
	Error string `json:"error"`
}

// BatchResult reports what a batch accept did.
type BatchResult struct {
	Accepted []Item         `json:"accepted"`
	Failed   []BatchFailure `json:"failed"`
}

// batchKinds are the proposals one action may accept in bulk: link
// suggestions, whose accept only appends a wikilink to a note's axon:links
// block. Everything else an accept can do — moving a note, merging two,
// superseding a memory, tagging a task — changes more than that and keeps its
// own click.
var batchKinds = map[string]bool{"link": true, "pair": true}

// AcceptSection accepts every pending link suggestion under one queue section
// heading, as if each had been accepted in turn, and resolves their lines in a
// single rewrite of the queue.
//
// A suggestion that cannot be applied (its note was moved or deleted since it
// was proposed) does not stop the rest: it is reported in Failed and left
// pending. Items of other kinds in the section are not touched. An error is
// returned only when nothing could be attempted — no such section, or no
// pending link suggestions in it — or when the queue could not be rewritten.
func AcceptSection(ctx context.Context, v *vault.FS, section string) (BatchResult, error) {
	var res BatchResult
	if strings.TrimSpace(section) == "" {
		return res, fmt.Errorf("a section is required")
	}
	items, err := Load(ctx, v)
	if err != nil {
		return res, err
	}
	var applied []Item
	attempted := 0
	for _, it := range items {
		if it.Section != section || it.Checked || !batchKinds[it.Kind] {
			continue
		}
		if ctx.Err() != nil {
			break // resolve what was applied; the rest stays pending
		}
		attempted++
		if aerr := appendToLinksBlock(ctx, v, it.Note, it.Target); aerr != nil {
			res.Failed = append(res.Failed, BatchFailure{ID: it.ID, Line: it.Line, Error: aerr.Error()})
			continue
		}
		applied = append(applied, it)
	}
	if attempted == 0 {
		return res, fmt.Errorf("section %q has no pending link suggestions", section)
	}
	if len(applied) == 0 {
		return res, nil
	}
	marked, unmatched, err := markSection(ctx, v, section, applied, "✓ applied")
	if err != nil {
		return res, err
	}
	res.Accepted = marked
	for _, it := range unmatched {
		// The link is in the note (accepting again is a no-op there); only the
		// queue line could not be found to resolve.
		res.Failed = append(res.Failed, BatchFailure{ID: it.ID, Line: it.Line, Error: "queue line changed underneath — reload"})
	}
	return res, nil
}

// markSection resolves several items of one section in a single queue rewrite.
// Unlike mark, it matches a line only inside that section: two sections can
// hold the same line, and resolving one must not resolve the other's copy.
// Items whose line is no longer there are returned as unmatched.
func markSection(ctx context.Context, v *vault.FS, section string, items []Item, suffix string) (marked, unmatched []Item, err error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	data, err := os.ReadFile(filepath.Join(v.Root(), filepath.FromSlash(queuePath)))
	if err != nil {
		return nil, nil, err
	}
	want := map[string][]int{} // pending line → indexes into items still to resolve
	for i, it := range items {
		want[it.Line] = append(want[it.Line], i)
	}
	stamp := " — " + suffix + " " + time.Now().UTC().Format("2006-01-02")
	done := make([]bool, len(items))
	lines := strings.Split(string(data), "\n")
	cur := ""
	for n, line := range lines {
		if m := sectionRe.FindStringSubmatch(line); m != nil {
			cur = m[1]
			continue
		}
		idxs := want[line]
		if cur != section || len(idxs) == 0 {
			continue
		}
		i := idxs[0]
		want[line] = idxs[1:]
		lines[n] = strings.Replace(line, "- [ ]", "- [x]", 1) + stamp
		items[i].Checked, items[i].Line = true, lines[n]
		done[i] = true
	}
	for i, it := range items {
		if done[i] {
			marked = append(marked, it)
		} else {
			unmatched = append(unmatched, it)
		}
	}
	if len(marked) == 0 {
		return nil, unmatched, nil
	}
	if err := saveQueue(v, strings.Join(lines, "\n")); err != nil {
		return nil, nil, err
	}
	return marked, unmatched, nil
}
