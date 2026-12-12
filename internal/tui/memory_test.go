package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestMemoryPanel(t *testing.T) {
	t.Setenv("ONLYBASH_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ONLYBASH_MANAGED_SETTINGS", filepath.Join(t.TempDir(), "settings.json"))
	t.Setenv("ONLYBASH_DISABLE_AUTO_MEMORY", "")

	opts := plainOpts()
	opts.Workspace = t.TempDir()
	if err := os.WriteFile(filepath.Join(opts.Workspace, "AGENTS.md"), []byte("project instructions"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := newModel(opts)
	m.width, m.height = 100, 40
	m.execCommand("/memory")
	view := m.View()
	for _, want := range []string{"Auto-memory  on", "User · ONLYBASH.md", "Project · AGENTS.md", "Auto memory · MEMORY.md"} {
		if !strings.Contains(view, want) {
			t.Errorf("missing %q in %s", want, view)
		}
	}
	if m.memoryPanel.toggleFocused || m.memoryPanel.selected != 1 || !strings.Contains(view, "Open learned notes folder") {
		t.Fatal("expected initial file focus and folder action")
	}
	m = pressKeys(t, m, tea.KeyMsg{Type: tea.KeyTab}, kSpace)
	if !strings.Contains(m.View(), "Auto-memory  off") || strings.Contains(m.View(), "Auto memory · MEMORY.md") {
		t.Fatalf("toggle failed: %s", m.View())
	}
	m = pressKeys(t, m, kDown, kEsc)
	if m.memoryPanel != nil {
		t.Fatal("Escape did not close the Memory panel")
	}

	opts.RemoteServer = true
	m = newModel(opts)
	m.execCommand("/memory")
	if m.memoryPanel != nil {
		t.Fatal("opened local memory panel with a remote server")
	}
}
