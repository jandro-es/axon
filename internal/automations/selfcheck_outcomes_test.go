package automations

import (
	"context"
	"testing"

	"github.com/jandro-es/axon/internal/core"
	"github.com/jandro-es/axon/internal/review"
)

// The outcome checks only matter if their findings arrive in the review queue
// as real `fix` items. The queue line is parsed back by regex, and these
// details are the awkward kind: em dashes, arrows, quoted binaries, a URL as
// the fix. A line the regex rejects is silently demoted to an "info" row that
// the Review tab cannot acknowledge by name and self-check cannot dedupe.
func TestSelfCheckFilesOutcomeChecksAsFixItems(t *testing.T) {
	rc, _ := newRC(t, nil)
	checks := []core.Check{
		{Name: "automation-compaction", Status: core.StatusWarn,
			Detail: `compaction is failing: 4 of its last 10 runs failed (latest 2026-11-28) — agent run "automation.compaction": claude -p agentic: exit status 1: API Error: 529 Overloaded (api_error_status 529)`,
			Fix:    "axon run compaction"},
		{Name: "automation-briefing", Status: core.StatusWarn,
			Detail: `briefing is failing: 3 of its last 3 runs failed (latest 2026-11-28) — exec: "claude": executable file not found in $PATH`,
			Fix:    "axon run briefing"},
		{Name: "automations-never-succeeded", Status: core.StatusWarn,
			Detail: "2 enabled automation(s) have never completed a run: knowledge-digest (21 attempts since 2026-07-06; last skip: no new sources this week); subscriptions (200 attempts since 2026-10-10; last skip: no feeds configured) — disable the ones you do not use, or check why they never find work",
			Fix:    "axon automations"},
		{Name: "review-queue", Status: core.StatusWarn,
			Detail: "259 items waiting for review, 229 for more than 30 days (oldest 2026-08-19) — accept or dismiss them in the dashboard Review tab, or switch off the automations whose proposals you do not use",
			Fix:    "http://127.0.0.1:7777"},
	}
	rc = withChecks(rc, checks...)
	ctx := context.Background()

	if _, err := (SelfCheck{}).Run(ctx, rc); err != nil {
		t.Fatalf("run: %v", err)
	}
	items, err := review.Load(ctx, rc.Vault)
	if err != nil {
		t.Fatal(err)
	}
	fixes := map[string]string{} // check name → fix
	for _, it := range items {
		if it.Kind == "fix" {
			fixes[it.Note] = it.Target
		}
	}
	for _, c := range checks {
		if got, ok := fixes[c.Name]; !ok {
			t.Errorf("%s was not filed as a fix item (items: %+v)", c.Name, items)
		} else if got != c.Fix {
			t.Errorf("%s fix = %q, want %q", c.Name, got, c.Fix)
		}
	}

	// A second run with the same findings files nothing new.
	if _, err := (SelfCheck{}).Run(ctx, rc); err != nil {
		t.Fatal(err)
	}
	again, _ := review.Load(ctx, rc.Vault)
	if len(again) != len(items) {
		t.Errorf("second run grew the queue from %d to %d items", len(items), len(again))
	}
}
