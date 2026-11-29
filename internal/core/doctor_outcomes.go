package core

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jandro-es/axon/internal/config"
	"github.com/jandro-es/axon/internal/db"
	"github.com/jandro-es/axon/internal/review"
	"github.com/jandro-es/axon/internal/vault"
)

// Outcome checks look at what the automations actually did, not at whether
// their prerequisites are installed. A daemon can pass every prerequisite
// check while an automation fails every week or has never once found work;
// these checks read the runs table so that shows up in doctor — and, because
// each carries a Fix, in the review queue via self-check.
const (
	// A failing automation: at least failingMinFailures of its last
	// outcomeWindowRuns completed runs, and at least failingMinPct percent of
	// them, failed. Only runs from the last outcomeWindowDays count, so a bad
	// week months ago is not reported as failing now.
	outcomeWindowRuns  = 10
	outcomeWindowDays  = 60
	failingMinFailures = 3
	failingMinPct      = 30

	// A never-succeeded automation has been trying for at least
	// neverSucceededMinAge and neverSucceededMinAttempts times without one
	// successful run. Both bounds, so a new install and a monthly automation
	// get a fair chance first.
	neverSucceededMinAge      = 30 * 24 * time.Hour
	neverSucceededMinAttempts = 4

	outcomeErrorMax       = 200 // bytes of a recorded error quoted in a check
	neverSucceededListMax = 5   // automations named before "+N more"
)

// automationOutcomeChecks reports automations that are failing or have never
// completed a run. Healthy → one ok `automation-health` check. Otherwise one
// `automation-<name>` warn per failing automation (each has its own error and
// its own remedy) and a single `automations-never-succeeded` warn listing the
// rest — one item, because "enabled but never has anything to do" is usually
// an unused default, and five separate nudges for that would be noise.
//
// Only automations that can currently run are considered: enabled in config
// and permitted by policy. Read-only and tolerant — a missing/unreadable DB is
// reported as ok and never fails doctor.
func automationOutcomeChecks(p config.Profile, paths config.ResolvedPaths, now time.Time) []Check {
	const name = "automation-health"
	if _, err := os.Stat(paths.DBPath); err != nil {
		return []Check{{Name: name, Status: StatusOK, Detail: "no database yet"}}
	}
	d, err := sql.Open("sqlite", paths.DBPath)
	if err != nil {
		return []Check{{Name: name, Status: StatusOK, Detail: "database not readable; skipped"}}
	}
	defer func() { _ = d.Close() }()

	since := now.UTC().AddDate(0, 0, -outcomeWindowDays).Format(time.RFC3339)
	outcomes, err := db.AutomationOutcomes(context.Background(), d, since, outcomeWindowRuns)
	if err != nil {
		return []Check{{Name: name, Status: StatusOK, Detail: "run history not readable; skipped"}}
	}

	var checks []Check
	var never []string
	enabled := 0
	for _, o := range outcomes {
		if !automationCanRun(p, o.Automation) {
			continue
		}
		enabled++
		switch {
		case o.RecentFailed >= failingMinFailures && o.RecentFailed*100 >= o.RecentCompleted*failingMinPct:
			checks = append(checks, Check{
				Name:   "automation-" + o.Automation,
				Status: StatusWarn,
				Detail: fmt.Sprintf("%s is failing: %d of its last %d runs failed (latest %s) — %s",
					o.Automation, o.RecentFailed, o.RecentCompleted, dateOnly(o.LastFailedAt), oneLine(o.LastError, outcomeErrorMax)),
				Fix: "axon run " + o.Automation,
			})
		case o.OK == 0 && o.Attempts >= neverSucceededMinAttempts && olderThan(o.FirstRun, now, neverSucceededMinAge):
			entry := fmt.Sprintf("%s (%d attempts since %s", o.Automation, o.Attempts, dateOnly(o.FirstRun))
			if o.LastSkipReason != "" {
				entry += "; last skip: " + oneLine(o.LastSkipReason, outcomeErrorMax)
			}
			never = append(never, entry+")")
		}
	}
	if len(never) > 0 {
		listed := never
		more := ""
		if len(listed) > neverSucceededListMax {
			more = fmt.Sprintf("; +%d more", len(listed)-neverSucceededListMax)
			listed = listed[:neverSucceededListMax]
		}
		checks = append(checks, Check{
			Name:   "automations-never-succeeded",
			Status: StatusWarn,
			Detail: fmt.Sprintf("%d enabled automation(s) have never completed a run: %s%s — disable the ones you do not use, or check why they never find work",
				len(never), strings.Join(listed, "; "), more),
			Fix: "axon automations",
		})
	}
	if len(checks) == 0 {
		return []Check{{Name: name, Status: StatusOK, Detail: fmt.Sprintf("%d enabled automation(s) with run history, none failing", enabled)}}
	}
	return checks
}

