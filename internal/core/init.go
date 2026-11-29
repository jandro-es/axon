package core

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/jandro-es/axon/internal/claudeassets"
	"github.com/jandro-es/axon/internal/config"
	"github.com/jandro-es/axon/internal/db"
	"github.com/jandro-es/axon/internal/embeddings"
	"github.com/jandro-es/axon/internal/identity"
	"github.com/jandro-es/axon/internal/ingestion"
	"github.com/jandro-es/axon/internal/scaffold"
	"github.com/jandro-es/axon/internal/ui"
	"github.com/jandro-es/axon/internal/vault"
)

// StepStatus is the outcome of one init step, rendered with a distinct glyph.
type StepStatus string

const (
	StepDone    StepStatus = "done"    // ✓ created/performed
	StepAlready StepStatus = "already" // ↻ already present, nothing to do
	StepWarn    StepStatus = "warn"    // ⚠ non-fatal issue / soft check failed
	StepFailed  StepStatus = "failed"  // ✗ blocking failure
)

// StepResult is one line in the init report.
type StepResult struct {
	Name   string     `json:"name"`
	Status StepStatus `json:"status"`
	Detail string     `json:"detail"`
}

// InitReport is the full, machine-readable result of an init run.
type InitReport struct {
	Profile string        `json:"profile"`
	Steps   []StepResult  `json:"steps"`
	Reindex ReindexResult `json:"reindex"`
	Changed bool          `json:"changed"`
	OK      bool          `json:"ok"`
}

// InitOptions configures an init run.
type InitOptions struct {
	Config      *config.Config
	ProfileName string
	Profile     config.Profile
	Out         io.Writer
	// ConfigPath / BinaryPath are absolute paths baked into the generated
	// Claude Code wiring (.mcp.json / settings.json). If BinaryPath is empty the
	// running executable's path is used.
	ConfigPath string
	BinaryPath string
	// CheckEmbeddingModel optionally overrides the Ollama reachability probe so
	// tests can run hermetically. If nil, a real short-timeout probe is used.
	CheckEmbeddingModel func(ctx context.Context, e config.EmbeddingsConfig) StepResult
	// ConvergeAppleLM compiles + probes the Apple Foundation Models helper when
	// the classify tier is "apple" (ADR-015). It is injected by cmd/axon — the
	// composer is the only place outside tokens allowed to import agent — so
	// core stays agent-free. If nil, the step degrades to a stat-only check.
	ConvergeAppleLM func(ctx context.Context, helperPath string) error
	// OnStep, when set, receives every step result in order as it completes —
	// the live-TUI hook. Plain text still streams to Out independently.
	OnStep func(StepResult)
}

