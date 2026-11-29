package dashboard

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jandro-es/axon/internal/events"
	"github.com/jandro-es/axon/internal/vault"
)

const batchSection = "Link suggestions (2026-08-19 00:11)"

func batchReviewServer(t *testing.T) (*httptest.Server, *vault.FS, *events.Bus) {
	t.Helper()
	v := vault.NewFS(t.TempDir())
	if err := os.MkdirAll(filepath.Join(v.Root(), ".axon"), 0o755); err != nil {
		t.Fatal(err)
	}
	queue := "## " + batchSection + "\n" +
		"- [ ] [[notes/a]] ↔ [[notes/b]] (0.81)\n" +
		"- [ ] [[notes/c]] ↔ [[notes/b]] (0.79)\n" +
		"- [ ] [[notes/gone]] ↔ [[notes/b]] (0.70)\n" +
		"\n## Inbox triage (2026-08-21 12:30)\n" +
		"- [ ] triage [[notes/c]] → 02-Areas (tags: x)\n"
	if err := os.WriteFile(filepath.Join(v.Root(), ".axon", "review-queue.md"), []byte(queue), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"a", "b", "c"} {
		if _, err := v.Create("notes/"+n+".md", "body of "+n+"\n"); err != nil {
			t.Fatal(err)
		}
	}
	bus := events.NewBus()
	t.Cleanup(bus.Close)
	srv := httptest.NewServer(New(Config{Profile: "test", Vault: v, Bus: bus}).Handler())
	t.Cleanup(srv.Close)
	return srv, v, bus
}

func postReview(t *testing.T, base string, payload map[string]string, guarded bool) *http.Response {
	t.Helper()
	body, _ := json.Marshal(payload)
	req, _ := http.NewRequest("POST", base+"/api/review/action", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if guarded {
		req.Header.Set("X-Axon-Review", "1")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	return res
}

func TestReviewAcceptSection(t *testing.T) {
	srv, v, bus := batchReviewServer(t)
	sub := bus.Subscribe()
	defer sub.Close()

	res := postReview(t, srv.URL, map[string]string{"action": "accept-section", "section": batchSection}, true)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	var out struct {
		Accepted int `json:"accepted"`
		Failed   []struct {
			ID, Line, Error string
		} `json:"failed"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out.Accepted != 2 || len(out.Failed) != 1 || !strings.Contains(out.Failed[0].Line, "notes/gone") {
		t.Fatalf("response = %+v, want 2 accepted and the missing-note suggestion reported", out)
	}
	for _, n := range []string{"a", "c"} {
		note, _ := v.Read(t.Context(), "notes/"+n+".md")
		if !strings.Contains(note.Body, "- [[notes/b]]") {
			t.Errorf("notes/%s did not get its link:\n%s", n, note.Body)
		}
	}
	if !v.Exists("notes/c.md") {
		t.Error("the triage item in another section was applied")
	}

	// One event for the batch, not one per item: the bus drops events when a
	// subscriber is slow, and notifications are rate-limited.
	var got []events.Event
	deadline := time.After(2 * time.Second)
collect:
	for {
		select {
		case ev := <-sub.C:
			if strings.HasPrefix(ev.Kind, "review.") {
				got = append(got, ev)
			}
		case <-time.After(150 * time.Millisecond):
			break collect
		case <-deadline:
			break collect
		}
	}
	if len(got) != 1 || got[0].Kind != "review.accept" || !strings.Contains(got[0].Message, "2") {
		t.Errorf("events = %+v, want a single review.accept that says how many", got)
	}
}

func TestReviewAcceptSectionRefusals(t *testing.T) {
	srv, v, _ := batchReviewServer(t)
	before, _ := os.ReadFile(filepath.Join(v.Root(), ".axon", "review-queue.md"))

	// The same guard as every other review action.
	if res := postReview(t, srv.URL, map[string]string{"action": "accept-section", "section": batchSection}, false); res.StatusCode != http.StatusForbidden {
		t.Errorf("without the header: status = %d, want 403", res.StatusCode)
	}
	for name, section := range map[string]string{
		"no section":                  "",
		"unknown section":             "Nope (2026-01-01)",
		"a section with no link kind": "Inbox triage (2026-08-21 12:30)",
	} {
		if res := postReview(t, srv.URL, map[string]string{"action": "accept-section", "section": section}, true); res.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", name, res.StatusCode)
		}
	}
	after, _ := os.ReadFile(filepath.Join(v.Root(), ".axon", "review-queue.md"))
	if string(after) != string(before) {
		t.Error("a refused request changed the queue")
	}
}
