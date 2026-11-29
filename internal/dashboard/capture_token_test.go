package dashboard

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jandro-es/axon/internal/events"
	"github.com/jandro-es/axon/internal/vault"
)

const testCaptureToken = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func tokenCaptureServer(t *testing.T, token string) (*httptest.Server, *vault.FS) {
	t.Helper()
	v := vault.NewFS(t.TempDir())
	s := New(Config{Profile: "test", Vault: v, Bus: events.NewBus(), CaptureEnabled: true, CaptureToken: token})
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	return srv, v
}

// postAs sends a capture the way a given client does: source is the
// X-Axon-Capture value, token the X-Axon-Capture-Token value ("" = absent).
func postAs(t *testing.T, base, source, token string) *http.Response {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"url": "https://example.com/a", "title": "A"})
	req, _ := http.NewRequest("POST", base+"/api/capture", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if source != "" {
		req.Header.Set("X-Axon-Capture", source)
	}
	if token != "" {
		req.Header.Set("X-Axon-Capture-Token", token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	return res
}

func inboxCount(t *testing.T, v *vault.FS) int {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(v.Root(), "00-Inbox"))
	if err != nil {
		return 0
	}
	return len(entries)
}

// The /capture page makes a same-origin POST on behalf of whoever navigated to
// it, so any website could write into the vault by sending a browser to
// /capture#u=…. A capture arriving through that page must now prove it came
// from the user's own bookmarklet by carrying the install's token.
func TestBookmarkletCaptureRequiresTheInstallToken(t *testing.T) {
	srv, v := tokenCaptureServer(t, testCaptureToken)

	for name, token := range map[string]string{
		"no token":           "",
		"wrong token":        strings.Repeat("f", 64),
		"a prefix of it":     testCaptureToken[:32],
		"right token padded": testCaptureToken + "0",
	} {
		if res := postAs(t, srv.URL, "bookmarklet", token); res.StatusCode != http.StatusForbidden {
			t.Errorf("%s: status = %d, want 403", name, res.StatusCode)
		}
	}
	if n := inboxCount(t, v); n != 0 {
		t.Fatalf("%d note(s) were written by refused captures", n)
	}

	if res := postAs(t, srv.URL, "bookmarklet", testCaptureToken); res.StatusCode != http.StatusOK {
		t.Fatalf("right token: status = %d, want 200", res.StatusCode)
	}
	if n := inboxCount(t, v); n != 1 {
		t.Fatalf("inbox has %d notes after one valid capture, want 1", n)
	}
}

// With no token configured the bookmarklet path is closed, not open.
func TestBookmarkletCaptureFailsClosedWithoutAConfiguredToken(t *testing.T) {
	srv, v := tokenCaptureServer(t, "")
	for _, token := range []string{"", "anything"} {
		if res := postAs(t, srv.URL, "bookmarklet", token); res.StatusCode != http.StatusForbidden {
			t.Errorf("token %q: status = %d, want 403", token, res.StatusCode)
		}
	}
	if n := inboxCount(t, v); n != 0 {
		t.Errorf("%d note(s) written with no token configured", n)
	}
}

// Native clients (the Companion share extension, apps/companion/CONTRACT.md)
// send X-Axon-Capture: 1. A web page cannot forge that cross-origin — the
// custom header forces a preflight the server never answers — so that path
// keeps working without a token.
func TestNativeCaptureStillNeedsNoToken(t *testing.T) {
	srv, v := tokenCaptureServer(t, testCaptureToken)
	if res := postAs(t, srv.URL, "1", ""); res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	if n := inboxCount(t, v); n != 1 {
		t.Errorf("inbox has %d notes, want 1", n)
	}
	if res := postAs(t, srv.URL, "", ""); res.StatusCode != http.StatusForbidden {
		t.Errorf("no source header: status = %d, want 403", res.StatusCode)
	}
}

// The served page is the only browser caller. It must identify itself as the
// bookmarklet path and pass the hash's token along — never the tokenless
// native value, which would reopen the hole.
func TestCapturePageUsesTheTokenPath(t *testing.T) {
	srv, _ := tokenCaptureServer(t, testCaptureToken)
	res, err := http.Get(srv.URL + "/capture")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	page := string(raw)
	for _, want := range []string{"'X-Axon-Capture': 'bookmarklet'", "'X-Axon-Capture-Token'", "h.get('k')", "/capture/setup"} {
		if !strings.Contains(page, want) {
			t.Errorf("capture page missing %q", want)
		}
	}
	if regexp.MustCompile(`'X-Axon-Capture':\s*'1'`).MatchString(page) {
		t.Error("capture page still sends the tokenless native header")
	}
	if strings.Contains(page, testCaptureToken) {
		t.Error("the capture page itself must not contain the token")
	}
}

// The setup page is where the user gets a bookmarklet that carries the token.
func TestCaptureSetupPageCarriesTheToken(t *testing.T) {
	srv, _ := tokenCaptureServer(t, testCaptureToken)
	res, err := http.Get(srv.URL + "/capture/setup")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	if cc := res.Header.Get("Cache-Control"); !strings.Contains(cc, "no-store") {
		t.Errorf("Cache-Control = %q, want no-store (the page holds a secret)", cc)
	}
	raw, _ := io.ReadAll(res.Body)
	if !strings.Contains(string(raw), testCaptureToken) || !strings.Contains(string(raw), "javascript:") {
		t.Errorf("setup page does not offer a bookmarklet with the token")
	}
}

func TestCaptureSetupPageUnavailable(t *testing.T) {
	// No token configured: say so rather than hand out a bookmarklet that cannot work.
	srv, _ := tokenCaptureServer(t, "")
	res, err := http.Get(srv.URL + "/capture/setup")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("no token: status = %d, want 503", res.StatusCode)
	}
	// Capture disabled: the page does not exist.
	off, _, _ := captureTestServer(t, false)
	res, err = http.Get(off.URL + "/capture/setup")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Errorf("capture disabled: status = %d, want 404", res.StatusCode)
	}
}