// Init converges the active profile's environment: it validates inputs, runs
// prerequisite checks, creates the data dir and database, verifies the
// embedding model, scaffolds the vault, wires Claude Code (.claude/), writes
// the in-vault dashboards and builds the first index — idempotently and
// verbosely (FR-01, FR-02; docs/10 steps 1–10).
//
// No step calls Claude: init spends no tokens (the cardinal token-chokepoint
// rule is satisfied by there being no model call at all in this phase).
func Init(ctx context.Context, opts InitOptions) (InitReport, error) {
	rep := InitReport{Profile: opts.ProfileName, OK: true}
	out := opts.Out
	if out == nil {
		out = io.Discard
	}
	st := ui.For(out)
	paths := opts.Profile.Paths()

	add := func(s StepResult) {
		rep.Steps = append(rep.Steps, s)
		fmt.Fprintln(out, renderStep(st, s))
		if opts.OnStep != nil {
			opts.OnStep(s)
		}
		if s.Status == StepFailed {
			rep.OK = false
		}
	}

	fmt.Fprintf(out, "%s\n", st.Header(ui.IconWrench, fmt.Sprintf("axon init — profile %q", opts.ProfileName)))
	fmt.Fprintln(out, st.Divider(60))

	// Step 1 — Resolve profile & config (already loaded/validated by caller).
	add(StepResult{"config", StepDone, configSummary(opts.Profile, paths)})

	// Step 2 — Prerequisite checks (shared with `axon doctor`).
	for _, c := range Doctor(opts.Config, opts.ProfileName).Checks {
		add(StepResult{"check:" + c.Name, stepStatusFromCheck(c.Status), c.Detail})
	}

	// Step 3 — Data dir.
	add(dataDirStep(paths, opts.Profile))

	// Step 4 — Database (create/upgrade, run migrations).
	dbStep, sqlDB := databaseStep(paths)
	add(dbStep)
	if sqlDB == nil {
		rep.OK = false
		finish(out, st, rep)
		return rep, fmt.Errorf("init: database step failed")
	}
	defer sqlDB.Close()

	// Step 5 — Embedding model (soft check; real pull/dim-assert lands in Phase 2).
	check := opts.CheckEmbeddingModel
	if check == nil {
		check = probeEmbeddingModel
	}
	add(check(ctx, opts.Profile.Embeddings))

	// Step 5b — Apple Foundation Models helper, only when the classify tier is
	// routed to the on-device model (ADR-015). Warnings only — a local provider
	// that can't converge degrades to models.local_fallback at runtime.
	if config.ParseModelRef(opts.Profile.Models.Classify).Provider == config.ProviderApple {
		add(appleLMStep(ctx, opts))
	}

	// Step 5c — OCR provider prerequisite (only when ingestion.ocr is enabled).
	if opts.Profile.Ingestion.OCRMode() != "off" {
		add(ocrStep(ctx, opts))
	}

	// Step 6 — Vault scaffold (only where missing; never clobbers).
	scaffoldStep, vfs := vaultScaffoldStep(paths)
	add(scaffoldStep)
	if vfs == nil {
		rep.OK = false
		finish(out, st, rep)
		return rep, fmt.Errorf("init: vault scaffold failed")
	}

	// Step 7 — Claude Code wiring (.claude/: CLAUDE.md, .mcp.json, settings.json,
	// plugin skills + subagents). Profile-scoped; non-destructive.
	add(claudeWiringStep(opts, paths))

	// Step 8 — In-vault Dataview dashboards (.axon/dashboards/).
	add(dashboardsStep(vfs))

	// Step 9 — First index (build link graph from the vault; no Claude cost).
	idx, err := Reindex(ctx, vfs, sqlDB)
	if err != nil {
		add(StepResult{"index", StepFailed, err.Error()})
		rep.OK = false
		finish(out, st, rep)
		return rep, err
	}
	rep.Reindex = idx
	add(StepResult{"index", StepDone, fmt.Sprintf("%d notes, %d links (%d unresolved wikilinks)", idx.Notes, idx.Links, idx.BrokenWikilink)})

	// Personal identity layer (Component 12): created by `axon onboard`, not init,
	// so the layer reflects a real interview rather than placeholders. Surface the
	// hint when it's absent; never block (S8 — the system is useful without it).
	if !identity.Present(vfs) {
		add(StepResult{"profile", StepWarn, "no personal profile yet — run `axon onboard` to teach AXON who you are"})
	} else {
		add(StepResult{"profile", StepAlready, "personal identity layer present (" + identity.Dir + "/)"})
	}

	// Step 10 — Summary.
	rep.Changed = anyChanged(rep.Steps)
	finish(out, st, rep)
	return rep, nil
}

// configSummary renders a secret-free one-line summary of the resolved profile.
func configSummary(p config.Profile, paths config.ResolvedPaths) string {
	tok := "none"
	if p.Claude.OAuthToken != "" {
		// Show only the reference, never a resolved secret value.
		tok = p.Claude.OAuthToken
	}
	return fmt.Sprintf("auth=%s vault=%s data=%s oauth=%s", p.Claude.AuthMode, paths.VaultPath, paths.DataDir, tok)
}

