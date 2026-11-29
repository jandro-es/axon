package core

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jandro-es/axon/internal/config"
	"github.com/jandro-es/axon/internal/db"
)

// coverageDB builds an on-disk database with `total` chunks, the first
// `embedded` of which have a stored vector.
func coverageDB(t *testing.T, total, embedded int) config.ResolvedPaths {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "db.sqlite")
	d, err := db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Migrate(d); err != nil {
		t.Fatal(err)
	}
	seedPendingChunks(t, d, total)
	for id := 1; id <= embedded; id++ {
		if err := db.UpsertChunkVector(context.Background(), d, int64(id), "m", []float32{1, 0, 0, 0}); err != nil {
			t.Fatal(err)
		}
	}
	_ = d.Close()
	return config.ResolvedPaths{DBPath: dbPath}
}

// doctor said "OK" on an install where 77% of chunks had no vector, because it
// only checked that Ollama was installed. This check looks at the outcome.
func TestEmbeddingCoverageCheck(t *testing.T) {
	cases := []struct {
		name            string
		total, embedded int
		want            CheckStatus
		detail          string // substring the detail must contain
		fix             string
	}{
		{"no chunks yet", 0, 0, StatusOK, "no chunks", ""},
		{"fully embedded", 100, 100, StatusOK, "all 100 chunks", ""},
		{"a few pending is normal between runs", 100, 95, StatusOK, "5 awaiting", ""},
		{"exactly at the floor", 100, 90, StatusOK, "10 awaiting", ""},
		{"just under the floor", 100, 89, StatusWarn, "89 of 100", "axon run knowledge-reindex"},
		{"the stalled index", 4728, 1096, StatusWarn, "1096 of 4728", "axon run knowledge-reindex"},
		{"nothing embedded", 50, 0, StatusWarn, "0 of 50", "axon run knowledge-reindex"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := embeddingCoverageCheck(coverageDB(t, tc.total, tc.embedded))
			if c.Name != "embedding-coverage" {
				t.Errorf("name = %q, want embedding-coverage", c.Name)
			}
			if c.Status != tc.want {
				t.Errorf("status = %q, want %q (detail: %s)", c.Status, tc.want, c.Detail)
			}
			if !strings.Contains(c.Detail, tc.detail) {
				t.Errorf("detail = %q, want it to contain %q", c.Detail, tc.detail)
			}
			if c.Fix != tc.fix {
				t.Errorf("fix = %q, want %q", c.Fix, tc.fix)
			}
		})
	}
}

// A profile that has never been indexed must not make doctor warn.
func TestEmbeddingCoverageCheckWithoutDatabase(t *testing.T) {
	c := embeddingCoverageCheck(config.ResolvedPaths{DBPath: filepath.Join(t.TempDir(), "absent.sqlite")})
	if c.Status != StatusOK || c.Fix != "" {
		t.Errorf("check = %+v, want ok with no fix when there is no database", c)
	}
}

// The check has to be part of the report doctor and self-check actually build.
func TestDoctorIncludesEmbeddingCoverage(t *testing.T) {
	withStubs(t, map[string]string{}, nil)
	paths := coverageDB(t, 10, 0)
	cfg := &config.Config{ActiveProfile: "p", Profiles: map[string]config.Profile{
		"p": {Claude: config.ClaudeConfig{AuthMode: "subscription"}, DataDir: filepath.Dir(paths.DBPath)},
	}}
	c, ok := findCheck(Doctor(cfg, "p"), "embedding-coverage")
	if !ok {
		t.Fatal("doctor report has no embedding-coverage check")
	}
	if c.Status != StatusWarn {
		t.Errorf("status = %q, want warn for a database with 0 of 10 chunks embedded", c.Status)
	}
}
