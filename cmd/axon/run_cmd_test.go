package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// useFakeOllama points the config's embeddings host at a local server that
// answers /api/embed with one 768-dim vector per input, so a run can embed
// without a real Ollama. writeTempConfig deliberately uses an unreachable host.
func useFakeOllama(t *testing.T, cfgPath string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		vecs := make([][]float32, len(in.Input))
		for i := range vecs {
			vecs[i] = make([]float32, 768)
			vecs[i][i%768] = 1
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"embeddings": vecs})
	}))
	t.Cleanup(srv.Close)
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	const unreachable = "http://127.0.0.1:1"
	if !strings.Contains(string(raw), unreachable) {
		t.Fatalf("test config no longer uses %s as the embeddings host", unreachable)
	}
	if err := os.WriteFile(cfgPath, []byte(strings.ReplaceAll(string(raw), unreachable, srv.URL)), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRunKnowledgeReindexSkipsSecondTime(t *testing.T) {
	dir := t.TempDir()
	cfgPath := writeTempConfig(t, dir)
	useFakeOllama(t, cfgPath)
	if _, err := run(t, "init", "--config", cfgPath); err != nil {
		t.Fatalf("init: %v", err)
	}

	// First run reindexes (vault changed since the empty baseline).
	out, err := run(t, "run", "knowledge-reindex", "--config", cfgPath)
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	if !strings.Contains(out, "knowledge-reindex") {
		t.Errorf("unexpected output:\n%s", out)
	}

	// Second run: nothing changed → skip, no model call (S3).
	out, err = run(t, "run", "knowledge-reindex", "--config", cfgPath)
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	if !strings.Contains(out, "skipped") {
		t.Errorf("second reindex should skip:\n%s", out)
	}
}

// With the embeddings provider unreachable the run must fail and say why,
// not report success over an index that has no vectors — and it must not then
// be skipped as "unchanged" while the chunks are still waiting.
func TestRunKnowledgeReindexFailsWhenEmbeddingsUnreachable(t *testing.T) {
	dir := t.TempDir()
	cfgPath := writeTempConfig(t, dir) // embeddings host is unreachable
	if _, err := run(t, "init", "--config", cfgPath); err != nil {
		t.Fatalf("init: %v", err)
	}
	for attempt := 1; attempt <= 2; attempt++ {
		out, err := run(t, "run", "knowledge-reindex", "--config", cfgPath)
		if err == nil {
			t.Fatalf("attempt %d: run succeeded with no embeddings provider:\n%s", attempt, out)
		}
		if !strings.Contains(err.Error(), "semantic index is incomplete") || !strings.Contains(err.Error(), "connection refused") {
			t.Errorf("attempt %d: error = %q, want the incomplete-index message with the provider's cause", attempt, err)
		}
	}
}

func TestRunContextExportWritesSnapshot(t *testing.T) {
	dir := t.TempDir()
	cfgPath := writeTempConfig(t, dir)
	if _, err := run(t, "init", "--config", cfgPath); err != nil {
		t.Fatalf("init: %v", err)
	}
	out, err := run(t, "run", "context-export", "--config", cfgPath)
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	if !strings.Contains(out, "exported snapshot") {
		t.Errorf("expected export confirmation:\n%s", out)
	}
}

func TestRunUnknownAutomationErrors(t *testing.T) {
	dir := t.TempDir()
	cfgPath := writeTempConfig(t, dir)
	if _, err := run(t, "init", "--config", cfgPath); err != nil {
		t.Fatalf("init: %v", err)
	}
	if _, err := run(t, "run", "does-not-exist", "--config", cfgPath); err == nil {
		t.Error("expected error for unknown automation")
	}
}

func TestRunRespectsPolicyAllowlist(t *testing.T) {
	dir := t.TempDir()
	// Start from the standard config, then restrict the allow-list.
	base := writeTempConfig(t, dir) // writes axon.config.yaml and returns its path
	raw, err := os.ReadFile(base)
	if err != nil {
		t.Fatal(err)
	}
	restricted := strings.Replace(string(raw), `allowed_automations: ["*"]`, `allowed_automations: ["heartbeat"]`, 1)
	cfgPath := filepath.Join(dir, "restricted.yaml")
	if err := os.WriteFile(cfgPath, []byte(restricted), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := run(t, "init", "--config", cfgPath); err != nil {
		t.Fatalf("init: %v", err)
	}
	if _, err := run(t, "run", "compaction", "--config", cfgPath); err == nil {
		t.Error("expected policy refusal for a non-allowed automation")
	}
}
