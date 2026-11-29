package dashboard

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"strings"
	"time"

	"github.com/jandro-es/axon/internal/events"
)

// inboxDir is where captured notes land; the capture automation ingests from
// here on its next tick (mirrors internal/automations/capture.go).
const inboxDir = "00-Inbox"

// handleCapture writes a captured URL/selection into 00-Inbox/ as a plain
// Markdown note (ADR-024). It makes no model call — the capture automation's
// existing egress-policied path handles any eventual fetch. Guarded like the
// review/ask actions (loopback + Host guard + JSON content type + a custom
// header that forces a CORS preflight no cross-origin page can pass) and gated
// by dashboard.capture_enabled.
//
// The X-Axon-Capture header also says who is calling, because the two callers
// need different proof:
//
//   - "1" — a native client (the Companion share extension, a script). A web
//     page cannot send this cross-origin, so the header is the proof.
//   - "bookmarklet" — AXON's own /capture page, relaying a payload from its
//     URL hash. That page is same-origin, so the header proves nothing: any
//     site can navigate a browser to /capture#u=… and have the page post for
//     it. This path therefore requires the install's capture token, which only
//     the user's bookmarklet carries.
func (s *Server) handleCapture(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.CaptureEnabled || s.cfg.Vault == nil {
		http.Error(w, "capture is disabled for this profile", http.StatusNotFound)
		return
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	switch r.Header.Get("X-Axon-Capture") {
	case "1":
	case "bookmarklet":
		if !s.captureTokenOK(r.Header.Get("X-Axon-Capture-Token")) {
			http.Error(w, "capture token missing or not valid for this install", http.StatusForbidden)
			return
		}
	default:
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var in struct {
		URL   string `json:"url"`
		Title string `json:"title"`
		Text  string `json:"text"`
	}
	// 16 KB: a selection can be a paragraph.
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&in); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	in.URL, in.Title, in.Text = strings.TrimSpace(in.URL), strings.TrimSpace(in.Title), strings.TrimSpace(in.Text)
	if in.URL == "" && in.Title == "" && in.Text == "" {
		http.Error(w, "nothing to capture", http.StatusBadRequest)
		return
	}

	now := time.Now().UTC()
	body := captureBody(in.URL, in.Title, in.Text, now)
	rel, err := s.writeCapture(body, now)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if s.cfg.Bus != nil {
		s.cfg.Bus.Publish(events.Event{
			Level: events.LevelInfo, Kind: "capture.received",
			Message: "captured: " + captureLabel(in.URL, in.Title),
			Data:    map[string]any{"profile": s.cfg.Profile, "path": rel},
		})
	}
	writeJSON(w, map[string]any{"ok": true, "path": rel})
}

// writeCapture writes the note to 00-Inbox/capture-<UTC ms>.md, retrying once
// with a suffix on the vanishingly rare collision (Create never overwrites).
func (s *Server) writeCapture(body string, now time.Time) (string, error) {
	stamp := now.Format("20060102-150405.000")
	rel := fmt.Sprintf("%s/capture-%s.md", inboxDir, stamp)
	created, err := s.cfg.Vault.Create(rel, body)
	if err != nil {
		return "", err
	}
	if !created {
		rel = fmt.Sprintf("%s/capture-%s-1.md", inboxDir, stamp)
		if _, err := s.cfg.Vault.Create(rel, body); err != nil {
			return "", err
		}
	}
	return rel, nil
}

// captureBody builds the note: the URL on its own first line (so the capture
// automation's captureURLLine regex matches it), then an H1 and any text.
func captureBody(url, title, text string, now time.Time) string {
	var b strings.Builder
	if url != "" {
		b.WriteString(url)
		b.WriteString("\n\n")
	}
	h1 := title
	if h1 == "" {
		h1 = "Captured note"
	}
	b.WriteString("# ")
	b.WriteString(h1)
	b.WriteString("\n")
	if text != "" {
		b.WriteString("\n")
		b.WriteString(text)
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "\n<!-- captured %s via /api/capture -->\n", now.Format(time.RFC3339))
	return b.String()
}

func captureLabel(url, title string) string {
	if title != "" {
		return title
	}
	if url != "" {
		return url
	}
	return "note"
}

// handleCapturePage serves the same-origin capture page (ADR-024). The
// bookmarklet opens this URL with the payload and the install's capture token
// in location.hash; the page's JS relays them to /api/capture.
//
// The page is same-origin with the dashboard, so its POST always passes the
// header guard — which is exactly why it must not be trusted on its own: any
// site can navigate here with a hash of its choosing. The page holds no
// secret; it forwards the token it was given and the server decides.
func (s *Server) handleCapturePage(w http.ResponseWriter, _ *http.Request) {
	if !s.cfg.CaptureEnabled || s.cfg.Vault == nil {
		http.Error(w, "capture is disabled for this profile", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	_, _ = w.Write([]byte(capturePageHTML))
}

// capturePageHTML is a self-contained page: no external assets, no inline
// interpolation of request data (the payload comes from location.hash at
// runtime and is treated as data, never executed — NFR-05). The hash is
// dropped from the address bar as soon as it is read, so the token and the
// captured text do not sit in the tab's URL or its history entry.
const capturePageHTML = `<!doctype html><meta charset="utf-8">
<title>AXON capture</title>
<meta name="viewport" content="width=device-width,initial-scale=1">
<style>body{font:15px system-ui;margin:3rem auto;max-width:32rem;color:#222;background:#fafafa;text-align:center}
.ok{color:#137333}.err{color:#c5221f;white-space:pre-wrap;text-align:left}</style>
<h1>AXON capture</h1>
<p id="status">Capturing…</p>
<p id="setup" hidden><a href="/capture/setup">Get the current bookmarklet</a></p>
<script>
(function () {
  var status = document.getElementById('status');
  var h = new URLSearchParams((location.hash || '').replace(/^#/, ''));
  var payload = { url: h.get('u') || '', title: h.get('t') || '', text: h.get('s') || '' };
  var token = h.get('k') || '';
  try { history.replaceState(null, '', location.pathname); } catch (e) {}
  function fail(message, offerSetup) {
    status.className = 'err'; status.textContent = message;
    if (offerSetup) document.getElementById('setup').hidden = false;
  }
  if (!payload.url && !payload.title && !payload.text) { fail('Nothing to capture.', true); return; }
  if (!token) {
    fail('This capture link carries no token, so AXON will not act on it. If you clicked your AXON bookmarklet, it is from an older version: replace it with the current one.', true);
    return;
  }
  fetch('/api/capture', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-Axon-Capture': 'bookmarklet', 'X-Axon-Capture-Token': token },
    body: JSON.stringify(payload)
  }).then(function (r) {
    if (r.ok) return r.json();
    if (r.status === 403) { var e = new Error('AXON did not accept this bookmarklet\'s token. Replace the bookmarklet with the current one.'); e.setup = true; throw e; }
    return r.text().then(function (t) { throw new Error(t || ('HTTP ' + r.status)); });
  }).then(function (j) {
    status.className = 'ok'; status.textContent = 'Captured ✓ ' + (j.path || '');
    setTimeout(function () { window.close(); }, 800);
  }).catch(function (e) {
    fail('Capture failed: ' + e.message, !!e.setup);
  });
})();
</script>`

// handleCaptureSetup serves the page a user installs the bookmarklet from: it
// is the one place the capture token is shown. Reaching it proves nothing
// about the visitor and does not need to — another site can send a browser
// here but cannot read the response (no CORS headers, no framing, and the Host
// guard defeats DNS rebinding), so only the person at the keyboard sees it.
func (s *Server) handleCaptureSetup(w http.ResponseWriter, _ *http.Request) {
	if !s.cfg.CaptureEnabled || s.cfg.Vault == nil {
		http.Error(w, "capture is disabled for this profile", http.StatusNotFound)
		return
	}
	if s.cfg.CaptureToken == "" {
		http.Error(w, "the capture token could not be created for this profile, so bookmarklet capture is off — check that the data directory is writable and restart the daemon", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	_ = captureSetupTmpl.Execute(w, struct{ Token string }{s.cfg.CaptureToken})
}

// captureSetupTmpl builds the bookmarklet in the browser from the page's own
// origin, so it matches whatever host and port the user reached the dashboard
// on. html/template escapes the token for its JavaScript string context.
var captureSetupTmpl = template.Must(template.New("capture-setup").Parse(`<!doctype html><meta charset="utf-8">
<title>AXON capture — bookmarklet</title>
<meta name="viewport" content="width=device-width,initial-scale=1">
<style>body{font:15px/1.5 system-ui;margin:3rem auto;max-width:38rem;padding:0 1rem;color:#222;background:#fafafa}
a.bm{display:inline-block;padding:.5rem .9rem;border:1px solid #888;border-radius:6px;text-decoration:none;color:#222;background:#fff}
textarea{width:100%;height:7rem;font:12px ui-monospace,monospace}small{color:#555}</style>
<h1>AXON capture bookmarklet</h1>
<p>Drag this to your bookmarks bar. Clicking it on any page sends the page's address, title and your selected text to your AXON inbox.</p>
<p><a class="bm" id="bm" href="#">Capture to AXON</a></p>
<p>Or create a bookmark by hand and paste this as its address:</p>
<textarea id="code" readonly></textarea>
<p><small>The bookmarklet contains a token unique to this install; AXON ignores capture links without it, so a web page cannot write to your inbox by itself. A page you click the bookmarklet on can see the token, so only use it on pages you mean to capture. To replace the token, delete the <code>capture-token</code> file in the profile's data directory, restart AXON, and install the bookmarklet again from this page.</small></p>
<script>
(function () {
  var token = {{.Token}};
  var code = "javascript:(function(){window.open('" + location.origin + "/capture#k=" + token +
    "&u='+encodeURIComponent(location.href)+'&t='+encodeURIComponent(document.title)+'&s='+encodeURIComponent((''+getSelection()).slice(0,2000)));})()";
  document.getElementById('bm').href = code;
  document.getElementById('code').value = code;
})();
</script>`))