func dataDirStep(paths config.ResolvedPaths, p config.Profile) StepResult {
	wanted := []string{
		paths.DataDir,
		paths.LogsDir,
		filepath.Join(paths.DataDir, "exports"),
		filepath.Join(paths.DataDir, "snapshots"),
	}
	if paths.ConfigDir != "" {
		wanted = append(wanted, paths.ConfigDir)
	}
	createdAny := false
	for _, d := range wanted {
		if _, err := os.Stat(d); err == nil {
			continue
		}
		// Owner-only: the index of every note, its snapshots, exports and
		// logs live here (see datadir.go).
		if err := os.MkdirAll(d, dataDirMode); err != nil {
			return StepResult{"data-dir", StepFailed, fmt.Sprintf("create %s: %v", d, err)}
		}
		createdAny = true
	}
	// An install made before the data dir was owner-only is repaired here
	// too, so re-running init is enough to fix one.
	tightened, terr := SecureDataDir(paths)
	if terr != nil {
		return StepResult{"data-dir", StepWarn, fmt.Sprintf("%s: could not tighten permissions: %v", paths.DataDir, terr)}
	}
	switch {
	case createdAny:
		return StepResult{"data-dir", StepDone, "created " + paths.DataDir}
	case len(tightened) > 0:
		return StepResult{"data-dir", StepDone, "tightened permissions: " + strings.Join(tightened, ", ")}
	}
	return StepResult{"data-dir", StepAlready, paths.DataDir}
}

func databaseStep(paths config.ResolvedPaths) (StepResult, *sql.DB) {
	existed := false
	if _, err := os.Stat(paths.DBPath); err == nil {
		existed = true
	}
	sqlDB, err := db.Open(paths.DBPath)
	if err != nil {
		return StepResult{"database", StepFailed, err.Error()}, nil
	}
	version, err := db.Migrate(sqlDB)
	if err != nil {
		_ = sqlDB.Close()
		return StepResult{"database", StepFailed, err.Error()}, nil
	}
	status := StepDone
	detail := fmt.Sprintf("created %s (schema v%d)", paths.DBPath, version)
	if existed {
		status = StepAlready
		detail = fmt.Sprintf("%s (schema v%d)", paths.DBPath, version)
	}
	return StepResult{"database", status, detail}, sqlDB
}

// dashboardsStep generates the in-vault Dataview dashboards (init step 8).
func dashboardsStep(vfs *vault.FS) StepResult {
	res, err := scaffold.Dashboards(vfs)
	if err != nil {
		return StepResult{"dashboards", StepFailed, err.Error()}
	}
	if len(res.CreatedFiles) > 0 {
		return StepResult{"dashboards", StepDone, fmt.Sprintf("wrote %d Dataview dashboard(s)", len(res.CreatedFiles))}
	}
	return StepResult{"dashboards", StepAlready, "in-vault dashboards present"}
}

// claudeWiringStep generates the .claude/ integration (init step 7).
func claudeWiringStep(opts InitOptions, paths config.ResolvedPaths) StepResult {
	binary := opts.BinaryPath
	if binary == "" {
		if exe, err := os.Executable(); err == nil {
			binary = exe
		} else {
			binary = "axon"
		}
	}
	res, err := claudeassets.Generate(vault.NewFS(paths.VaultPath), claudeassets.Params{
		Profile:    opts.ProfileName,
		Binary:     binary,
		ConfigPath: opts.ConfigPath,
		ConfigDir:  paths.ConfigDir,
		AxonHome:   config.AxonHome(),
	})
	if err != nil {
		return StepResult{"claude-wiring", StepFailed, err.Error()}
	}
	if res.Changed() {
		return StepResult{"claude-wiring", StepDone, fmt.Sprintf("wrote %d .claude file(s)", len(res.Created))}
	}
	return StepResult{"claude-wiring", StepAlready, ".claude integration present"}
}

func vaultScaffoldStep(paths config.ResolvedPaths) (StepResult, *vault.FS) {
	vfs := vault.NewFS(paths.VaultPath)
	res, err := scaffold.Apply(vfs)
	if err != nil {
		return StepResult{"scaffold", StepFailed, err.Error()}, nil
	}
	if res.Changed() {
		return StepResult{"scaffold", StepDone,
			fmt.Sprintf("created %d dir(s), %d file(s) in %s", len(res.CreatedDirs), len(res.CreatedFiles), paths.VaultPath)}, vfs
	}
	return StepResult{"scaffold", StepAlready, "vault layout present, nothing added"}, vfs
}

