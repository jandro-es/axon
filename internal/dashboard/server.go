// Package dashboard is AXON's local operational observability surface (Component
// 09): a localhost-bound HTTP server that serves the embedded SPA, exposes a
// small REST API over the derived DB read-layer, and streams the live event bus
// over SSE. It holds no secrets and binds to loopback only (FR-63). It never
// calls Claude and never free-form writes; the only mutations are review-queue
// resolutions applied through the vault's wikilink-safe ops (ADR-020).
package dashboard

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/jandro-es/axon/internal/ask"
	"github.com/jandro-es/axon/internal/config"
	"github.com/jandro-es/axon/internal/db"
	"github.com/jandro-es/axon/internal/events"
	"github.com/jandro-es/axon/internal/review"
	"github.com/jandro-es/axon/internal/search"
	"github.com/jandro-es/axon/internal/tokens"
	"github.com/jandro-es/axon/internal/vault"
)

// Config configures the dashboard server.
type Config struct {
	Profile string
	Host    string // default 127.0.0.1
	Port    int    // default 7777
	DB      *sql.DB
	Manager tokens.Manager // for the usage view (matches `axon status`)
	Bus     *events.Bus    // live event stream
	Static  fs.FS          // embedded SPA assets (nil -> minimal built-in page)
	// Health optionally supplies extra health detail (e.g. Ollama reachability).
	Health func(ctx context.Context) map[string]any
	// Vault enables the Review tab's accept/dismiss actions (ADR-020). nil
	// disables the review endpoints (read-only deployments).
	Vault *vault.FS
	// Searcher + Retrieval + AskEnabled power the Ask panel (ADR-023). A nil
	// Searcher or AskEnabled=false disables POST /api/ask (404).
	Searcher   *search.Searcher
	Retrieval  config.RetrievalConfig
	AskEnabled bool
	// CaptureEnabled + Vault power POST /api/capture and GET /capture (ADR-024).
	// A nil Vault or CaptureEnabled=false disables both (404).
	CaptureEnabled bool
	// CaptureToken is the per-install secret a bookmarklet capture must carry
	// (LoadOrCreateCaptureToken). Empty closes the bookmarklet path; native
	// clients are unaffected. See handleCapture.
	CaptureToken string
	// RelatedEnabled + Searcher power GET /api/related (R8/FR-150). A nil
	// Searcher or RelatedEnabled=false disables it (404). Zero model calls.
	RelatedEnabled bool
	// ActionsEnabled powers GET /api/actions + POST /api/actions/complete + the
	// Actions tab (1.2.5 T3). Default-ON via config; false disables (404).
	ActionsEnabled bool
	// SearchEnabled + Searcher power GET /api/search (FR-198). A nil Searcher
	// or SearchEnabled=false disables it (404). Zero generative spend.
	SearchEnabled bool
}

// Server is the dashboard HTTP server.
type Server struct {
	cfg  Config
	addr string
}

// New constructs a dashboard server.
func New(cfg Config) *Server {
	if cfg.Host == "" {
		cfg.Host = "127.0.0.1"
	}
	if cfg.Port == 0 {
		cfg.Port = 7777
	}
	return &Server{cfg: cfg, addr: fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)}
}

// Addr returns the bound host:port.
func (s *Server) Addr() string { return s.addr }

// Handler builds the HTTP routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.HandleFunc("GET /events", s.handleSSE)
	mux.HandleFunc("GET /api/tokens", s.jsonHandler(s.dataTokens))
	mux.HandleFunc("GET /api/usage", s.jsonHandler(s.dataUsage))
	mux.HandleFunc("GET /api/runs", s.jsonHandler(s.dataRuns))
	mux.HandleFunc("GET /api/ingestion", s.jsonHandler(s.dataIngestion))
	mux.HandleFunc("GET /api/vault", s.jsonHandler(s.dataVault))
	mux.HandleFunc("GET /api/graph", s.jsonHandler(s.dataGraph))
	mux.HandleFunc("GET /api/activity", s.jsonHandler(s.dataActivity))
	mux.HandleFunc("GET /api/review", s.jsonHandler(s.dataReview))
	mux.HandleFunc("POST /api/review/action", s.handleReviewAction)
	mux.HandleFunc("POST /api/ask", s.handleAsk)
	mux.HandleFunc("POST /api/capture", s.handleCapture)
	mux.HandleFunc("GET /capture", s.handleCapturePage)
	mux.HandleFunc("GET /capture/setup", s.handleCaptureSetup)
	mux.HandleFunc("GET /api/related", s.handleRelated)
	mux.HandleFunc("GET /api/search", s.handleSearch)
	mux.HandleFunc("GET /api/actions", s.handleActions)
	mux.HandleFunc("POST /api/actions/complete", s.handleActionComplete)
	mux.HandleFunc("GET /api/export", s.handleExport)
	mux.Handle("/", s.staticHandler())
	return forbidFraming(s.guardHost(mux))
}

