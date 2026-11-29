package automations

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jandro-es/axon/internal/config"
	"github.com/jandro-es/axon/internal/db"
)

// The change gate's cursor means "this material has been handled". The engine
// used to save it after any run that returned no error — including one that
// did nothing because the budget deferred its model call. The material then
// looked handled, and was skipped until something else changed.
func TestEngineKeepsTheCursorWhenARunDefers(t *testing.T) {
	h := newHarness(t, genLimits())
	ctx := context.Background()
	runs := 0
	a := fakeAutomation{name: "defers", changed: true, runFn: func(ctx context.Context, rc RunCtx) (RunResult, error) {
		runs++
		return RunResult{Summary: "defers deferred (budget)", Deferred: true}, nil
	}}

	if _, err := h.engine.Run(ctx, a, false); err != nil {
		t.Fatal(err)
	}
	if cur, _ := db.GetCursor(ctx, h.db, "defers"); cur != "" {
		t.Errorf("cursor = %q after a deferred run, want it left unset", cur)
	}

	// A completed run does advance it — the flag is what makes the difference.
	done := fakeAutomation{name: "completes", changed: true, runFn: func(ctx context.Context, rc RunCtx) (RunResult, error) {
		return RunResult{Summary: "did the work"}, nil
	}}
	if _, err := h.engine.Run(ctx, done, false); err != nil {
		t.Fatal(err)
	}
	if cur, _ := db.GetCursor(ctx, h.db, "completes"); cur != "c1" {
		t.Errorf("cursor = %q after a completed run, want c1", cur)
	}
}

// deferringGate reports "changed" only while the stored cursor differs from
// the material's, like every real automation's gate.
type deferringGate struct {
	deferFirst *bool
	ran        *int
}

func (deferringGate) Name() string    { return "gated" }
func (deferringGate) Essential() bool { return false }
func (deferringGate) DetectChange(_ context.Context, rc RunCtx) (Change, error) {
	if rc.LastCursor == "material-v1" {
		return Change{Changed: false, Reason: "unchanged"}, nil
	}
	return Change{Changed: true, Reason: "new material", Cursor: "material-v1"}, nil
}
func (g deferringGate) Run(context.Context, RunCtx) (RunResult, error) {
	*g.ran++
	if *g.deferFirst {
		*g.deferFirst = false
		return RunResult{Summary: "deferred (budget)", Deferred: true}, nil
	}
	return RunResult{Summary: "done"}, nil
}

// End to end: deferred once, the same material is retried on the next tick and
// only then considered handled.
func TestEngineRetriesDeferredWorkOnTheNextTick(t *testing.T) {
	h := newHarness(t, genLimits())
	ctx := context.Background()
	deferFirst, ran := true, 0
	g := deferringGate{deferFirst: &deferFirst, ran: &ran}

	for tick, want := range []string{db.RunOK, db.RunOK, db.RunSkipped} {
		out, err := h.engine.Run(ctx, g, false)
		if err != nil {
			t.Fatal(err)
		}
		if out.Status != want {
			t.Errorf("tick %d: status = %q, want %q", tick+1, out.Status, want)
		}
	}
	if ran != 2 {
		t.Errorf("Run was called %d times, want 2 (deferred, then retried; the third tick skips)", ran)
	}
}

