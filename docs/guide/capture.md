# Capturing things

How to get things into your vault: a thought, a web page, a file, a feed, a
recording. However it arrives, it ends up the same way: a clean, linked,
searchable note.

## The basics: your inbox

Write a thought in `00-Inbox/` or in today's daily note, in Obsidian, as you
normally would. You do not need AXON for that.

The `capture` automation then does two things for you, every five minutes:

- **A link on a line by itself in an inbox note** is fetched and saved as a
  proper note.
- **A file dropped into `00-Inbox/`** (a PDF, an image) is turned into a note,
  and the original is filed away in `04-Archive/Capture/`.

So the inbox empties itself.

One thing it will not touch: a shortcut to a file somewhere else (a symlink).
AXON never follows one out of the inbox. It leaves it where it is and tells
you once, on the Review tab. Put the file itself in the inbox instead.

## Save something right now

From Terminal:

```bash
axon ingest https://example.com/article            # a web page
axon ingest ./notes/meeting.md                     # a text or Markdown file
axon ingest ./papers/report.pdf                    # a PDF
axon ingest https://example.com/article --dry-run  # show the note it would write and the cost; change nothing
```

The note is written to `03-Resources/Knowledge/`.

![What happens to something you save](../diagrams/ingestion-pipeline.svg)

What AXON does with it, and what you can rely on:

- **It keeps only the content.** Menus, adverts and page furniture are
  removed, and the rest becomes clean Markdown.
- **Sensitive text is removed first.** Anything matching your
  `redaction_rules` is taken out, the title included, before the note is
  stored or anything reaches a model.
- **Saving the same thing twice does nothing.** If the content has not
  changed, AXON reports "skipped".
- **Links to related notes are suggested, not added.** They appear on the
  Review tab for you to accept.
- **Only allowed sites are fetched.** `ingest_domains_allow` lists them. On a
  work profile nothing is fetched until you add a site. Redirects to other
  sites are checked the same way.
- **Files on your computer can only be saved by you.** Typing `axon ingest`
  with a file works. Claude, using AXON's tools, cannot do it, so a web page
  that tried to talk Claude into reading your private files would get nowhere.
- **Temporary failures are retried** twice. A page that turns out to be a
  login screen, or that refuses access, fails with an explanation instead of
  saving a useless note.

## Save from your browser

While AXON is running you can send the page you are reading straight to your
inbox. Nothing is sent to Claude at that moment; the page is saved properly
within a few minutes.

**A bookmark button.** Open **<http://127.0.0.1:7777/capture/setup>** (change
the port if you changed `dashboard.port`) and drag **Capture to AXON** to your
bookmarks bar. Click it on any page: a small AXON tab opens, saves the page's
address, title and any text you selected, and closes.

The button carries a code unique to your installation, and AXON ignores
capture links that do not have it. Without that, any website could write into
your inbox just by sending your browser to the capture address. Two things
follow:

- **A button installed before AXON 1.9.0 has no code and no longer works.**
  The capture tab says so and links to the setup page. Replace the old
  bookmark with the new one.
- **A page you click the button on can see the code**, because the button
  runs inside that page. So use it on pages you mean to save. To get a new
  code, delete the file `capture-token` in your profile's folder
  (`~/.axon/profiles/<profile>/`), restart AXON, and install the button again
  from the setup page.

**The Mac Share menu** (needs the Companion app, 0.3.0 or later). Install the
Companion in Applications and open it once. Then switch **Axon** on under
System Settings → General → Login Items & Extensions → **Sharing**. (The
Companion's Settings → General shows whether it is on, with a button that
takes you there.) After that, **Share → Axon** in Safari or any other app
opens a small panel with the page's title and address and a note already
filled with your selection. Press ⏎ to save it to your inbox. If AXON is not
running, or capture is switched off, the panel says so and keeps your text so
you can try again. Files and images cannot be shared this way; use a watched
folder for those (below).

**Mac Shortcuts, or a script.** In a Shortcut, add a *Get Contents of URL*
action with:

- URL: `http://127.0.0.1:7777/api/capture`
- Method: `POST`
- Headers: `Content-Type: application/json` and `X-Axon-Capture: 1`
- Request Body (JSON): `{ "url": <Shortcut Input> }`

The same thing from Terminal:

```bash
curl -sS http://127.0.0.1:7777/api/capture \
  -H 'Content-Type: application/json' -H 'X-Axon-Capture: 1' \
  -d '{"url":"https://example.com/article","title":"Something to read"}'
```

To switch all of this off, set `dashboard.capture_enabled: false`.

## Drop files into a folder

You do not have to open Obsidian to file something. Name a folder under
`capture.watch_folders`, and anything you put in it is collected within five
minutes:

```yaml
capture:
  watch_folders:
    - "/Users/me/Downloads/axon"
```

Create the folder and drop a PDF in. Shortly afterwards its content is a note
in your vault and the file itself is in `04-Archive/Capture/`. The file is
*moved*, so the folder empties itself and nothing is handled twice.

The rules:

- The folder must be given as a full path, and must be outside your vault.
- AXON refuses folders that are too broad (your home folder, `/`, `/etc`,
  `~/.ssh` and similar). A watched folder is a drop-box, not a way to point
  AXON at your whole disk.