// forbidFraming tells browsers that no page — on any origin — may embed a
// dashboard response in a frame. The dashboard has buttons that change the
// vault (Review accept, action complete) and a page that writes to it
// (capture); framed invisibly under another site's content, a click meant for
// that site lands on them. It wraps the Host guard so refusals carry it too.
// X-Frame-Options says the same thing to browsers that predate the CSP
// directive.
func forbidFraming(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		w.Header().Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

// guardHost rejects requests whose Host header is not loopback. This defeats
// DNS-rebinding: a malicious web page the user visits cannot rebind a hostname
// to 127.0.0.1 and read the (localhost-only) dashboard API, because the browser
// still sends the attacker's Host header (FR-63 hardening).
func (s *Server) guardHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		switch host {
		case "localhost", "127.0.0.1", "::1", "[::1]":
			next.ServeHTTP(w, r)
		default:
			http.Error(w, "forbidden host", http.StatusForbidden)
		}
	})
}

// Listen binds the configured (loopback) address. It is separate from Serve so
// the daemon can fail fast on a bind error — a taken port means another daemon
// is already there — instead of discovering it inside a background goroutine.
func (s *Server) Listen() (net.Listener, error) {
	return net.Listen("tcp", s.addr)
}

// Serve serves ln until ctx is cancelled, closing ln on the way out. Every
// request's context derives from ctx (via BaseContext), so cancelling ctx
// promptly unblocks in-flight SSE handlers instead of waiting out the shutdown
// grace period.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

// ListenAndServe binds and serves in one call.
func (s *Server) ListenAndServe(ctx context.Context) error {
	ln, err := s.Listen()
	if err != nil {
		return err
	}
	return s.Serve(ctx, ln)
}

// jsonHandler wraps a data function into an HTTP handler emitting JSON.
func (s *Server) jsonHandler(fn func(ctx context.Context, r *http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := fn(r.Context(), r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, data)
	}
}

func writeJSON(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(data)
}

// --- data endpoints ---------------------------------------------------------

func (s *Server) dataTokens(ctx context.Context, r *http.Request) (any, error) {
	days := queryInt(r, "days", 30)
	since := time.Now().UTC().AddDate(0, 0, -days).Format(time.RFC3339)
	return db.TokenSeries(ctx, s.cfg.DB, since)
}

func (s *Server) dataUsage(ctx context.Context, _ *http.Request) (any, error) {
	if s.cfg.Manager == nil {
		return map[string]any{}, nil
	}
	st, err := s.cfg.Manager.Status(ctx, s.cfg.Profile)
	if err != nil {
		return nil, err
	}
	// Mirror exactly what `axon status` reports.
	return map[string]any{
		"profile":       st.Profile,
		"day_used":      st.Day.Used,
		"day_limit":     st.Day.Limit,
		"day_pct":       st.Day.Pct,
		"week_used":     st.Week.Used,
		"week_limit":    st.Week.Limit,
		"week_pct":      st.Week.Pct,
		"guard_pct":     st.GuardPct,
		"guard_paused":  st.GuardPaused,
		"guard_reason":  st.GuardReason,
		"day_cost_used": st.Day.CostUsed,
		"day_cost_cap":  st.Day.CostCap,
		"day_cost_pct":  st.Day.CostPct,
	}, nil
}

