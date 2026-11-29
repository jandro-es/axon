package main

import (
	"testing"

	"github.com/jandro-es/axon/internal/mcp"
)

// The agentic adapter starts `axon mcp --tools … --write-path=… --write-marker=…`.
// If the flags did not reach mcp.Deps the server would run unscoped and the
// enforcement in internal/mcp would never fire.
func TestMCPServeOptionsApplyTheWriteScope(t *testing.T) {
	deps, err := mcpServeOptions{
		toolsCSV: "vault_read,vault_patch", writePath: "03-Resources/big page.md", writeMarker: "summary",
	}.apply(mcp.Deps{})
	if err != nil {
		t.Fatal(err)
	}
	if deps.WriteScope != (mcp.WriteScope{Path: "03-Resources/big page.md", Marker: "summary"}) {
		t.Errorf("scope = %+v", deps.WriteScope)
	}
	if len(deps.ToolFilter) != 2 || deps.DryRun {
		t.Errorf("filter = %v, dryRun = %v", deps.ToolFilter, deps.DryRun)
	}
}

func TestMCPServeOptionsDefaultToNoScope(t *testing.T) {
	deps, err := mcpServeOptions{}.apply(mcp.Deps{})
	if err != nil {
		t.Fatal(err)
	}
	if deps.WriteScope != (mcp.WriteScope{}) || len(deps.ToolFilter) != 0 {
		t.Errorf("interactive server must be unscoped and unfiltered: %+v", deps)
	}
}

// A marker with no path is a broken caller. Starting unscoped would hand it
// the whole vault, so refuse to start instead.
func TestMCPServeOptionsRefuseAMarkerWithoutAPath(t *testing.T) {
	if _, err := (mcpServeOptions{writeMarker: "summary"}).apply(mcp.Deps{}); err == nil {
		t.Error("a write marker without a write path must be refused")
	}
}
