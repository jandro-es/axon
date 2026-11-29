package db

import (
	"context"
	"database/sql"
	"testing"
)

// seedRun inserts one finished run row.
func seedRun(t *testing.T, d *sql.DB, automation, startedAt, status, skipReason, errText string) {
	t.Helper()
	if _, err := d.ExecContext(context.Background(),
		`INSERT INTO runs (automation, started_at, finished_at, status, skip_reason, error) VALUES (?,?,?,?,?,?)`,
		automation, startedAt, startedAt, status, nullIfEmpty(skipReason), nullIfEmpty(errText)); err != nil {
		t.Fatal(err)
	}
}

func outcomeFor(t *testing.T, out []AutomationOutcome, name string) AutomationOutcome {
	t.Helper()
	for _, o := range out {
		if o.Automation == name {
			return o
		}
	}
	t.Fatalf("no outcome for %q in %+v", name, out)
	return AutomationOutcome{}
}

func TestAutomationOutcomesSummarisesHistory(t *testing.T) {
	d := newMigratedDB(t)
	ctx := context.Background()
	// digest: only ever skipped.
	seedRun(t, d, "digest", "2026-07-06T08:00:00Z", RunSkipped, "no new sources this week", "")
	seedRun(t, d, "digest", "2026-11-23T08:00:00Z", RunSkipped, "no new sources this week (latest)", "")
	// compaction: mixed, with an old failure outside the window.
	seedRun(t, d, "compaction", "2026-07-12T03:00:00Z", RunFailed, "", "ancient failure")
	seedRun(t, d, "compaction", "2026-11-01T03:00:00Z", RunOK, "", "")
	seedRun(t, d, "compaction", "2026-11-08T03:00:00Z", RunFailed, "", "API Error: 529 Overloaded")
	seedRun(t, d, "compaction", "2026-11-15T03:00:00Z", RunFailed, "", "API Error: 401 token invalid")
	seedRun(t, d, "compaction", "2026-11-22T03:00:00Z", RunSkipped, "no oversized notes", "")
	// A dry run is a rehearsal, not an attempt.
	seedRun(t, d, "compaction", "2026-11-23T03:00:00Z", RunDryRun, "", "")

	out, err := AutomationOutcomes(ctx, d, "2026-10-01T00:00:00Z", 10)
	if err != nil {
		t.Fatal(err)
	}

	dg := outcomeFor(t, out, "digest")
	if dg.Attempts != 2 || dg.OK != 0 || dg.FirstRun != "2026-07-06T08:00:00Z" {
		t.Errorf("digest = %+v, want 2 attempts, 0 ok, first run 2026-07-06", dg)
	}
	if dg.LastSkipReason != "no new sources this week (latest)" {
		t.Errorf("digest last skip reason = %q, want the most recent one", dg.LastSkipReason)
	}
	if dg.RecentCompleted != 0 || dg.RecentFailed != 0 {
		t.Errorf("digest recent = %d/%d, want 0/0 (skips are not completions)", dg.RecentFailed, dg.RecentCompleted)
	}

	cp := outcomeFor(t, out, "compaction")
	if cp.Attempts != 5 || cp.OK != 1 {
		t.Errorf("compaction = %+v, want 5 attempts (dry-run excluded), 1 ok", cp)
	}
	if cp.RecentCompleted != 3 || cp.RecentFailed != 2 {
		t.Errorf("compaction recent = %d failed of %d, want 2 of 3 (July failure is outside the window)", cp.RecentFailed, cp.RecentCompleted)
	}
	if cp.LastFailedAt != "2026-11-15T03:00:00Z" || cp.LastError != "API Error: 401 token invalid" {
		t.Errorf("compaction last failure = %q / %q, want the most recent failure and its error", cp.LastFailedAt, cp.LastError)
	}
}

// "Recent" is the last N completed runs, not everything since the cutoff: an
// automation that failed a lot six weeks ago and has succeeded daily since is
// not failing now.
func TestAutomationOutcomesWindowsToLastCompletedRuns(t *testing.T) {
	d := newMigratedDB(t)
	for i := 1; i <= 5; i++ {
		seedRun(t, d, "daily-log", "2026-10-0"+string(rune('0'+i))+"T21:30:00Z", RunFailed, "", "old")
	}
	for i := 1; i <= 9; i++ {
		seedRun(t, d, "daily-log", "2026-11-0"+string(rune('0'+i))+"T21:30:00Z", RunOK, "", "")
	}
	seedRun(t, d, "daily-log", "2026-11-10T21:30:00Z", RunFailed, "", "newest")

	out, err := AutomationOutcomes(context.Background(), d, "2026-09-01T00:00:00Z", 10)
	if err != nil {
		t.Fatal(err)
	}
	dl := outcomeFor(t, out, "daily-log")
	if dl.RecentCompleted != 10 || dl.RecentFailed != 1 {
		t.Errorf("recent = %d failed of %d, want 1 of 10 (the five October failures are older than the last 10 runs)", dl.RecentFailed, dl.RecentCompleted)
	}
	if dl.LastError != "newest" {
		t.Errorf("last error = %q, want newest", dl.LastError)
	}
}
