package tui

import (
	"strings"
	"testing"

	"github.com/jymchng/onlybash/internal/client"
	"github.com/jymchng/onlybash/internal/mcp"
)

func TestMCPPanel(t *testing.T) {
	t.Parallel()
	m := newModel(plainOpts())
	m.width, m.height = 100, 40
	m.openMCPSheet()
	if v := m.View(); !strings.Contains(v, "MCP servers") || !strings.Contains(v, "Checking servers…") {
		t.Fatalf("loading:\n%s", v)
	}
	m.applyMCP(mcpLoadedMsg{show: true, list: &client.MCPList{Servers: []mcp.Status{
		{Name: "search", Scope: mcp.ScopeUser, State: mcp.StateFailed, Transport: "stdio", Target: "search-mcp", Error: "exit 1"},
		{Name: "calc", Scope: mcp.ScopeProject, State: mcp.StateConnected, Transport: "stdio", Target: "calc-mcp", Tools: []string{"add"}},
		{Name: "docs", Scope: mcp.ScopeProject, State: mcp.StateNeedsApproval, Transport: "http", Target: "https://example.test/mcp"},
	}}})
	v := m.View()
	for _, w := range []string{"3 servers", "Project MCPs (.mcp.json)", "❯ ✔ calc     1 tool", "⚠ docs     needs approval", "User MCPs", "✘ search   failed", "enter to view · esc to close"} {
		if !strings.Contains(v, w) {
			t.Fatalf("missing %q:\n%s", w, v)
		}
	}
	m = pressKeys(t, m, kDown, kEnter)
	v = m.View()
	for _, w := range []string{"docs", "MCP server", "Status:", "needs-approval", "URL:", "https://example.test/mcp", "❯ Approve in this project", "Deny in this project", "Back"} {
		if !strings.Contains(v, w) {
			t.Fatalf("page missing %q:\n%s", w, v)
		}
	}
	m = pressKeys(t, m, kEsc, kUp, kEnter, kEnter)
	if v := m.View(); !strings.Contains(v, "Tools") || !strings.Contains(v, "mcp__calc__add") {
		t.Fatalf("tools:\n%s", v)
	}
	m = pressKeys(t, m, kEsc, kEsc, kEsc)
	if m.mcpPanel != nil {
		t.Fatal("still open")
	}
}
