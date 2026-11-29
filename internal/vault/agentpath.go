package vault

import (
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// instructionFiles are loaded as standing instructions by Claude Code from the
// working directory and its subtrees. A file an agent creates under one of
// these names rewrites the rules for the next session.
var instructionFiles = []string{"CLAUDE.md", "CLAUDE.local.md"}

// foldSegment reduces one path segment to the form in which filesystems that
// alias names would compare it: format characters removed (HFS+ ignores
// zero-width joiners and the like), compatibility forms unified (fullwidth
// letters), trailing dots and spaces dropped (NTFS and SMB shares). Case is
// left to strings.EqualFold at the comparison, which applies Unicode simple
// folding — the rule that makes "ſ" (U+017F) equal "s", as APFS does.
// strings.ToLower is not a substitute: it maps ſ to itself.
func foldSegment(seg string) string {
	seg = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, seg)
	return strings.TrimRight(norm.NFKC.String(seg), ". ")
}

// isSystemSegment reports whether a path segment names a system directory.
func isSystemSegment(seg string) bool {
	folded := foldSegment(seg)
	for name := range systemDirs {
		if strings.EqualFold(folded, name) {
			return true
		}
	}
	return false
}

// cleanSegments splits a vault-relative path into its cleaned segments.
func cleanSegments(rel string) []string {
	return strings.Split(filepath.ToSlash(filepath.Clean(filepath.FromSlash(rel))), "/")
}

// IsSystemPath reports whether a vault-relative path has any segment inside a
// system directory (.obsidian, .axon, .claude, .git, .trash), comparing names
// the way an aliasing filesystem would (see foldSegment). The MCP boundary
// uses this to refuse agent-supplied writes into configuration/instruction
// directories — a prompt-injected agent writing .claude/CLAUDE.md would
// otherwise rewrite its own rules for the next session. AXON's internal
// writers (review queue, scaffolding) legitimately use these directories and
// call the FS helpers directly.
func IsSystemPath(rel string) bool {
	for _, seg := range cleanSegments(rel) {
		if isSystemSegment(seg) {
			return true
		}
	}
	return false
}

// AgentPathReason says why an agent-supplied vault path is off limits, or ""
// when it is not. It is wider than IsSystemPath on purpose. Agents author
// notes; nothing they legitimately write is a hidden file or directory
// (.mcp.json and .env configure what a session may run and know), and nothing
// is named like an instruction file. This is the lexical half; FS.AgentPathReason
// adds what the path actually resolves to.
func AgentPathReason(rel string) string {
	segs := cleanSegments(rel)
	for _, seg := range segs {
		if isSystemSegment(seg) {
			return "targets a vault system directory"
		}
		if folded := foldSegment(seg); seg != "." && (strings.HasPrefix(folded, ".") || strings.HasPrefix(seg, ".")) {
			return "targets a hidden file or directory"
		}
	}
	base := foldSegment(segs[len(segs)-1])
	for _, name := range instructionFiles {
		if strings.EqualFold(base, name) {
			return "targets an agent instruction file (" + name + ")"
		}
	}
	return ""
}

// AgentPathReason applies the lexical rules and then checks where the path
// resolves on disk, because name rules cannot predict every alias: a symlink
// inside the vault pointing at .obsidian passes them all, and so would any
// filesystem-specific spelling they did not anticipate.
func (v *FS) AgentPathReason(rel string) string {
	if reason := AgentPathReason(rel); reason != "" {
		return reason
	}
	rootReal, err := filepath.EvalSymlinks(v.root)
	if err != nil {
		return "" // no vault on disk yet; nothing to resolve into
	}
	// The identities of the system directories that exist at the vault root.
	var system []os.FileInfo
	for name := range systemDirs {
		if info, err := os.Stat(filepath.Join(rootReal, name)); err == nil {
			system = append(system, info)
		}
	}
	// Walk the path's existing prefixes, shallowest first.
	cur := v.root
	for _, seg := range cleanSegments(rel) {
		cur = filepath.Join(cur, seg)
		info, err := os.Stat(cur)
		if err != nil {
			break // the rest does not exist yet, so it aliases nothing
		}
		for _, sys := range system {
			if os.SameFile(info, sys) {
				return "resolves to a vault system directory"
			}
		}
		// A symlink deeper into a system directory, or into a hidden one.
		real, err := filepath.EvalSymlinks(cur)
		if err != nil {
			continue
		}
		if relReal, err := filepath.Rel(rootReal, real); err == nil && relReal != "." && !strings.HasPrefix(relReal, "..") {
			if reason := AgentPathReason(filepath.ToSlash(relReal)); reason != "" {
				return "resolves to a path that " + reason
			}
		}
	}
	return ""
}
