package db

import (
	"context"
	"database/sql"
	"fmt"
)

// AutomationOutcome summarises one automation's run history for the outcome
// health checks: did it ever complete, and how have its recent runs gone.
// Dry runs are rehearsals and are excluded throughout.
type AutomationOutcome struct {
	Automation string
	FirstRun   string // started_at of the earliest attempt
	Attempts   int    // ok + failed + skipped, all time
	OK         int    // successful runs, all time
	// LastSkipReason is the most recent skip's reason — why an automation that
	// never completes keeps finding nothing to do.
	LastSkipReason string
	// RecentCompleted / RecentFailed cover the last `window` runs that got past
	// the change gate (ok or failed) and started at or after `since`.
	RecentCompleted int
	RecentFailed    int
	LastFailedAt    string // most recent failure inside that window
	LastError       string // and its recorded error
}

// AutomationOutcomes returns one summary per automation that has any run row,
// ordered by name. since is an RFC3339 UTC timestamp (the format runs are
// stored in, so string comparison is chronological).
func AutomationOutcomes(ctx context.Context, q Queryer2, since string, window int) ([]AutomationOutcome, error) {
	byName := map[string]*AutomationOutcome{}
	var order []string

	rows, err := q.QueryContext(ctx, `
		SELECT automation, MIN(started_at), COUNT(*), SUM(status = 'ok')
		FROM runs
		WHERE status IN ('ok','failed','skipped')
		GROUP BY automation ORDER BY automation;`)
	if err != nil {
		return nil, fmt.Errorf("automation outcomes: totals: %w", err)
	}
	for rows.Next() {
		var o AutomationOutcome
		var first sql.NullString
		if err := rows.Scan(&o.Automation, &first, &o.Attempts, &o.OK); err != nil {
			_ = rows.Close()
			return nil, err
		}
		o.FirstRun = first.String
		byName[o.Automation] = &o
		order = append(order, o.Automation)
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}

	rows, err = q.QueryContext(ctx, `
		SELECT r.automation, COALESCE(r.skip_reason, '')
		FROM runs r
		WHERE r.id IN (SELECT MAX(id) FROM runs WHERE status = 'skipped' GROUP BY automation);`)
	if err != nil {
		return nil, fmt.Errorf("automation outcomes: last skip: %w", err)
	}
	for rows.Next() {
		var name, reason string
		if err := rows.Scan(&name, &reason); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if o := byName[name]; o != nil {
			o.LastSkipReason = reason
		}
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}

	// Newest first within each automation, so the first failure seen is the
	// most recent one.
	rows, err = q.QueryContext(ctx, `
		WITH completed AS (
			SELECT automation, status, started_at, COALESCE(error, '') AS error,
			       ROW_NUMBER() OVER (PARTITION BY automation ORDER BY id DESC) AS rn
			FROM runs
			WHERE status IN ('ok','failed') AND started_at >= ?
		)
		SELECT automation, status, started_at, error
		FROM completed WHERE rn <= ? ORDER BY automation, rn;`, since, window)
	if err != nil {
		return nil, fmt.Errorf("automation outcomes: recent: %w", err)
	}
	for rows.Next() {
		var name, status, started, errText string
		if err := rows.Scan(&name, &status, &started, &errText); err != nil {
			_ = rows.Close()
			return nil, err
		}
		o := byName[name]
		if o == nil {
			continue
		}
		o.RecentCompleted++
		if status == RunFailed {
			o.RecentFailed++
			if o.LastFailedAt == "" {
				o.LastFailedAt, o.LastError = started, errText
			}
		}
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}

	out := make([]AutomationOutcome, 0, len(order))
	for _, name := range order {
		out = append(out, *byName[name])
	}
	return out, nil
}

// closeRows closes rows and returns the iteration error, if any.
func closeRows(rows *sql.Rows) error {
	err := rows.Err()
	if cerr := rows.Close(); err == nil {
		err = cerr
	}
	return err
}
