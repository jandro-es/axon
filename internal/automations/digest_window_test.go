package automations

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jandro-es/axon/internal/agent"
)

// 2026-11-30 is a Monday; the digest's default schedule is Monday 08:00.
var digestMonday = time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC)

func atDigestTime(rc RunCtx, now time.Time) RunCtx {
	rc.Now = func() time.Time { return now }
	return rc
}

// seedSourcesAt records one ingested source per timestamp.
func seedSourcesAt(t *testing.T, rc RunCtx, stamps ...time.Time) {
	t.Helper()
	for i, ts := range stamps {
		name := fmt.Sprintf("src-%s-%d", ts.Format("20060102"), i)
		seedSourceRow(t, rc, "03-Resources/Knowledge/"+name+".md", "https://example.com/"+name, "article",
			ts.UTC().Format(time.RFC3339), "ok")
	}
}

func daysBefore(t time.Time, d int) time.Time { return t.AddDate(0, 0, -d) }

// The bug: the digest runs Monday 08:00 and counted sources "this week",
// meaning since that same Monday 00:00. Everything read during the week that
// just ended fell outside the window, so on a real install it skipped 23
// Mondays out of 23.
func TestKnowledgeDigestSeesTheWeekThatJustEnded(t *testing.T) {
	rc, _ := newRC(t, nil)
	rc = atDigestTime(rc, digestMonday)
	seedSourcesAt(t, rc, daysBefore(digestMonday, 6), daysBefore(digestMonday, 4), daysBefore(digestMonday, 3)) // Tue, Thu, Fri

	ch, err := KnowledgeDigest{}.DetectChange(context.Background(), rc)
	if err != nil {
		t.Fatal(err)
	}
	if !ch.Changed {
		t.Fatalf("digest skipped (%q) with three sources ingested last week", ch.Reason)
	}
	if !strings.Contains(ch.Reason, "3 new source") {
		t.Errorf("reason = %q, want it to count the 3 sources", ch.Reason)
	}
}

// The window is "since the last digest", not a calendar week: a Monday the
// machine slept through must not drop that week's reading.
func TestKnowledgeDigestWindowStartsAtTheLastDigest(t *testing.T) {
	ctx := context.Background()
	rc, _ := newRC(t, nil)
	rc = atDigestTime(rc, digestMonday)
	twoWeeksAgo := daysBefore(digestMonday, 14)
	seedSourcesAt(t, rc,
		daysBefore(digestMonday, 20), // before the last digest: already covered
		daysBefore(digestMonday, 12), // the week whose Monday run was missed
		daysBefore(digestMonday, 3),  // last week
	)
	rc.LastCursor = "through:" + twoWeeksAgo.Format(time.RFC3339)

	ch, err := KnowledgeDigest{}.DetectChange(ctx, rc)
	if err != nil {
		t.Fatal(err)
	}
	if !ch.Changed || !strings.Contains(ch.Reason, "2 new source") {
		t.Fatalf("change = %+v, want the 2 sources since the last digest (not 1, not 3)", ch)
	}
	if want := "through:" + digestMonday.Format(time.RFC3339); ch.Cursor != want {
		t.Errorf("cursor = %q, want %q (the next window starts where this one ends)", ch.Cursor, want)
	}

	// Once that digest is written, nothing is new until another source arrives.
	rc.LastCursor = ch.Cursor
	rc = atDigestTime(rc, digestMonday.Add(7*24*time.Hour))
	if ch2, _ := (KnowledgeDigest{}).DetectChange(ctx, rc); ch2.Changed {
		t.Errorf("digest ran again with no new sources: %+v", ch2)
	}
}