func (s *Server) dataRuns(ctx context.Context, r *http.Request) (any, error) {
	return db.RecentRuns(ctx, s.cfg.DB, queryInt(r, "limit", 100))
}

func (s *Server) dataIngestion(ctx context.Context, _ *http.Request) (any, error) {
	series, err := db.SourceSeries(ctx, s.cfg.DB)
	if err != nil {
		return nil, err
	}
	pending, err := db.PendingEmbeddings(ctx, s.cfg.DB)
	if err != nil {
		return nil, err
	}
	return map[string]any{"series": series, "embedding_queue": pending}, nil
}

func (s *Server) dataVault(ctx context.Context, _ *http.Request) (any, error) {
	stats, err := db.Stats(ctx, s.cfg.DB)
	if err != nil {
		return nil, err
	}
	growth, err := db.VaultGrowth(ctx, s.cfg.DB)
	if err != nil {
		return nil, err
	}
	return map[string]any{"stats": stats, "growth": growth}, nil
}

func (s *Server) dataGraph(ctx context.Context, r *http.Request) (any, error) {
	includeSimilar := r.URL.Query().Get("similar") == "1"
	return db.GraphData(ctx, s.cfg.DB, queryInt(r, "limit", 1000), includeSimilar)
}

func (s *Server) dataActivity(ctx context.Context, r *http.Request) (any, error) {
	return db.RecentEvents(ctx, s.cfg.DB, queryInt(r, "limit", 200))
}

func (s *Server) dataReview(ctx context.Context, _ *http.Request) (any, error) {
	if s.cfg.Vault == nil {
		return map[string]any{"items": []review.Item{}, "pending": 0}, nil
	}
	items, err := review.Load(ctx, s.cfg.Vault)
	if err != nil {
		return nil, err
	}
	pending := 0
	for _, it := range items {
		if !it.Checked {
			pending++
		}
	}
	if items == nil {
		items = []review.Item{}
	}
	return map[string]any{"items": items, "pending": pending}, nil
}