// No dashboard response may be framed by another site: the Review tab's
// Accept buttons and the capture page are both clickjacking targets.
func TestEveryResponseForbidsFraming(t *testing.T) {
	srv, _ := tokenCaptureServer(t, testCaptureToken)
	for _, path := range []string{"/", "/health", "/capture", "/capture/setup", "/api/review", "/no-such-page"} {
		res, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if csp := res.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors 'none'") {
			t.Errorf("%s: Content-Security-Policy = %q, want frame-ancestors 'none'", path, csp)
		}
		if xfo := res.Header.Get("X-Frame-Options"); xfo != "DENY" {
			t.Errorf("%s: X-Frame-Options = %q, want DENY", path, xfo)
		}
	}
	// Including the refusals: a forbidden-host response is still a response.
	req, _ := http.NewRequest("GET", srv.URL+"/health", nil)
	req.Host = "evil.example"
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden || !strings.Contains(res.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Errorf("forbidden-host response: status %d, CSP %q", res.StatusCode, res.Header.Get("Content-Security-Policy"))
	}
}

func TestLoadOrCreateCaptureToken(t *testing.T) {
	dir := t.TempDir()
	tok, err := LoadOrCreateCaptureToken(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(tok) {
		t.Fatalf("token = %q, want 64 hex characters", tok)
	}
	info, err := os.Stat(filepath.Join(dir, "capture-token"))
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("token file mode = %o, want 600", perm)
	}
	again, err := LoadOrCreateCaptureToken(dir)
	if err != nil || again != tok {
		t.Errorf("second load = %q, %v; want the same token (a restart must not break installed bookmarklets)", again, err)
	}
	other, _ := LoadOrCreateCaptureToken(t.TempDir())
	if other == tok {
		t.Error("two installs got the same token")
	}
	// A damaged file is replaced, not trusted and not fatal.
	if err := os.WriteFile(filepath.Join(dir, "capture-token"), []byte("short\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	healed, err := LoadOrCreateCaptureToken(dir)
	if err != nil || !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(healed) {
		t.Errorf("damaged token file: got %q, %v; want a fresh valid token", healed, err)
	}
}