// probeEmbeddingModel converges the embedding model (FR-01): if Ollama is
// reachable but the model is missing, it is pulled here (one-time, local
// download); once present, a probe embedding asserts the live dimension
// matches the configured dim. An unreachable Ollama stays a warning — init
// never blocks on embeddings (search degrades to lexical-only).
func probeEmbeddingModel(ctx context.Context, e config.EmbeddingsConfig) StepResult {
	switch e.Provider {
	case "apple":
		return probeAppleEmbedding(ctx, e, realAppleProbeDeps())
	case "ollama":
		// fall through to the Ollama flow below
	default:
		return StepResult{"embeddings", StepWarn, fmt.Sprintf("provider %q not checked", e.Provider)}
	}
	host := e.Host
	if host == "" {
		host = embeddings.DefaultOllamaHost
	}
	host = strings.TrimRight(host, "/")

	if !ollamaModelPresent(ctx, host, e.Model) {
		// Reachability first, so "not running" and "not pulled" stay distinct.
		if !ollamaReachable(ctx, host) {
			return StepResult{"embeddings", StepWarn, fmt.Sprintf("Ollama not reachable at %s — start it with `ollama serve`, then re-run `axon init` (search is lexical-only until then)", host)}
		}
		if err := ollamaPull(ctx, host, e.Model); err != nil {
			return StepResult{"embeddings", StepWarn, fmt.Sprintf("could not pull model %q: %v — run `ollama pull %s` manually", e.Model, err, e.Model)}
		}
	}

	// Model available: assert the live output dimension against config.
	if err := embeddings.NewOllama(host, e.Model, e.Dim).Healthcheck(ctx); err != nil {
		return StepResult{"embeddings", StepWarn, fmt.Sprintf("model %q present but probe failed: %v", e.Model, err)}
	}
	return StepResult{"embeddings", StepDone, fmt.Sprintf("model %q ready (dim %d verified)", e.Model, e.Dim)}
}

// ProbeEmbeddings converges + verifies the configured embeddings provider —
// the same step `axon init` runs, exported for `axon configure`'s switch flow.
func ProbeEmbeddings(ctx context.Context, e config.EmbeddingsConfig) StepResult {
	return probeEmbeddingModel(ctx, e)
}

// appleProbeDeps are the seams probeAppleEmbedding needs; injectable in tests.
type appleProbeDeps struct {
	goos    string
	swiftOK func() bool
	ensure  func(ctx context.Context, helperPath string) (bool, error)
	probe   func(ctx context.Context, helper string, e config.EmbeddingsConfig) error
}

func realAppleProbeDeps() appleProbeDeps {
	return appleProbeDeps{
		goos:    runtime.GOOS,
		swiftOK: embeddings.SwiftAvailable,
		ensure:  embeddings.EnsureAppleHelper,
		probe: func(ctx context.Context, helper string, e config.EmbeddingsConfig) error {
			return embeddings.NewApple(helper, e.Model, e.Dim).Healthcheck(ctx)
		},
	}
}