// handleReviewAction is the dashboard's only mutating endpoint (ADR-020).
// The JSON content type + custom header force a CORS preflight that no
// cross-origin page can pass (this server sends no CORS headers), on top of
// the loopback bind and Host guard.
func (s *Server) handleReviewAction(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Vault == nil {
		http.Error(w, "review actions unavailable (no vault wired)", http.StatusServiceUnavailable)
		return
	}
	if r.Header.Get("X-Axon-Review") != "1" ||
		!strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var in struct {
		ID      string `json:"id"`
		Action  string `json:"action"`
		Section string `json:"section"` // accept-section only
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	var item review.Item
	var err error
	switch in.Action {
	case "accept":
		item, err = review.Accept(r.Context(), s.cfg.Vault, in.ID)
	case "dismiss":
		item, err = review.Dismiss(r.Context(), s.cfg.Vault, in.ID)
	case "accept-section":
		s.handleReviewAcceptSection(w, r, in.Section)
		return
	default:
		http.Error(w, "action must be accept, dismiss or accept-section", http.StatusBadRequest)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if s.cfg.Bus != nil {
		s.cfg.Bus.Publish(events.Event{
			Level: events.LevelInfo, Kind: "review." + in.Action,
			Message: in.Action + ": " + item.Line,
			Data:    map[string]any{"profile": s.cfg.Profile, "id": item.ID, "kind": item.Kind},
		})
	}
	writeJSON(w, map[string]any{"item": item})
}

// handleReviewAcceptSection accepts every pending link suggestion under one
// queue section (review.AcceptSection) — the batch form of "accept", reached
// through the same guarded endpoint. A partly successful batch is a 200: the
// response says how many were applied and lists the ones that were not, which
// stay pending. It publishes ONE review.accept event for the whole batch; the
// bus drops events on a slow subscriber and notifications are rate-limited, so
// a burst of one per item would lose most of them.
func (s *Server) handleReviewAcceptSection(w http.ResponseWriter, r *http.Request, section string) {
	res, err := review.AcceptSection(r.Context(), s.cfg.Vault, section)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if s.cfg.Bus != nil && len(res.Accepted) > 0 {
		s.cfg.Bus.Publish(events.Event{
			Level: events.LevelInfo, Kind: "review.accept",
			Message: fmt.Sprintf("accept: %d link suggestion(s) in %s", len(res.Accepted), section),
			Data: map[string]any{"profile": s.cfg.Profile, "section": section,
				"accepted": len(res.Accepted), "failed": len(res.Failed)},
		})
	}
	failed := res.Failed
	if failed == nil {
		failed = []review.BatchFailure{}
	}
	writeJSON(w, map[string]any{"accepted": len(res.Accepted), "failed": failed})
}

// handleAsk answers a question over the vault, spending synthesis-tier tokens
// through the chokepoint (ADR-023) — the dashboard's first token-spending
// endpoint. Guarded identically to review actions (loopback + Host guard +
// JSON content type + X-Axon-Ask header force a CORS preflight no cross-origin
// page can pass) and gated by dashboard.ask_enabled.
func (s *Server) handleAsk(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.AskEnabled || s.cfg.Searcher == nil {
		http.Error(w, "ask is disabled for this profile", http.StatusNotFound)
		return
	}
	if r.Header.Get("X-Axon-Ask") != "1" ||
		!strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var in struct {
		Question string `json:"question"`
		TopK     int    `json:"top_k"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(in.Question) == "" {
		http.Error(w, "question required", http.StatusBadRequest)
		return
	}
	a, err := ask.Ask(r.Context(), ask.Deps{
		Searcher: s.cfg.Searcher, Manager: s.cfg.Manager,
		Config: config.Profile{Retrieval: s.cfg.Retrieval},
	}, in.Question, in.TopK)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if s.cfg.Bus != nil {
		kind := "ask.answer"
		if a.Refused {
			kind = "ask.refused"
		}
		s.cfg.Bus.Publish(events.Event{
			Level: events.LevelInfo, Kind: kind, Message: "ask: " + in.Question,
			Data: map[string]any{"profile": s.cfg.Profile, "refused": a.Refused, "conflicted": a.Conflicted, "tokens": a.Tokens},
		})
	}
	writeJSON(w, a)
}

// handleRelated serves the notes most similar to a given note — read-only,
// zero model calls (contrast handleAsk). Gated by dashboard.related_enabled and
// an X-Axon-Related header (forces a CORS preflight no cross-origin page passes),
// on top of the loopback bind + Host guard. This is also the documented loopback
// endpoint an Obsidian sidebar plugin consumes.
func (s *Server) handleRelated(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.RelatedEnabled || s.cfg.Searcher == nil {
		http.Error(w, "related is disabled for this profile", http.StatusNotFound)
		return
	}
	if r.Header.Get("X-Axon-Related") != "1" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	if path == "" {
		http.Error(w, "path required", http.StatusBadRequest)
		return
	}
	related, err := s.cfg.Searcher.Related(r.Context(), path, queryInt(r, "top_k", 0))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"related": related})
}

// handleSearch serves hybrid search to loopback clients (FR-198) — read-only,
// zero generative spend (the query embedding is the usual budget-exempt local
// call). Same boundary as handleRelated: dashboard.search_enabled +
// X-Axon-Search header on top of the loopback bind + Host guard. The
// Companion's Siri intents are the first consumer (CONTRACT.md); nothing
// about it is Companion-specific.
func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.SearchEnabled || s.cfg.Searcher == nil {
		http.Error(w, "search is disabled for this profile", http.StatusNotFound)
		return
	}
	if r.Header.Get("X-Axon-Search") != "1" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		http.Error(w, "q required", http.StatusBadRequest)
		return
	}
	hits, err := s.cfg.Searcher.Search(r.Context(), q, queryInt(r, "top_k", 8))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	out := make([]map[string]any, 0, len(hits))
	for _, h := range hits {
		out = append(out, map[string]any{"path": h.Path, "snippet": h.Snippet, "score": h.Score})
	}
	writeJSON(w, map[string]any{"hits": out})
}

func queryInt(r *http.Request, key string, def int) int {
	v := r.URL.Query().Get(key)
	if v == "" {
		return def
	}
	var n int
	if _, err := fmt.Sscanf(v, "%d", &n); err != nil || n <= 0 {
		return def
	}
	return n
}
