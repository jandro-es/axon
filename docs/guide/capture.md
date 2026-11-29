# Capturing things

How to get things into your vault: a thought, a web page, a file, a feed, a
recording. Everything on this page ends the same way — a clean, linked,
searchable note.

## The basics

Drop a thought into `00-Inbox/` or today's daily note, in Obsidian, as normal.
No AXON command is needed. The `capture` automation goes further: a bare URL
pasted into an inbox note is ingested automatically, and a non-Markdown file
dropped into `00-Inbox/` is ingested and archived — the inbox is a funnel, not a
graveyard.

To bring something in right now, from Terminal:

```bash
axon ingest https://example.com/some-article
axon ingest ~/Downloads/paper.md
```

## Capture from anywhere (browser + Shortcuts)

With the dashboard running (`dashboard.capture_enabled` is on by default), you
can drop a page or selection straight into your inbox. AXON writes it to
`00-Inbox/` and the `capture` automation ingests it on its next tick — no model
call happens at capture time.

**Bookmarklet.** With AXON running, open
**http://127.0.0.1:7777/capture/setup** (adjust the port if you changed
`dashboard.port`) and drag the **Capture to AXON** button to your bookmarks
bar. Clicking it on any page opens a small AXON tab that captures the URL,
title, and any selected text, then closes itself.

The bookmarklet carries a token unique to your install, and AXON ignores
capture links that do not have it. Without that, any website could write into
your inbox just by sending your browser to the capture address. Two things
follow:

- **A bookmarklet installed before this change has no token and no longer
  works.** The capture tab says so and links to the setup page; replace the old
  bookmark with the new one.
- A page you click the bookmarklet *on* can see the token (a bookmarklet runs
  inside that page), so use it on pages you mean to capture. To replace the
  token, delete `capture-token` in the profile's data directory
  (`~/.axon/profiles/<profile>/`), restart AXON, and install the bookmarklet
  again from the setup page.

**From the Share sheet (macOS, Companion 0.3.0+).** Install the Companion
into `/Applications` and launch it once, then switch **Axon** on under System
Settings → General → Login Items & Extensions → **Sharing**. (Companion
Settings → General shows whether it is on, and offers a button that takes you
there.) After that, **Share → Axon** from Safari or any other app opens a small
panel with the page title, its URL and an editable note pre-filled with your
selection; pressing ⏎ writes the note into `00-Inbox/`, and the `capture`
automation ingests it on the next tick. If the daemon is stopped, or the
profile has capture switched off, the panel says so and keeps your text so you
can retry. Files and images are not shared this way — use watch-folders for
those.

**macOS Shortcuts / curl.** For a share-sheet Shortcut, add a *Get Contents of
URL* action:

- URL: `http://127.0.0.1:7777/api/capture`
- Method: `POST`
- Headers: `Content-Type: application/json`, `X-Axon-Capture: 1`
- Request Body (JSON): `{ "url": <Shortcut Input> }`

The same request from a terminal:

```bash
curl -sS http://127.0.0.1:7777/api/capture \
  -H 'Content-Type: application/json' -H 'X-Axon-Capture: 1' \
  -d '{"url":"https://example.com/article","title":"Something to read"}'
```

Set `dashboard.capture_enabled: false` to turn the endpoint off entirely.

## Drop files in from anywhere

You do not have to open Obsidian to file something. List a folder under
`capture.watch_folders` and anything you drop there is pulled in on the next
capture tick (every five minutes by default):

```yaml
capture:
  watch_folders:
    - "/Users/me/Downloads/axon"
```

Make the folder, drop a PDF in it, and within five minutes the content is in
your knowledge base and the original file is in `04-Archive/Capture/` — the
file is moved, so the folder empties itself and nothing is ever processed
twice. Paths must be absolute and outside the vault; AXON refuses system and
home roots (`$HOME`, `/`, `/etc`, `~/.ssh`, …) at config load, because a
watch folder is a drop-box, not a place to point at your whole disk. Symlinks
are never followed, and a file that is still being written is left alone until
it stops changing. `axon doctor` tells you if a watched folder has gone
missing.

## Images and screenshots

`axon ingest photo.png` (CLI-only, never agent-reachable) turns an image into
a searchable note: text is recovered **OCR-first**, and when the OCR text is
sparse a local **vision** model describes the image instead. `ingestion.vision`
selects the provider: `off` (default), `ollama:<vision-model>` (e.g.
`ollama:qwen2.5vl`), `apple` (macOS 27 on-device via the `fm` CLI), or
`apple:pcc` (Private Cloud Compute — requires `models.pcc_enabled: true`, and
note that redaction rules apply to text, not pixels: PCC vision sends the
**unredacted image bytes** to Apple-operated compute, which is why it is a
deliberate, explicit mode and never a fallback). Vision is a budget-exempt
local perception call — it never touches your Claude budget — and a vision
failure defers to whatever text OCR recovered — when OCR found nothing, the
ingest reports the vision provider's actual error instead of writing an
empty note. The
original image is copied (never moved) into the vault's attachments folder.