// probeAppleEmbedding converges the Apple provider (FR-01): compile the Swift
// helper if the embedded source changed, then probe a live embedding to assert
// the dimension. Warnings only — init never blocks on embeddings (search
// degrades to lexical-only), mirroring the Ollama convention.
func probeAppleEmbedding(ctx context.Context, e config.EmbeddingsConfig, d appleProbeDeps) StepResult {
	if d.goos != "darwin" {
		return StepResult{"embeddings", StepWarn, "provider \"apple\" requires macOS — set embeddings.provider: ollama on this machine"}
	}
	if !d.swiftOK() {
		return StepResult{"embeddings", StepWarn, "swiftc not found — install Xcode Command Line Tools (`xcode-select --install`), then re-run `axon init`"}
	}
	helper := e.Helper
	if helper == "" {
		helper = config.DefaultAppleHelperPath()
	}
	changed, err := d.ensure(ctx, helper)
	if err != nil {
		return StepResult{"embeddings", StepWarn, fmt.Sprintf("could not build Apple embeddings helper: %v", err)}
	}
	if err := d.probe(ctx, helper, e); err != nil {
		return StepResult{"embeddings", StepWarn, fmt.Sprintf("helper built but probe failed: %v", err)}
	}
	if changed {
		return StepResult{"embeddings", StepDone, fmt.Sprintf("Apple helper compiled at %s (dim %d verified)", helper, e.Dim)}
	}
	return StepResult{"embeddings", StepDone, fmt.Sprintf("Apple helper ready (dim %d verified)", e.Dim)}
}

// appleLMStep converges the Apple Foundation Models helper (ADR-015). With
// ConvergeAppleLM injected (the normal `axon init` path) it compiles the
// helper and probes on-device availability; without it (library callers,
// tests) it degrades to a stat-only report. Never blocks init.
func appleLMStep(ctx context.Context, opts InitOptions) StepResult {
	m := opts.Profile.Models
	helper := m.AppleHelper
	if helper == "" {
		helper = config.DefaultAppleLMHelperPath()
	}
	if opts.ConvergeAppleLM != nil {
		if err := opts.ConvergeAppleLM(ctx, helper); err != nil {
			return StepResult{"local-models", StepWarn,
				fmt.Sprintf("Apple Foundation Models helper not converged: %v — classify calls will use models.local_fallback (%s)", err, m.Fallback())}
		}
		return StepResult{"local-models", StepDone, "Apple Foundation Models helper ready at " + helper}
	}
	if st, err := os.Stat(helper); err != nil || st.Mode()&0o111 == 0 {
		return StepResult{"local-models", StepWarn,
			fmt.Sprintf("Apple Foundation Models helper not built at %s — run `axon init` (requires Xcode CLT)", helper)}
	}
	return StepResult{"local-models", StepAlready, "Apple Foundation Models helper present: " + helper}
}

// ocrStep provisions the configured OCR provider: it compiles the Apple OCR
// helper (macOS + Xcode CLT), or checks the tesseract binaries. Warnings only —
// OCR is a best-effort ingestion fallback, never an init blocker.
func ocrStep(ctx context.Context, opts InitOptions) StepResult {
	switch opts.Profile.Ingestion.OCRMode() {
	case "apple":
		if runtime.GOOS != "darwin" {
			return StepResult{"ocr", StepWarn, "ingestion.ocr: apple set but this machine is not a Mac — use tesseract or off"}
		}
		if !embeddings.SwiftAvailable() {
			return StepResult{"ocr", StepWarn, "Apple OCR helper needs the Swift compiler (Xcode Command Line Tools) — `xcode-select --install`"}
		}
		helper := opts.Profile.Ingestion.OCRHelper
		if helper == "" {
			helper = config.DefaultOCRHelperPath()
		}
		changed, err := ingestion.EnsureOCRHelper(ctx, helper)
		if err != nil {
			return StepResult{"ocr", StepWarn, "Apple OCR helper build failed: " + err.Error()}
		}
		verb := "already built"
		if changed {
			verb = "compiled"
		}
		return StepResult{"ocr", StepDone, fmt.Sprintf("Apple OCR helper %s: %s", verb, helper)}
	case "tesseract":
		var missing []string
		for _, bin := range []string{"pdftoppm", "tesseract"} {
			if _, err := exec.LookPath(bin); err != nil {
				missing = append(missing, bin)
			}
		}
		if len(missing) > 0 {
			return StepResult{"ocr", StepWarn, "tesseract OCR needs on PATH: " + strings.Join(missing, ", ") + " — install poppler + tesseract"}
		}
		return StepResult{"ocr", StepDone, "tesseract OCR binaries present"}
	default:
		return StepResult{"ocr", StepDone, "OCR off"}
	}
}

