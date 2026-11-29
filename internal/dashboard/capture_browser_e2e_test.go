package dashboard

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestCapturePageInARealBrowser runs the served pages' JavaScript in a
// headless browser, which the Go tests above cannot do: they only read the
// page source. It proves the three outcomes that matter end to end — a
// capture link with no token writes nothing, one with the wrong token writes
// nothing, and the bookmarklet from the setup page works.
//
// Opt-in: set AXON_E2E_BROWSER to a Chromium-family binary, e.g.
//
//	AXON_E2E_BROWSER="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" go test ./internal/dashboard -run RealBrowser
func TestCapturePageInARealBrowser(t *testing.T) {
	browser := os.Getenv("AXON_E2E_BROWSER")
	if browser == "" {
		t.Skip("set AXON_E2E_BROWSER to a Chromium-family binary to run")
	}
	srv, v := tokenCaptureServer(t, testCaptureToken)

	dump := func(url string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, browser, "--headless=new", "--disable-gpu", "--no-first-run",
			"--user-data-dir="+t.TempDir(), "--virtual-time-budget=4000", "--dump-dom", url).Output()
		if err != nil {
			t.Fatalf("browser: %v", err)
		}
		return string(out)
	}
	payload := "u=https%3A%2F%2Fexample.com%2Farticle&t=An%20article&s=selected%20text"

	// What any website can do: send the browser here with a payload.
	if dom := dump(srv.URL + "/capture#" + payload); !strings.Contains(dom, "carries no token") {
		t.Errorf("tokenless link: page did not refuse. DOM:\n%s", dom)
	}
	if dom := dump(srv.URL + "/capture#k=" + strings.Repeat("a", 64) + "&" + payload); !strings.Contains(dom, "did not accept") {
		t.Errorf("wrong token: page did not report the refusal. DOM:\n%s", dom)
	}
	if n := inboxCount(t, v); n != 0 {
		t.Fatalf("%d note(s) written by links without a valid token", n)
	}

	// The setup page builds a bookmarklet for this origin with the token in it.
	setup := dump(srv.URL + "/capture/setup")
	wantPrefix := "javascript:(function(){window.open('" + srv.URL + "/capture#k=" + testCaptureToken + "&amp;u='"
	if !strings.Contains(setup, wantPrefix) {
		t.Errorf("setup page bookmarklet does not start with %q. DOM:\n%s", wantPrefix, setup)
	}

	// What that bookmarklet opens.
	dom := dump(srv.URL + "/capture#k=" + testCaptureToken + "&" + payload)
	if !strings.Contains(dom, "Captured ✓") {
		t.Fatalf("valid token: capture did not succeed. DOM:\n%s", dom)
	}
	entries, _ := os.ReadDir(filepath.Join(v.Root(), "00-Inbox"))
	if len(entries) != 1 {
		t.Fatalf("inbox has %d notes after one valid capture, want 1", len(entries))
	}
	note, _ := os.ReadFile(filepath.Join(v.Root(), "00-Inbox", entries[0].Name()))
	for _, want := range []string{"https://example.com/article", "# An article", "selected text"} {
		if !strings.Contains(string(note), want) {
			t.Errorf("captured note missing %q:\n%s", want, note)
		}
	}
}