// automationCanRun reports whether an automation is enabled in config and
// permitted by policy.allowed_automations. The policy half mirrors
// automations.AllowedByPolicy, which core cannot import (automations imports
// core).
func automationCanRun(p config.Profile, name string) bool {
	if !p.Automations[name].Enabled {
		return false
	}
	allow := p.Policy.AllowedAutomations
	if len(allow) == 0 {
		return true
	}
	for _, a := range allow {
		if a == "*" || a == name {
			return true
		}
	}
	return false
}

// olderThan reports whether an RFC3339 timestamp is at least age before now.
// An unparseable timestamp is treated as not old enough: no claim without data.
func olderThan(ts string, now time.Time, age time.Duration) bool {
	t, err := time.Parse(time.RFC3339, ts)
	return err == nil && now.Sub(t) >= age
}

// dateOnly shortens an RFC3339 timestamp to its date.
func dateOnly(ts string) string {
	if len(ts) >= 10 {
		return ts[:10]
	}
	return ts
}

// oneLine reduces recorded text to its first non-empty line, at most limit
// bytes. Check details are printed on one row and filed into the review queue.
func oneLine(s string, limit int) string {
	for _, line := range strings.Split(s, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			s = line
			break
		}
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return "no error recorded"
	}
	if len(s) > limit {
		s = strings.ToValidUTF8(s[:limit], "") + "…"
	}
	return s
}

// A review backlog: at least reviewStaleMinItems proposals have waited longer
// than reviewStaleAge. A handful of old items is somebody thinking it over; a
// pile is proposals arriving faster than anyone resolves them, at which point
// the automations that feed the queue are doing work nobody uses.
const (
	reviewStaleAge      = 30 * 24 * time.Hour
	reviewStaleMinItems = 10
)

// sectionDateRe reads the date the proposing automation stamps on a queue
// section heading: "Link suggestions (2026-08-19 00:11)", "Self-check (2026-08-21)".
var sectionDateRe = regexp.MustCompile(`\((\d{4}-\d{2}-\d{2})(?: \d{2}:\d{2})?\)\s*$`)

// reviewQueueCheck reports how much is waiting in the review queue and for how
// long. An item's age is its section's date; items under an undated heading
// count as pending but never as stale. Read-only and tolerant — no vault or an
// unreadable queue is reported as ok.
func reviewQueueCheck(p config.Profile, paths config.ResolvedPaths, now time.Time) Check {
	const name = "review-queue"
	if paths.VaultPath == "" {
		return Check{Name: name, Status: StatusOK, Detail: "no vault configured"}
	}
	items, err := review.Load(context.Background(), vault.NewFS(paths.VaultPath))
	if err != nil {
		return Check{Name: name, Status: StatusOK, Detail: "review queue not readable; skipped"}
	}
	pending, stale := 0, 0
	oldest := ""
	cutoff := now.UTC().Add(-reviewStaleAge).Format("2006-01-02")
	for _, it := range items {
		if it.Checked {
			continue
		}
		pending++
		m := sectionDateRe.FindStringSubmatch(it.Section)
		if m == nil {
			continue
		}
		if oldest == "" || m[1] < oldest {
			oldest = m[1]
		}
		if m[1] <= cutoff {
			stale++
		}
	}
	switch {
	case pending == 0:
		return Check{Name: name, Status: StatusOK, Detail: "nothing waiting for review"}
	case stale < reviewStaleMinItems:
		detail := fmt.Sprintf("%d waiting for review", pending)
		if oldest != "" {
			detail += " (oldest " + oldest + ")"
		}
		return Check{Name: name, Status: StatusOK, Detail: detail}
	}
	c := Check{Name: name, Status: StatusWarn,
		Detail: fmt.Sprintf("%d items waiting for review, %d for more than %d days (oldest %s) — accept or dismiss them in the dashboard Review tab, or switch off the automations whose proposals you do not use",
			pending, stale, int(reviewStaleAge.Hours()/24), oldest)}
	if p.Dashboard.Host != "" && p.Dashboard.Port > 0 {
		c.Fix = "http://" + net.JoinHostPort(p.Dashboard.Host, strconv.Itoa(p.Dashboard.Port))
	}
	return c
}
