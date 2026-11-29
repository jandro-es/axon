package core

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jandro-es/axon/internal/config"
	"github.com/jandro-es/axon/internal/db"
)

var outcomeNow = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

// queueSafeName is what review.fixRe accepts as a check name. A check whose
// name does not match is filed by self-check as an unparseable "info" line.
var queueSafeName = regexp.MustCompile(`^[a-z0-9-]+$`)

// outcomeDB returns an open, migrated on-disk database and its resolved paths.
func outcomeDB(t *testing.T) (*sql.DB, config.ResolvedPaths) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "db.sqlite")
	d, err := db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	if _, err := db.Migrate(d); err != nil {
		t.Fatal(err)
	}
	return d, config.ResolvedPaths{DBPath: dbPath}
}

// addRuns inserts n runs of one status, one per `every`, the newest `ago`
// before outcomeNow.
func addRuns(t *testing.T, d *sql.DB, automation, status string, n int, ago, every time.Duration, reasonOrErr string) {
	t.Helper()
	for i := n - 1; i >= 0; i-- {
		at := outcomeNow.Add(-ago - time.Duration(i)*every).Format(time.RFC3339)
		var skip, errText any
		switch status {
		case db.RunSkipped:
			skip = reasonOrErr
		case db.RunFailed:
			errText = reasonOrErr
		}
		if _, err := d.ExecContext(context.Background(),
			`INSERT INTO runs (automation, started_at, finished_at, status, skip_reason, error) VALUES (?,?,?,?,?,?)`,
			automation, at, at, status, skip, errText); err != nil {
			t.Fatal(err)
		}
	}
}

func enabledProfile(names ...string) config.Profile {
	p := config.Profile{Automations: map[string]config.Automation{}}
	for _, n := range names {
		p.Automations[n] = config.Automation{Enabled: true}
	}
	return p
}

func checkNamed(checks []Check, name string) (Check, bool) {
	for _, c := range checks {
		if c.Name == name {
			return c, true
		}
	}
	return Check{}, false
}

const day = 24 * time.Hour

func TestAutomationOutcomesHealthy(t *testing.T) {
	d, paths := outcomeDB(t)
	addRuns(t, d, "daily-log", db.RunOK, 10, day, day, "")
	addRuns(t, d, "daily-log", db.RunFailed, 2, 12*day, day, "blip") // 2 of the last 10 is not a pattern

	checks := automationOutcomeChecks(enabledProfile("daily-log"), paths, outcomeNow)
	if len(checks) != 1 || checks[0].Name != "automation-health" || checks[0].Status != StatusOK {
		t.Fatalf("checks = %+v, want a single ok automation-health", checks)
	}
}

func TestAutomationOutcomesFlagsAFailingAutomation(t *testing.T) {
	d, paths := outcomeDB(t)
	addRuns(t, d, "compaction", db.RunOK, 6, 25*day, 5*day, "")
	addRuns(t, d, "compaction", db.RunFailed, 4, day, 7*day,
		"agent run: claude -p agentic: exit status 1: API Error: 529 Overloaded (api_error_status 529)")

	checks := automationOutcomeChecks(enabledProfile("compaction"), paths, outcomeNow)
	c, ok := checkNamed(checks, "automation-compaction")
	if !ok {
		t.Fatalf("no automation-compaction check in %+v", checks)
	}
	if c.Status != StatusWarn {
		t.Errorf("status = %q, want warn", c.Status)
	}
	for _, want := range []string{"4 of its last 10 runs failed", "2026-11-28", "529 Overloaded"} {
		if !strings.Contains(c.Detail, want) {
			t.Errorf("detail = %q, want it to contain %q", c.Detail, want)
		}
	}
	if c.Fix != "axon run compaction" {
		t.Errorf("fix = %q, want the command that reproduces it", c.Fix)
	}
	if !queueSafeName.MatchString(c.Name) {
		t.Errorf("name %q would not round-trip through the review queue", c.Name)
	}
	if _, ok := checkNamed(checks, "automation-health"); ok {
		t.Error("automation-health must not report ok alongside a failing automation")
	}
}

// Zero successes and only failures is the same problem, however few runs.
func TestAutomationOutcomesFlagsNeverSucceededWithFailures(t *testing.T) {
	d, paths := outcomeDB(t)
	addRuns(t, d, "briefing", db.RunFailed, 3, day, day, `exec: "claude": executable file not found in $PATH`)

	checks := automationOutcomeChecks(enabledProfile("briefing"), paths, outcomeNow)
	c, ok := checkNamed(checks, "automation-briefing")
	if !ok || c.Status != StatusWarn || !strings.Contains(c.Detail, "3 of its last 3 runs failed") {
		t.Fatalf("check = %+v (found %v), want a warn for 3 of 3 failed", c, ok)
	}
	if _, dup := checkNamed(checks, "automations-never-succeeded"); dup {
		t.Error("a failing automation must be reported once, not also as never-succeeded")
	}
}

func TestAutomationOutcomesIgnoresOldFailures(t *testing.T) {
	d, paths := outcomeDB(t)
	// Ten failures in July (the launchd PATH bug), a clean record since.
	addRuns(t, d, "inbox-triage", db.RunFailed, 10, 140*day, time.Hour, "exec: claude not found")
	addRuns(t, d, "inbox-triage", db.RunOK, 1, 139*day, day, "")
	addRuns(t, d, "inbox-triage", db.RunSkipped, 50, day, day, "inbox empty")

	checks := automationOutcomeChecks(enabledProfile("inbox-triage"), paths, outcomeNow)
	if _, ok := checkNamed(checks, "automation-inbox-triage"); ok {
		t.Errorf("failures from 140 days ago must not be reported as failing now: %+v", checks)
	}
}

