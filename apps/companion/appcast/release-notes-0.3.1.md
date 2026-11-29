**Two fixes to the first-run wizard.** No new features; nothing to switch on after updating.

- **The "Install AXON" step showed a command that could not work.** It offered the from-source installer (`scripts/install-macos.sh`) piped through `curl … | bash`. That script needs files from a checkout beside it, so the command failed for anyone without one. The step now shows the release installer, `install.sh`.
- **The "Local embeddings" step started Ollama in a way that did not last.** `ollama serve &` stops when the Terminal window closes and is not there after a reboot, and the way the command was chained could start the model download before Ollama was installed. The step now starts Ollama as a Homebrew service: `brew install ollama && brew services start ollama && ollama pull nomic-embed-text`.

If you already have AXON installed and running, neither change affects you: the wizard only appears on a machine where AXON is not set up.

Requires macOS 26 or later. Signed with a Developer ID and notarised by Apple.