// Every automation that stops short because the budget deferred its model call
// must say so. rc.BudgetTokens = 1 is a per-call cap no prompt fits under, so
// the chokepoint defers without reaching the agent.
func TestAutomationsReportDeferredWork(t *testing.T) {
	long := strings.Repeat("Sentence about vectors. ", 80)
	cases := []struct {
		name  string
		files map[string]string
		setup func(t *testing.T, rc *RunCtx)
		run   func(ctx context.Context, rc RunCtx) (RunResult, error)
	}{
		{name: "daily-log",
			files: map[string]string{"Daily/2026-06-28.md": "---\ntype: daily\n---\n## Log\n- shipped\n"},
			run:   func(ctx context.Context, rc RunCtx) (RunResult, error) { return DailyLog{}.Run(ctx, rc) }},
		{name: "inbox-triage",
			files: map[string]string{"00-Inbox/idea.md": "a half-formed idea"},
			run:   func(ctx context.Context, rc RunCtx) (RunResult, error) { return InboxTriage{}.Run(ctx, rc) }},
		{name: "compaction",
			files: map[string]string{"03-Resources/long.md": "---\ntitle: long\n---\n" + long + "\n"},
			setup: func(t *testing.T, rc *RunCtx) { mustReindex(t, *rc) },
			run: func(ctx context.Context, rc RunCtx) (RunResult, error) {
				return Compaction{WordThreshold: 50}.Run(ctx, rc)
			}},
		{name: "knowledge-digest",
			setup: func(t *testing.T, rc *RunCtx) { ingestTempSource(t, *rc) },
			run:   func(ctx context.Context, rc RunCtx) (RunResult, error) { return KnowledgeDigest{}.Run(ctx, rc) }},
		{name: "memory-distill",
			files: map[string]string{"Daily/2026-06-28.md": "---\ntype: daily\n---\n## Log\n- decided to keep brute-force search\n"},
			run:   func(ctx context.Context, rc RunCtx) (RunResult, error) { return MemoryDistill{}.Run(ctx, rc) }},
		{name: "entity-pages",
			files: map[string]string{"03-Resources/mtg.md": "---\ntype: note\nupdated: 2026-06-28\n---\nJane Doe reviewed the plan.\n"},
			setup: func(t *testing.T, rc *RunCtx) { mustReindex(t, *rc) },
			run:   func(ctx context.Context, rc RunCtx) (RunResult, error) { return EntityPages{}.Run(ctx, rc) }},
		{name: "action-extract",
			files: map[string]string{"Daily/2026-07-10.md": "---\nupdated: 2099-01-01\n---\nI should email John re contract.\n"},
			setup: func(t *testing.T, rc *RunCtx) { mustReindex(t, *rc) },
			run:   func(ctx context.Context, rc RunCtx) (RunResult, error) { return ActionExtract{}.Run(ctx, rc) }},
		{name: "session-distill",
			setup: func(t *testing.T, rc *RunCtx) {
				seedPending(t, *rc, "sess-defer", writeTranscript(t, t.TempDir(), "s.jsonl"), time.Hour)
			},
			run: func(ctx context.Context, rc RunCtx) (RunResult, error) { return SessionDistill{}.Run(ctx, rc) }},
		{name: "recipe with a prompt",
			files: map[string]string{"03-Resources/List.md": "- item one\n"},
			run: func(ctx context.Context, rc RunCtx) (RunResult, error) {
				def := testRecipe()
				def.Render, def.Prompt = "", "Summarise:\n{{list}}"
				return RecipeRun{def: def}.Run(ctx, rc)
			}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rc, fake := newRC(t, tc.files)
			if tc.setup != nil {
				tc.setup(t, &rc)
			}
			rc.BudgetTokens = 1
			res, err := tc.run(context.Background(), rc)
			if err != nil {
				t.Fatal(err)
			}
			if fake.CallCount() != 0 {
				t.Fatalf("setup is wrong: the model was called (%d), so nothing was deferred", fake.CallCount())
			}
			if !res.Deferred {
				t.Errorf("Deferred = false after a budget deferral (summary %q): the engine would mark this material handled", res.Summary)
			}
		})
	}
}

// An optional model step that the budget skips is not unfinished work: the
// automation still wrote its deterministic output, and re-running it every
// tick would be pure waste.
func TestDegradedOptionalStepIsNotDeferred(t *testing.T) {
	rc, _ := newRC(t, map[string]string{"00-Inbox/x.md": "item\n"})
	rc.Config.Automations = map[string]config.Automation{"heartbeat": {Model: "classify"}}
	rc.BudgetTokens = 1
	res, err := (Heartbeat{}).Run(context.Background(), rc)
	if err != nil {
		t.Fatal(err)
	}
	if res.Deferred {
		t.Error("heartbeat wrote its line; skipping the optional synthesis must not mark the run deferred")
	}
}
