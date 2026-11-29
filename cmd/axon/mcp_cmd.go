package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jandro-es/axon/internal/clients"
	"github.com/jandro-es/axon/internal/config"
	"github.com/jandro-es/axon/internal/mcp"
	"github.com/jandro-es/axon/internal/ui"
)

func newMCPCmd(gf *globalFlags) *cobra.Command {
	var opts mcpServeOptions
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Run the AXON MCP server over stdio (launched by Claude clients)",
		Long: "Serve the AXON MCP tools (wikilink-safe vault ops, hybrid/knowledge search,\n" +
			"token status, automations, memory) to a Claude client over stdio. Claude Code\n" +
			"and Claude Desktop both launch this per their generated config. Stdout/stdin\n" +
			"carry the MCP protocol; do not run interactively. Use `axon mcp install` to\n" +
			"register the server with a client. --tools restricts the server to the named\n" +
			"tools only (how agentic automation runs enforce their read-only allowlist\n" +
			"server-side, ADR-017).",
		Args: cobra.NoArgs,
		// Silence cobra's own stdout: the MCP protocol owns stdout.
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			deps, err := loadProfileDeps(gf, true)
			if err != nil {
				return err
			}
			defer deps.close()
			mcpDeps, err := opts.apply(deps.mcpDeps(nil))
			if err != nil {
				return err
			}
			return mcp.Serve(cmd.Context(), mcpDeps)
		},
	}
	cmd.Flags().StringVar(&opts.toolsCSV, "tools", "", "comma-separated tool filter: serve ONLY these tools (agentic runs)")
	cmd.Flags().BoolVar(&opts.dryRun, "dry-run", false, "report-only: write tools validate and describe changes without mutating (agentic dry-runs)")
	cmd.Flags().StringVar(&opts.writePath, "write-path", "", "confine writes to this one vault-relative note: only vault_patch on it is accepted (agentic runs)")
	cmd.Flags().StringVar(&opts.writeMarker, "write-marker", "", "with --write-path: confine writes to this one axon:<marker> block of that note")
	cmd.AddCommand(newMCPInstallCmd(gf))
	return cmd
}