// First run, or a cursor written by the old calendar-week scheme: look back
// one week rather than over the whole history.
func TestKnowledgeDigestFirstWindowIsOneWeek(t *testing.T) {
	for _, cursor := range []string{"", "week:2026-11-23:sources:4", "through:not-a-timestamp"} {
		rc, _ := newRC(t, nil)
		rc = atDigestTime(rc, digestMonday)
		rc.LastCursor = cursor
		seedSourcesAt(t, rc, daysBefore(digestMonday, 30), daysBefore(digestMonday, 10), daysBefore(digestMonday, 2))

		ch, err := KnowledgeDigest{}.DetectChange(context.Background(), rc)
		if err != nil {
			t.Fatal(err)
		}
		if !ch.Changed || !strings.Contains(ch.Reason, "1 new source") {
			t.Errorf("cursor %q: change = %+v, want exactly the 1 source from the last 7 days", cursor, ch)
		}
	}
}

func TestKnowledgeDigestSkipsWithNothingNew(t *testing.T) {
	rc, _ := newRC(t, nil)
	rc = atDigestTime(rc, digestMonday)
	seedSourcesAt(t, rc, daysBefore(digestMonday, 30))
	ch, err := KnowledgeDigest{}.DetectChange(context.Background(), rc)
	if err != nil {
		t.Fatal(err)
	}
	if ch.Changed || !strings.Contains(ch.Reason, "no new sources since 2026-11-23") {
		t.Errorf("change = %+v, want a skip that names the window start", ch)
	}
}

// Run must use the same window as the gate, tell the model what it covers, and
// never throw a written digest away: the note is named for the day it was
// written, and a second digest on the same day gets its own file.
func TestKnowledgeDigestRunWritesADatedNoteForItsWindow(t *testing.T) {
	ctx := context.Background()
	rc, fake := newRC(t, nil)
	rc = atDigestTime(rc, digestMonday)
	rc.LastCursor = "through:" + daysBefore(digestMonday, 14).Format(time.RFC3339)
	seedSourcesAt(t, rc, daysBefore(digestMonday, 12), daysBefore(digestMonday, 3))

	var prompts []string
	reply := "first digest"
	fake.RespondFn = func(r agent.Request) (*agent.Response, error) {
		prompts = append(prompts, r.Prompt)
		return &agent.Response{Text: reply, Usage: agent.Usage{InputTokens: 40, OutputTokens: 10}}, nil
	}
	res, err := KnowledgeDigest{}.Run(ctx, rc)
	if err != nil {
		t.Fatal(err)
	}
	const first = "MOCs/Knowledge Digest 2026-11-30.md"
	if len(res.Changes) != 1 || res.Changes[0] != first {
		t.Fatalf("changes = %v, want [%s]", res.Changes, first)
	}
	if len(prompts) == 0 || !strings.Contains(prompts[0], "2 new source") || !strings.Contains(prompts[0], "2026-11-16") {
		t.Errorf("prompt does not describe the window (2 sources since 2026-11-16): %q", prompts)
	}
	if n, _ := rc.Vault.Read(ctx, first); !strings.Contains(n.Body, "first digest") {
		t.Errorf("digest note missing its content: %q", n.Body)
	}

	// A second digest later the same day (a manual run after more reading).
	reply = "second digest"
	rc.LastCursor = "through:" + digestMonday.Format(time.RFC3339)
	rc = atDigestTime(rc, digestMonday.Add(6*time.Hour))
	seedSourcesAt(t, rc, digestMonday.Add(2*time.Hour))
	res2, err := KnowledgeDigest{}.Run(ctx, rc)
	if err != nil {
		t.Fatal(err)
	}
	if len(res2.Changes) != 1 || res2.Changes[0] == first {
		t.Fatalf("second digest changes = %v, want a new note, not %s again", res2.Changes, first)
	}
	if n, _ := rc.Vault.Read(ctx, res2.Changes[0]); !strings.Contains(n.Body, "second digest") {
		t.Errorf("second digest was not written to %s", res2.Changes[0])
	}
	if n, _ := rc.Vault.Read(ctx, first); !strings.Contains(n.Body, "first digest") {
		t.Error("the first digest was overwritten")
	}
}