## Feed subscriptions (RSS / Atom)

Standing sources feed the same pipeline. Subscribe from the CLI — the feed is
fetched and parsed to verify it, its host checked against the ingest policy,
and the config edited comment-preservingly:

```bash
axon subscribe https://example.com/feed.xml        # verify + add (refused if the host isn't allowed; --allow opts it in)
axon subscribe list                                # feeds + seen-state
axon subscribe remove https://example.com/feed.xml # drop feed + seen-state (re-subscribing re-baselines)
```

The `subscriptions` automation polls hourly: **subscribe-from-now** (no
backfill flood), at most `max_per_tick` items per feed per tick, each item
attempted once, and conditional GETs (`ETag`/`If-Modified-Since`) make an
unchanged feed a free `304` skip. New items become ordinary knowledge notes —
searched, resurfaced, and synthesized into the weekly digest.

Search fuses **FTS5/bm25** (lexical) with **brute-force cosine** over embeddings
(semantic), ranked by reciprocal-rank fusion:

```bash
axon search "how does hybrid retrieval work"
```

Rebuild derived state from the vault any time (the DB is disposable):

```bash
axon reindex               # notes mirror + link graph
axon reindex --embeddings  # also re-embed (after a model change / to back-fill pending vectors)
```

## Sources behind SSO (Confluence, internal wikis)

The daemon cannot reuse your browser session — give it its own credential,
scoped to that domain only (it is never sent to any other host, including
redirect targets):

```yaml
ingestion:
  auth:
    - domain: acme.atlassian.net
      header: Authorization            # default
      value: "env:CONFLUENCE_AUTH"     # secret ref — never inline tokens in config.yaml
```

with `.env` holding e.g. `CONFLUENCE_AUTH="Basic <base64 of email:api-token>"`
(Confluence Cloud) or `CONFLUENCE_AUTH="Bearer <personal-access-token>"`
(Server/DC). For a one-off, `axon ingest <url> --header 'Authorization: Bearer …'`
applies the header to that URL's own domain only.

**Confluence page URLs get a further upgrade:** once authenticated, AXON
fetches the page through the Confluence REST API (clean storage HTML) instead
of the JavaScript app shell — which is why unauthenticated Confluence ingests
used to come back empty. Wiki-style pages that the article extractor rejects
also fall back to full-page conversion rather than yielding nothing.

## Ingest a voice memo

Install [whisper.cpp](https://github.com/ggerganov/whisper.cpp), point AXON at
a model, and audio becomes an ordinary note:

```yaml
ingestion:
  stt:
    mode: "whisper:base"
    max_minutes: 120
```

Then `axon ingest ~/Recordings/standup.m4a` — or just drop the file in a
watched folder. The transcript becomes a source note you can search and cite
like anything else, redacted by your `redaction_rules` on the way in, and the
recording itself is archived beside it under `Knowledge/attachments` (copied,
never moved out of your way).

Transcription runs entirely on your machine — no audio leaves it. It is also
slow and CPU-bound, so recordings longer than `max_minutes` are refused, as are
very large files. In that case, and when STT is switched off entirely, the
recording is still archived and a flagged note lands in `00-Inbox` tagged
`#needs-transcript` explaining why — nothing is lost and nothing fails.

## Turn a meeting recording into commitments

Once a recording is a note, the machinery you already have does the rest. Turn
on `action-extract` alongside STT:

```yaml
automations:
  action-extract: { enabled: true, schedule: "0 6 * * *", model: routine, budget_tokens: 60_000 }
```

Then:

1. `axon ingest standup.m4a` — the transcript becomes a source note.
2. `action-extract` reads recently-changed notes and proposes the commitments
   it finds: `action "Send the migration plan by Friday" from [[…/standup]]`.
3. Accept it in the dashboard's review queue, and a real checkbox appears in
   that note's `axon:tasks` block.

Nothing is written to your notes until you accept. The proposal cites the
transcript, so the commitment stays one click from what was actually said.

Two things worth knowing. **`action-extract` is the one GTD automation that
spends tokens** — one routine-tier call per changed note, bounded by its
`budget_tokens` — which is why it ships off. And it reads *every* recently
changed note, not just transcripts; that is the point, but it means turning it
on for meetings also turns it on for everything else you edit.

[← Back to the guide](../GUIDE.md)
