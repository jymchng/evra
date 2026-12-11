package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// teaKeyMsg builds a rune key message for tests.
func teaKeyMsg(r string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(r)}
}

func TestFilterSlashEmpty(t *testing.T) {
	t.Parallel()
	if got := filterSlash(""); len(got) != len(slashCommands) {
		t.Fatalf("empty filter should match all: %d", len(got))
	}
}

func TestFilterSlashNarrows(t *testing.T) {
	t.Parallel()
	got := filterSlash("/cl")
	for _, c := range got {
		if !strings.Contains(c.Name, "cl") {
			t.Fatalf("bad match %q", c.Name)
		}
	}
	if len(got) == 0 {
		t.Fatal("expected matches for /cl")
	}
}

func TestFilterSlashNoMatch(t *testing.T) {
	t.Parallel()
	if got := filterSlash("/zzz"); len(got) != 0 {
		t.Fatalf("expected no matches, got %d", len(got))
	}
}

func TestSlashMenuRendersCursor(t *testing.T) {
	t.Parallel()
	st := newStyles(true)
	got := slashMenu("/c", 0, 80, st)
	if !strings.Contains(got, "❯") {
		t.Fatalf("menu missing cursor:\n%s", got)
	}
	if !strings.Contains(got, "/clear") && !strings.Contains(got, "/help") {
		t.Fatalf("menu missing commands:\n%s", got)
	}
}

func TestSlashMenuSelectedMoves(t *testing.T) {
	t.Parallel()
	st := newStyles(true)
	got := slashMenu("", 1, 80, st)
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	if len(lines) < 2 {
		t.Fatalf("menu too short:\n%s", got)
	}
	if !strings.Contains(lines[1], "❯") {
		t.Fatalf("row 1 should carry the cursor:\n%s", got)
	}
	if strings.Contains(lines[0], "❯") {
		t.Fatalf("row 0 should not carry the cursor:\n%s", got)
	}
}

func TestSelectedSlash(t *testing.T) {
	t.Parallel()
	cmd, ok := selectedSlash("/he", 0)
	if !ok || cmd.Name != "/help" {
		t.Fatalf("got %v ok=%v", cmd, ok)
	}
	if _, ok := selectedSlash("/zzz", 0); ok {
		t.Fatal("no-match selection should fail")
	}
}

func TestMenuOpenOnSlash(t *testing.T) {
	m := newModel(plainOpts())
	mm, _ := m.Update(teaKeyMsg("/"))
	m2 := mm.(model)
	if !m2.menuOpen {
		t.Fatal("menu did not open on /")
	}
	// Typing more after "/" keeps it open while the text still starts with /.
	m2.input.SetValue("/h")
	mm, _ = m2.Update(teaKeyMsg("x"))
	m3 := mm.(model)
	if !m3.menuOpen {
		t.Fatal("menu should stay open while input starts with /")
	}
	// Removing the slash closes it.
	m3.input.SetValue("hello")
	mm, _ = m3.Update(teaKeyMsg("x"))
	m4 := mm.(model)
	if m4.menuOpen {
		t.Fatal("menu should close when input no longer starts with /")
	}
}

func TestMenuNavigateAndSelect(t *testing.T) {
	m := newModel(plainOpts())
	mm, _ := m.Update(teaKeyMsg("/"))
	m1 := mm.(model)
	mm, _ = m1.Update(teaKeyMsg("down"))
	m2 := mm.(model)
	if m2.menuSel != 1 {
		t.Fatalf("menuSel %d", m2.menuSel)
	}
	// esc closes without executing.
	mm, _ = m2.Update(teaKeyMsg("esc"))
	m3 := mm.(model)
	if m3.menuOpen {
		t.Fatal("esc did not close the menu")
	}
}

func TestExecModeCommand(t *testing.T) {
	m := newModel(plainOpts())
	before := m.opts.Mode
	m.execCommand("/mode")
	if m.opts.Mode == before {
		t.Fatalf("mode did not change: %s", m.opts.Mode)
	}
}

func TestExecClearCommand(t *testing.T) {
	m := newModel(plainOpts())
	m.width, m.height = 100, 30
	m.history = append(m.history, "garbage")
	m.execCommand("/clear")
	joined := strings.Join(m.history, "")
	if strings.Contains(joined, "garbage") {
		t.Fatalf("clear did not reset history:\\n%s", joined)
	}
	if !strings.Contains(joined, headerMarker) || !strings.Contains(m.View(), "OnlyBash") {
		t.Fatalf("clear should restore the header:\\n%s", m.View())
	}
}