// ollamaReachable reports whether the Ollama API answers at host.
// OllamaDigest returns the content digest of a pulled model from /api/tags, and
// ok=false if Ollama is unreachable or the model is absent. Used out of the hot
// path (eval persistence, doctor drift, eval-drift automation) — never in the
// token gate.
func OllamaDigest(ctx context.Context, host, model string) (string, bool) {
	host = strings.TrimRight(host, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, host+"/api/tags", nil)
	if err != nil {
		return "", false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()
	var body struct {
		Models []struct {
			Name   string `json:"name"`
			Digest string `json:"digest"`
		} `json:"models"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", false
	}
	for _, mm := range body.Models {
		if mm.Name == model {
			return mm.Digest, true
		}
	}
	return "", false
}

func ollamaReachable(ctx context.Context, host string) bool {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, host+"/api/tags", nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// ollamaModelPresent reports whether model (or a tagged variant) is in the
// local Ollama library.
func ollamaModelPresent(ctx context.Context, host, model string) bool {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, host+"/api/tags", nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var payload struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return false
	}
	for _, m := range payload.Models {
		if m.Name == model || strings.HasPrefix(m.Name, model+":") {
			return true
		}
	}
	return false
}

// ollamaPull downloads model via Ollama's /api/pull (FR-01). Bounded at ten
// minutes — embedding models are small (hundreds of MB), and a stuck download
// must not hang init forever.
func ollamaPull(ctx context.Context, host, model string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	body, _ := json.Marshal(map[string]any{"model": model, "stream": false})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, host+"/api/pull", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{}).Do(req) // no client timeout: ctx bounds the pull
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out struct {
		Status string `json:"status"`
		Error  string `json:"error"`
	}
	if err := json.Unmarshal(raw, &out); err == nil && out.Error != "" {
		return fmt.Errorf("%s", out.Error)
	}
	return nil
}

func anyChanged(steps []StepResult) bool {
	for _, s := range steps {
		switch s.Name {
		case "data-dir", "database", "scaffold", "claude-wiring", "dashboards":
			if s.Status == StepDone {
				return true
			}
		}
	}
	return false
}

func finish(out io.Writer, st ui.Styler, rep InitReport) {
	fmt.Fprintln(out, st.Divider(60))
	switch {
	case !rep.OK:
		fmt.Fprintln(out, st.Red(ui.IconError+" init failed — see the "+ui.IconError+" step(s) above"))
	case rep.Changed:
		fmt.Fprintln(out, st.Green(ui.IconSpark+" init complete — environment converged"))
	default:
		fmt.Fprintln(out, st.Green(ui.IconOK+" init complete — no changes, already converged"))
	}
	fmt.Fprintf(out, "%s %s\n", st.Cyan(ui.IconArrow),
		st.Dim("next: `axon start` to run the scheduler + dashboard; open Claude Code in the vault for interactive use"))
}

// renderStep formats one init step as a coloured, aligned line. The status glyph
// is coloured and the name is left-padded to a fixed width — the padding is
// applied before colouring so ANSI bytes never throw the columns off.
func renderStep(st ui.Styler, s StepResult) string {
	name := fmt.Sprintf("%-22s", s.Name)
	detail := s.Detail
	switch s.Status {
	case StepFailed:
		detail = st.Red(detail)
	case StepWarn:
		detail = st.Yellow(detail)
	}
	return fmt.Sprintf("  %s %s %s", glyphFor(st, s.Status), name, detail)
}

func glyphFor(st ui.Styler, s StepStatus) string {
	switch s {
	case StepDone:
		return st.Green(ui.IconOK)
	case StepAlready:
		return st.Cyan(ui.IconAlready)
	case StepWarn:
		return st.Yellow(ui.IconWarn)
	default:
		return st.Red(ui.IconError)
	}
}

func stepStatusFromCheck(c CheckStatus) StepStatus {
	switch c {
	case StatusOK:
		return StepAlready
	case StatusWarn:
		return StepWarn
	default:
		return StepFailed
	}
}
