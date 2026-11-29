package core

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jandro-es/axon/internal/config"
)

// queueVault writes a review queue into a temp vault and returns its paths.
func queueVault(t *testing.T, queue string) config.ResolvedPaths {
	t.Helper()
	root := t.TempDir()
	if queue != "" {
		if err := os.MkdirAll(filepath.Join(root, ".axon"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, ".axon", "review-queue.md"), []byte(queue), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return config.ResolvedPaths{VaultPath: root}
}

// section renders one queue section with n pending link proposals.
func section(title string, n int, mark string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "\n## %s\n", title)
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "- [%s] pair [[a%d]] ↔ [[b%d]] (0.81)\n", mark, i, i)
	}
	return b.String()
}

func dashProfile() config.Profile {
	return config.Profile{Dashboard: config.DashboardConfig{Host: "127.0.0.1", Port: 7777}}
}

// outcomeNow is 2026-11-29; 2026-10-20 is 40 days earlier.
func TestReviewQueueCheck(t *testing.T) {
	old := "Link suggestions (2026-10-20 00:11)"
	older := "Link suggestions (2026-08-19 00:11)"
	recent := "Resurfaced connections (2026-11-23 07:00)"
	cases := []struct {
		name   string
		queue  string
		want   CheckStatus
		detail []string
		fix    string
	}{
		{"no queue file", "", StatusOK, []string{"nothing waiting"}, ""},
		{"everything resolved", section(old, 12, "x"), StatusOK, []string{"nothing waiting"}, ""},
		{"a fresh queue", section(recent, 5, " "), StatusOK, []string{"5 waiting", "2026-11-23"}, ""},
		{"a few old items are not a backlog", section(old, 9, " "), StatusOK, []string{"9 waiting"}, ""},
		{"a backlog", section(older, 2, " ") + section(old, 10, " ") + section(recent, 3, " "), StatusWarn,
			[]string{"15 items waiting", "12 for more than 30 days", "oldest 2026-08-19"}, "http://127.0.0.1:7777"},
		{"resolved items do not count", section(old, 12, "x") + section(old, 4, " "), StatusOK, []string{"4 waiting"}, ""},
		{"an undated section is pending but never stale", section("Notes to self", 30, " "), StatusOK, []string{"30 waiting"}, ""},
		{"date-only section headers are read too", section("Self-check (2026-10-01)", 10, " "), StatusWarn,
			[]string{"10 for more than 30 days", "oldest 2026-10-01"}, "http://127.0.0.1:7777"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := reviewQueueCheck(dashProfile(), queueVault(t, tc.queue), outcomeNow)
			if c.Name != "review-queue" {
				t.Errorf("name = %q, want review-queue", c.Name)
			}
			if c.Status != tc.want {
				t.Errorf("status = %q, want %q (detail: %s)", c.Status, tc.want, c.Detail)
			}
			for _, want := range tc.detail {
				if !strings.Contains(c.Detail, want) {
					t.Errorf("detail = %q, want it to contain %q", c.Detail, want)
				}
			}
			if c.Fix != tc.fix {
				t.Errorf("fix = %q, want %q", c.Fix, tc.fix)
			}
		})
	}
}

func TestReviewQueueCheckWithoutVault(t *testing.T) {
	c := reviewQueueCheck(dashProfile(), config.ResolvedPaths{}, outcomeNow)
	if c.Status != StatusOK || c.Fix != "" {
		t.Errorf("check = %+v, want ok with no fix when no vault is configured", c)
	}
}

func TestDoctorIncludesReviewQueue(t *testing.T) {
	withStubs(t, map[string]string{}, nil)
	paths := queueVault(t, section("Link suggestions (2020-01-01 00:00)", 10, " "))
	p := dashProfile()
	p.Claude = config.ClaudeConfig{AuthMode: "subscription"}
	p.VaultPath = paths.VaultPath
	p.DataDir = t.TempDir()
	cfg := &config.Config{ActiveProfile: "p", Profiles: map[string]config.Profile{"p": p}}

	c, ok := findCheck(Doctor(cfg, "p"), "review-queue")
	if !ok || c.Status != StatusWarn {
		t.Fatalf("doctor check = %+v (found %v), want a warn for the stale queue", c, ok)
	}
}