// newMCPInstallCmd registers the AXON MCP server with a Claude client (FR-74).
// For `code` it (re)generates the project `.claude/` wiring; for `desktop` it
// merges a profile-scoped entry into claude_desktop_config.json non-destructively.
func newMCPInstallCmd(gf *globalFlags) *cobra.Command {
	var client string
	var printOnly bool
	cmd := &cobra.Command{
		Use:   "install --client <code|desktop>",
		Short: "Register the AXON MCP server with a Claude client",
		Long: "Wire the AXON MCP server into a Claude client:\n" +
			"  --client code     (re)generate the project .claude/ wiring (CLAUDE.md, .mcp.json,\n" +
			"                     settings.json, plugin) — what `axon init` writes.\n" +
			"  --client desktop  merge a profile-scoped entry into claude_desktop_config.json\n" +
			"                     non-destructively (other servers are preserved).\n\n" +
			"Claude Desktop receives AXON's tools only — no hooks, skills, subagents or\n" +
			"headless automations (those are Claude Code). AXON's own tools stay wikilink-safe\n" +
			"in the server regardless of client. Use --print to preview the registration JSON.",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			deps, err := loadProfileDeps(gf, false) // wiring needs the vault/paths only
			if err != nil {
				return err
			}
			defer deps.close()
			out := cmd.OutOrStdout()
			st := ui.For(out)

			absCfg, err := filepath.Abs(gf.configPath)
			if err != nil {
				absCfg = gf.configPath
			}
			binary, _ := os.Executable()
			if binary == "" {
				binary = "axon"
			}
			p := clients.Params{
				Profile:    deps.name,
				Binary:     binary,
				ConfigPath: absCfg,
				ConfigDir:  deps.paths.ConfigDir,
				AxonHome:   config.AxonHome(),
			}

			// FR-54: an optional community Obsidian MCP server, registered alongside
			// AXON's own (which remains the default vault contract).
			obs := deps.profile.Interop.ObsidianMCP

			if printOnly {
				servers := map[string]any{clients.ServerName: p.AxonEntry()}
				if obs.Configured() {
					servers["obsidian"] = clients.Entry(obs.Command, obs.Args, obs.Env)
				}
				fmt.Fprint(out, clients.PrintJSON(servers))
				return nil
			}

			// installInterop registers the optional Obsidian backend into the same
			// client config file (.mcp.json or claude_desktop_config.json).
			installInterop := func(path string) {
				if !obs.Configured() {
					return
				}
				entry := clients.Entry(obs.Command, obs.Args, obs.Env)
				if r, oerr := clients.InstallServer(path, "obsidian", entry); oerr != nil {
					fmt.Fprintf(out, "%s obsidian interop (FR-54): %v\n", st.Yellow(ui.IconWarn), oerr)
				} else {
					fmt.Fprintf(out, "%s Obsidian MCP backend: %s %s\n", st.Green(ui.IconOK), r.Action,
						st.Dim("(interop; AXON remains the default)"))
				}
			}

			switch client {
			case "code":
				res, werr := ensureClaudeWiring(deps, gf)
				if werr != nil {
					return werr
				}
				if len(res.Created) > 0 {
					fmt.Fprintf(out, "%s Claude Code: wrote %d .claude file(s) under %s\n",
						st.Green(ui.IconOK), len(res.Created), st.Cyan(deps.paths.VaultPath))
				} else {
					fmt.Fprintf(out, "%s Claude Code: wiring already present under %s\n",
						st.Cyan(ui.IconAlready), st.Cyan(deps.paths.VaultPath))
				}
				installInterop(filepath.Join(deps.paths.VaultPath, ".claude", ".mcp.json"))
				fmt.Fprintln(out, st.Dim("Open Claude Code in the vault to use the AXON tools, hooks and skills."))
				return nil

			case "desktop":
				cfgPath := os.Getenv("AXON_DESKTOP_CONFIG") // test/override seam
				if cfgPath == "" {
					cfgPath, err = clients.DesktopConfigPath()
					if err != nil {
						return err
					}
				}
				r, ierr := clients.InstallDesktop(cfgPath, p)
				if ierr != nil {
					return ierr
				}
				fmt.Fprintf(out, "%s Claude Desktop: %s %s %s\n", st.Green(ui.IconOK), r.Action,
					st.Cyan(r.Path), st.Dim(fmt.Sprintf("(profile %q)", deps.name)))
				installInterop(cfgPath)
				if r.Action != "unchanged" {
					fmt.Fprintf(out, "%s %s\n", st.Yellow(ui.IconArrow), st.Dim("Restart Claude Desktop to load the AXON tools."))
				}
				fmt.Fprintln(out, st.Dim("Note: Desktop gets AXON's tools only — no hooks/skills/profile injection."))
				fmt.Fprintln(out, st.Dim("Keep all vault edits in the AXON tools (they stay wikilink-safe)."))
				return nil

			default:
				return fmt.Errorf("unknown --client %q (use code|desktop)", client)
			}
		},
	}
	cmd.Flags().StringVar(&client, "client", "", "client to wire: code|desktop (required unless --print)")
	cmd.Flags().BoolVar(&printOnly, "print", false, "print the registration JSON instead of writing it")
	return cmd
}

// mcpServeOptions are the `axon mcp` serve flags. An interactive client
// launches the server with none of them; an agentic automation run sets the
// tool filter and, when it can write, the write scope.
type mcpServeOptions struct {
	toolsCSV    string
	dryRun      bool
	writePath   string
	writeMarker string
}

// apply folds the flags into the server's dependencies. A write marker without
// a write path is refused: starting unscoped would give a caller that meant to
// be confined the whole vault.
func (o mcpServeOptions) apply(deps mcp.Deps) (mcp.Deps, error) {
	if o.writeMarker != "" && o.writePath == "" {
		return deps, fmt.Errorf("--write-marker requires --write-path")
	}
	if o.toolsCSV != "" {
		deps.ToolFilter = strings.Split(o.toolsCSV, ",")
	}
	deps.DryRun = o.dryRun
	deps.WriteScope = mcp.WriteScope{Path: o.writePath, Marker: o.writeMarker}
	return deps, nil
}