- Shortcuts to files elsewhere (symlinks) are never followed.
- A file that is still being written is left alone until it stops changing.
- `axon doctor` tells you if a watched folder has gone missing.

## Images and screenshots

`axon ingest photo.png` turns an image into a searchable note. AXON first
reads any text in the image. If there is little text, it can ask a model
running on your Mac to describe the picture instead. Only you can do this
from Terminal; Claude cannot.

The `ingestion.vision` setting chooses how pictures are described:

| Setting | Meaning |
|---|---|
| `off` | Text only. This is the default. |
| `ollama:<model>` | A vision model in Ollama, for example `ollama:qwen2.5vl`. |
| `apple` | Apple's on-device model (macOS 27). |
| `apple:pcc` | Apple's Private Cloud Compute. Needs `models.pcc_enabled: true`. |

About `apple:pcc`: redaction rules remove sensitive *text*, and a picture is
not text. In this mode the **original image is sent to Apple's servers**
unredacted. That is why it is something you choose deliberately, and AXON
never falls back to it.

Describing a picture never uses your Claude allowance. If the description
fails, AXON keeps whatever text it read; if it read none, it reports the
error instead of saving an empty note. The original image is copied (not
moved) into your vault's attachments folder.

## Feeds

AXON can follow a website's feed (RSS or Atom) and save new items as they
appear.

```bash
axon subscribe https://example.com/feed.xml        # check the feed and add it
axon subscribe list                                # your feeds and what has been seen
axon subscribe remove https://example.com/feed.xml # stop following it
```

Adding a feed checks that it works and that its site is one AXON is allowed
to fetch from. If the site is not allowed, AXON refuses; add `--allow` to
allow it at the same time.

The `subscriptions` automation checks your feeds every hour.

- **Only new items are saved.** Subscribing does not pull in the feed's whole
  history.
- **There is a limit per check** (`max_per_tick` items for each feed), and
  each item is tried once.
- **A feed with nothing new costs nothing.**

New items become ordinary notes: searchable, suggested as connections, and
included in the weekly digest.

## Pages behind a company login

AXON cannot use your browser's login. For a site such as Confluence or an
internal wiki, give AXON its own access for that one site. It is never sent
anywhere else, not even to a site the page redirects to.

```yaml
ingestion:
  auth:
    - domain: acme.atlassian.net
      header: Authorization            # this is the default
      value: "env:CONFLUENCE_AUTH"     # the name of a secret, never the secret itself
```

Then put the secret in `~/.axon/.env`, for example
`CONFLUENCE_AUTH="Basic <base64 of email:api-token>"` (Confluence Cloud) or
`CONFLUENCE_AUTH="Bearer <personal-access-token>"` (Confluence Server or Data
Center).

For a single page, you can pass it on the command line instead:
`axon ingest <url> --header 'Authorization: Bearer …'`. It is used for that
page's own site only.

With access set up, AXON reads Confluence pages through Confluence's own
interface, which returns the page's real content. (Without it, a Confluence
page comes back empty, because the content is loaded by the page after it
opens.) Wiki pages that do not look like articles are converted whole instead
of being dropped.

## Voice memos and recordings

Install [whisper.cpp](https://github.com/ggerganov/whisper.cpp), a free
program that turns speech into text on your own computer, and tell AXON which
model to use:

```yaml
ingestion:
  stt:
    mode: "whisper:base"
    max_minutes: 120
```

Then run `axon ingest ~/Recordings/standup.m4a`, or just drop the recording
into a watched folder. The transcript becomes a note you can search and quote
like any other, with your `redaction_rules` applied. The recording itself is
kept next to it, in `Knowledge/attachments` (copied, not moved).

- **No audio leaves your machine.**
- **It is slow.** Recordings longer than `max_minutes`, and very large files,
  are not transcribed.
- **Nothing is lost when it cannot transcribe.** If a recording is too long,
  or transcription is switched off, the recording is still kept and a note
  appears in `00-Inbox` tagged `#needs-transcript`, saying why.

## From a meeting recording to a to-do list

Once a recording is a note, AXON can pull the commitments out of it. Switch on
`action-extract` as well:

```yaml
automations:
  action-extract: { enabled: true, schedule: "0 6 * * *", model: routine, budget_tokens: 60_000 }
```

Then:

1. `axon ingest standup.m4a` turns the recording into a note.
2. `action-extract` reads recently changed notes and suggests the commitments
   it finds, for example: `action "Send the migration plan by Friday" from
   [[…/standup]]`.
3. Accept a suggestion on the Review tab, and a real checkbox appears in that
   note, in its `axon:tasks` section.

Nothing is written to your notes until you accept. Each suggestion names the
transcript it came from, so you are one click from what was actually said.

Two things to know:

- **This is the one task feature that uses Claude**: one request for each
  changed note, limited by its `budget_tokens`. That is why it is off by
  default.
- **It reads every recently changed note**, not only transcripts. That is the
  point, but it means switching it on for meetings switches it on for
  everything else you edit too.

See [Reviewing suggestions and tracking tasks](review-and-tasks.md) for the
task list itself.

[← Back to the guide](../GUIDE.md)
