# Contributing to AXON

Thanks for your interest in AXON. This document covers how to build, test and
contribute.

## Development setup

Prerequisites: **Go 1.26+**, **Node 18+** (to build the dashboard), and — to run
the daemon meaningfully — the **Claude Code CLI** and **Ollama**. Working on the
macOS Companion app additionally needs the **Swift 6.2 toolchain** on macOS
(SwiftPM only — there is no Xcode project).

```bash
git clone https://github.com/jandro-es/axon.git && cd axon
make            # self-documenting help (lists every target by category)
make doctor     # check build + runtime deps (prints how to install any that are missing)
make build      # build the dashboard SPA + the version-stamped binary
make test       # run the test suite
make race       # run with the race detector
```

`go build ./...` works without the SPA build (the dashboard serves a fallback
page until `web/dist` is built).

### Versioning

Every build is version-stamped and checkable with `axon version` (or
`axon --version`). `make build`/`make release` inject the `git describe` version,
commit, and build date via `-ldflags`; a plain `go build`/`go install` falls back
to Go's embedded VCS info (see `cmd/axon/version.go`), so no build is an anonymous
`dev`. Cut distributable binaries with `make release` (cross-compiled macOS/Linux
× amd64/arm64 into `dist/`). Releases follow [SemVer](https://semver.org) and are
recorded in [CHANGELOG.md](CHANGELOG.md) — add an entry under `Unreleased` with
your change.

## Building and installing from source

Most people should install a release (see [INSTALL.md](INSTALL.md)). Build from
source when you are changing AXON, or want a build of `main`.

### With `make` (build, install and wire up auto-start)

First check your toolchain, then let one command build, install, and wire up
auto-start:

```bash
git clone https://github.com/jandro-es/axon.git && cd axon
make doctor         # check build + runtime deps (prints how to install any that are missing)
make setup          # dispatches to the macOS (launchd) or Linux (systemd --user) installer
```

`make setup` is idempotent and verbose, and does the following:

1. **Runs the dependency preflight** — Go (required), Node (optional, for the dashboard SPA), the `claude` CLI, and Ollama; anything missing is reported with the exact install command for your package manager. On macOS it offers to install Ollama via Homebrew.
2. **Builds** the dashboard SPA + the `axon` binary and installs it to `/usr/local/bin/axon` (override with `--prefix DIR`; uses `sudo` only if the target isn't writable).
3. **Scaffolds** `~/.axon/config.yaml` and `~/.axon/.env` (chmod 600) from the shipped examples. On the **first** run it offers to open the config so you can set your `vault_path`; re-run `make setup` after editing.
4. **Prepares Ollama** — starts it at login (macOS `brew services`) and pulls your embedding model.
5. **Runs `axon init`** to provision the profile (data dir, DB, vault scaffold, `.claude` wiring, first index).
6. **Installs an auto-start service** — a launchd agent on macOS (`~/Library/LaunchAgents/com.axon.<profile>.plist`) or a `systemd --user` unit on Linux — so the daemon starts at login and restarts on crash, then verifies the dashboard answers.

Useful flags (via `ARGS`, e.g. `make setup ARGS="--no-ollama"`): `--no-service` (skip auto-start), `--no-ollama` (manage Ollama yourself), `--profile NAME`, `--prefix DIR`, `--skip-build`.

**Update** a from-source install after pulling new code (release installs just
run `axon update`):

```bash
make update          # rebuild, swap the binary (with the version delta), re-run
                     # axon init (DB migrations + wiring + dashboards), reload the daemon
```

It preserves your config, secrets, and SQLite DB, and lists any config settings the new version ships that you don't have yet (never applied silently).

**Uninstall** everything with:

```bash
axon uninstall                 # stop + remove the daemon, service and binary; keep ~/.axon
axon uninstall --purge         # also delete ~/.axon (typed confirmation) — your vault is never touched
```

(`make uninstall` remains for from-source installs.)

### By hand

```bash
git clone https://github.com/jandro-es/axon.git
cd axon

# 1) Build the dashboard SPA (Node is needed only here, at build time)
cd web && npm install && npm run build && cd ..

# 2) Build the single binary (SPA is embedded via embed.FS)
go build -o axon ./cmd/axon

# 3) (optional) put it on your PATH
sudo mv axon /usr/local/bin/      # or: cp axon ~/bin/
```

`go build` works even **without** the SPA build — the binary then serves a minimal
fallback page until `web/dist` exists. Building the SPA gives you the full
charts/graph dashboard.

If `go build` fails on `embed all:dist`, the committed placeholder
`web/dist/.gitkeep` is missing: build the SPA first (`cd web && npm run build`)
or restore the placeholder.

### Building the Companion app

```bash
make companion        # build and launch the dev build
make companion-test   # AxonKit test suite
make companion-release # Developer ID sign + notarise (needs credentials)
```

Source lives in `apps/companion/`. `CONTRACT.md` there is the frozen daemon API
contract every decoder is tested against; `ENTITLEMENTS.md` records why the app
is not sandboxed.

## Project layout

```
cmd/axon/      the CLI (the only package main; wires cobra)
internal/      private application packages:
  config db vault embeddings agent tokens ingestion search
  automations scheduler mcp hooks dashboard core scaffold claudeassets
  service events actions ask eval rerank review identity health
  selfupdate clients ui tui
web/           the Vite + React + Recharts dashboard (built to web/dist, embedded)
apps/companion/ the macOS menu-bar app (SwiftPM, two targets: AxonKit + Companion;
               make companion / companion-test / companion-release; its API
               contract with the daemon is apps/companion/CONTRACT.md)
docs/          user docs: GUIDE.md (index) + guide/ (task pages), QUICKSTART,
               GLOSSARY and the COMMANDS/AUTOMATIONS/PROFILES references
docs/internal/ PRD, architecture + ADRs, requirements, component specs, roadmaps
```

Dependency rule: `internal/config` is imported by everyone and imports nothing
internal. Leaf packages don't import each other's callers; `core` and the CLI
compose them. Go enforces an acyclic graph — fix a cycle, don't work around it.

Companion rule: the app holds **zero business logic** — it only reads the
daemon's REST/SSE surfaces and drives the CLI. If it needs something the daemon
cannot answer, grow a *general* daemon seam (with an FR) rather than working
around it in Swift.

## Coding conventions

- `gofmt`/`goimports` clean; `go vet` green. Run `make fmtcheck vet` before pushing.
- Wrap errors with `%w`; don't panic in library code. Propagate `context.Context`
  through all I/O and Claude/Ollama calls.
- Prefer small interfaces defined at the consumer; table-driven tests.
- Every change should have tests. Run `make race` for anything touching
  concurrency.

## The two cardinal rules (never violate)

1. **No Claude call bypasses the token manager.** Every path that reaches Claude
   goes through `internal/tokens` `Manager.Run`. The only Claude adapter is
   `internal/agent`. A PR that calls the agent directly will be rejected.
2. **No vault mutation that isn't wikilink-safe.** All vault writes go through the
   `internal/vault` helpers (atomic, sandboxed); renames use `Move` (rewrites
   inbound links); edits use `Patch` (managed blocks). There is no delete.

## Traceability

The design lives in `docs/` — the requirements (`docs/internal/03-requirements.md`,
`FR-*`/`NFR-*`) are the contract, and the architecture decisions are in
`docs/internal/02-architecture.md` (`ADR-*`). When you add or change behaviour, reference
the relevant IDs in your PR, and add an ADR for any significant architectural
deviation.

## Pull requests

- Keep PRs focused; describe what changed and why, and which `FR/NFR` it touches.
- Ensure `make fmtcheck vet test` passes (CI runs `race` too).
- Be kind and constructive in reviews.

## Security

Please report vulnerabilities privately — see [SECURITY.md](SECURITY.md). Do not
open public issues for security problems.

## License

By contributing, you agree that your contributions are licensed under the
project's [MIT License](LICENSE).
