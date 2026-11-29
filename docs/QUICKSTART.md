# Quickstart for Mac

This gets AXON running on a Mac in about 15 minutes. You will paste a handful
of commands into Terminal; each step says what it does and what you should see.
If a step does not go as described, the [install guide](../INSTALL.md) explains
every one of them in more detail.

Nothing here changes your existing notes. AXON only reads them to build its
index, which it can rebuild at any time.

## Before you start

You need:

- a Mac with Apple silicon (any M-series chip);
- a Claude subscription (Pro or Max) or a Claude enterprise login;
- an Obsidian vault, or none — AXON can create one;
- [Homebrew](https://brew.sh). To check, open Terminal and run `brew --version`.
  If it says `command not found`, install Homebrew from that page first.

To open Terminal: press `⌘ + Space`, type `Terminal`, press Return. Paste each
command below into that window and press Return.

## 1. Install the two helpers

AXON relies on two other programs. **Ollama** runs on your Mac and lets AXON
find notes by meaning without sending them anywhere:

```
brew install ollama
brew services start ollama
ollama pull nomic-embed-text
```

You should see a download reach 100% and end with `success`.

**The `claude` tool** is how AXON uses Claude on your account:

```
brew install node
npm install -g @anthropic-ai/claude-code
claude login
```

A browser window opens for your normal Claude login; Terminal then confirms it.

## 2. Install AXON

```
curl -fsSL https://raw.githubusercontent.com/jandro-es/axon/main/install.sh | bash
```

The download is checked before anything runs. Setup then asks three questions:

- **Vault path** — the folder your Obsidian vault is in. If you have none,
  accept the suggestion and AXON creates one.
- **Profile name** — accept `personal`.
- **Embeddings provider** — accept `ollama`.

It finishes by starting AXON in the background and arranging for it to start
whenever you log in.

## 3. Let the background jobs use Claude

AXON's scheduled jobs run with no Terminal open, so they need a long-lived
sign-in of their own. Create one:

```
claude setup-token
```

Your browser asks you to confirm, then Terminal prints a long code. It works
like a password, so keep it to yourself. To save it, open AXON's settings file
in TextEdit:

```
open -e ~/.axon/.env
```

Find the line `CLAUDE_CODE_OAUTH_TOKEN=`, paste the code straight after the
`=`, then save and close.

## 4. Check it

```
axon doctor
```

You should see a list of checks ending in an overall status. A **warn** means
an optional feature is off; a **fail** means something AXON needs is missing.
Any line you can act on shows a `↳ fix:` with the exact command to run.

## 5. Open the dashboard

Go to **<http://127.0.0.1:7777>** in your browser. This page is served by your
own Mac and is not reachable from anywhere else.

## First things to try

None of these needs Terminal.

- **Ask your notes a question.** Open the **Ask** tab and type one. The answer
  comes only from your notes and names the ones it used. With a brand-new,
  empty vault there is nothing to answer from yet — save a page first.
- **Save a web page.** Open <http://127.0.0.1:7777/capture/setup> and drag the
  **Capture to AXON** button to your bookmarks bar. Click it on any page to
  send that page to your inbox; AXON turns it into a note within a few minutes.
- **Drop a file in.** Put a PDF or an image into the `00-Inbox` folder of your
  vault. It is picked up the same way.
- **Look at the Review tab.** As AXON finds links between notes it proposes
  them there. Nothing is applied until you accept it.
- **Come back tomorrow.** A morning briefing appears in the day's daily note.

## If something is off

- Run `axon doctor` first. It is built to answer "why isn't this working".
- If the dashboard does not load, run `axon start` and refresh.
- More help: [When something goes wrong](../INSTALL.md#when-something-goes-wrong)
  in the install guide.

## Next

- [Guide](GUIDE.md) — how to use each feature.
- [Glossary](GLOSSARY.md) — the words AXON's documentation uses.
- **Axon Companion** — an optional menu-bar app showing AXON's status. Download
  the newest "Axon Companion" release from the
  [releases page](https://github.com/jandro-es/axon/releases), unzip it, and
  drag **Axon.app** into Applications.