func TestAutomationOutcomesIgnoresDisabledAndDisallowed(t *testing.T) {
	d, paths := outcomeDB(t)
	addRuns(t, d, "compaction", db.RunFailed, 5, day, day, "boom")
	addRuns(t, d, "briefing", db.RunFailed, 5, day, day, "boom")

	p := enabledProfile("briefing")
	p.Automations["compaction"] = config.Automation{Enabled: false}
	p.Policy.AllowedAutomations = []string{"heartbeat"} // briefing enabled but not allowed
	checks := automationOutcomeChecks(p, paths, outcomeNow)
	if len(checks) != 1 || checks[0].Status != StatusOK {
		t.Errorf("checks = %+v, want ok: neither automation can run, so neither can be failing", checks)
	}
}

func TestAutomationOutcomesListsNeverSucceeded(t *testing.T) {
	d, paths := outcomeDB(t)
	addRuns(t, d, "knowledge-digest", db.RunSkipped, 21, 6*day, 7*day, "no new sources this week")
	addRuns(t, d, "subscriptions", db.RunSkipped, 200, time.Hour, 6*time.Hour, "no feeds configured")
	addRuns(t, d, "daily-log", db.RunOK, 10, day, day, "")

	checks := automationOutcomeChecks(enabledProfile("knowledge-digest", "subscriptions", "daily-log"), paths, outcomeNow)
	c, ok := checkNamed(checks, "automations-never-succeeded")
	if !ok {
		t.Fatalf("no automations-never-succeeded check in %+v", checks)
	}
	if c.Status != StatusWarn {
		t.Errorf("status = %q, want warn", c.Status)
	}
	for _, want := range []string{"knowledge-digest", "21 attempts", "no new sources this week", "subscriptions", "no feeds configured"} {
		if !strings.Contains(c.Detail, want) {
			t.Errorf("detail = %q, want it to contain %q", c.Detail, want)
		}
	}
	if strings.Contains(c.Detail, "daily-log") {
		t.Errorf("detail lists a healthy automation: %q", c.Detail)
	}
	if c.Fix != "axon automations" {
		t.Errorf("fix = %q, want axon automations", c.Fix)
	}
	if !queueSafeName.MatchString(c.Name) {
		t.Errorf("name %q would not round-trip through the review queue", c.Name)
	}
}

// A new install, or an automation that runs monthly, has not had a fair
// chance yet.
func TestAutomationOutcomesNeverSucceededNeedsTimeAndAttempts(t *testing.T) {
	d, paths := outcomeDB(t)
	addRuns(t, d, "capture", db.RunSkipped, 500, time.Hour, 5*time.Minute, "inbox unchanged") // many attempts, 2 days old
	addRuns(t, d, "eval-drift", db.RunSkipped, 3, 5*day, 30*day, "no local tiers")            // old, but 3 attempts

	checks := automationOutcomeChecks(enabledProfile("capture", "eval-drift"), paths, outcomeNow)
	if _, ok := checkNamed(checks, "automations-never-succeeded"); ok {
		t.Errorf("flagged too early: %+v", checks)
	}
}

// The detail is filed into the review queue: bound it and keep it to one line.
func TestAutomationOutcomesBoundsTheRecordedError(t *testing.T) {
	d, paths := outcomeDB(t)
	addRuns(t, d, "briefing", db.RunFailed, 3, day, day, "first line of the error\nsecond line\n"+strings.Repeat("x", 5000))

	checks := automationOutcomeChecks(enabledProfile("briefing"), paths, outcomeNow)
	c, _ := checkNamed(checks, "automation-briefing")
	if len(c.Detail) > 400 || strings.Contains(c.Detail, "\n") || !strings.Contains(c.Detail, "first line of the error") {
		t.Errorf("detail not bounded to one line (%d chars): %q", len(c.Detail), fmt.Sprintf("%.120s…", c.Detail))
	}
}

func TestAutomationOutcomesWithoutDatabase(t *testing.T) {
	checks := automationOutcomeChecks(enabledProfile("briefing"),
		config.ResolvedPaths{DBPath: filepath.Join(t.TempDir(), "absent.sqlite")}, outcomeNow)
	if len(checks) != 1 || checks[0].Status != StatusOK || checks[0].Fix != "" {
		t.Errorf("checks = %+v, want a single ok check when there is no database", checks)
	}
}

func TestDoctorIncludesAutomationOutcomes(t *testing.T) {
	withStubs(t, map[string]string{}, nil)
	d, paths := outcomeDB(t)
	at := time.Now().UTC()
	for i := 0; i < 3; i++ {
		ts := at.Add(-time.Duration(i+1) * time.Hour).Format(time.RFC3339)
		if _, err := d.ExecContext(context.Background(),
			`INSERT INTO runs (automation, started_at, finished_at, status, error) VALUES ('briefing',?,?,'failed','boom')`, ts, ts); err != nil {
			t.Fatal(err)
		}
	}
	p := enabledProfile("briefing")
	p.Claude = config.ClaudeConfig{AuthMode: "subscription"}
	p.DataDir = filepath.Dir(paths.DBPath)
	cfg := &config.Config{ActiveProfile: "p", Profiles: map[string]config.Profile{"p": p}}

	c, ok := findCheck(Doctor(cfg, "p"), "automation-briefing")
	if !ok || c.Status != StatusWarn {
		t.Fatalf("doctor check = %+v (found %v), want a warn for the failing automation", c, ok)
	}
}
