package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jymchng/onlybash/internal/core"
)

func TestSplitLines(t *testing.T) {
	t.Parallel()
	got := splitLines("one\r\ntwo\nthree\n")
	want := []string{"one", "two", "three"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("line %d: %q != %q", i, got[i], want[i])
		}
	}
}

func TestComposedInputJoinsPasteAndTail(t *testing.T) {
	t.Parallel()
	m := newModel(plainOpts())
	m.pasteHead = []string{"line one", "line two"}
	m.input.SetValue("line three")
	if got := m.composedInput(); got != "line one\nline two\nline three" {
		t.Fatalf("got %q", got)
	}
}

func TestComposedInputDropsBlankRows(t *testing.T) {
	t.Parallel()
	m := newModel(plainOpts())
	m.pasteHead = []string{"a", "", "b"}
	m.input.SetValue("  ")
	if got := m.composedInput(); got != "a\nb" {
		t.Fatalf("got %q", got)
	}
}

func TestMultiLinePasteIsPreserved(t *testing.T) {
	m := newModel(plainOpts())
	// A bracketed paste with newlines must not be flattened to spaces.
	paste := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("alpha\nbeta\ngamma"), Paste: true}
	mm, _ := m.Update(paste)
	m2 := mm.(model)
	if len(m2.pasteHead) != 3 {
		t.Fatalf("pasteHead = %v", m2.pasteHead)
	}
	if got := m2.composedInput(); got != "alpha\nbeta\ngamma" {
		t.Fatalf("composed %q", got)
	}
}

func TestSingleLinePasteGoesToInput(t *testing.T) {
	m := newModel(plainOpts())
	paste := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("no newline"), Paste: true}
	mm, _ := m.Update(paste)
	m2 := mm.(model)
	if len(m2.pasteHead) != 0 {
		t.Fatalf("unexpected head rows: %v", m2.pasteHead)
	}
}

func TestRenderInputFrameLines(t *testing.T) {
	t.Parallel()
	got := RenderInputFrameLines(plainOpts(), []string{"❯ first", "second"}, 40, core.ModeAutonomous, false, 0)
	if !strings.Contains(got, "❯ first") || !strings.Contains(got, "  second") {
		t.Fatalf("stacked rows missing:\n%s", got)
	}
	if strings.Contains(got, "\x1b[") {
		t.Fatalf("plain frame has ANSI: %q", got)
	}
}

func TestStashReplacesDraftAndRestoresPaste(t *testing.T) {
	m := newModel(plainOpts())
	key := tea.KeyMsg{Type: tea.KeyCtrlS}
	m.input.SetValue("first draft")
	m = update(t, m, key)
	if m.input.Value() != "" || !strings.Contains(m.View(), "draft stashed") {
		t.Fatal(m.View())
	}
	m.pasteHead = []string{"  line one", ""}
	m.input.SetValue("last line ")
	m.input.SetCursor(3)
	m = update(t, m, key, key)
	if len(m.pasteHead) != 2 || m.pasteHead[0] != "  line one" || m.pasteHead[1] != "" || m.input.Value() != "last line " || m.input.Position() != 3 || m.stashedDraft != nil {
		t.Fatal(m.inputLines())
	}
}

func TestStashShellMode(t *testing.T) {
	m := newModel(plainOpts())
	key := tea.KeyMsg{Type: tea.KeyCtrlS}
	m = update(t, m, keyMsg("!"), keyMsg("echo hello"), key)
	if m.shellMode {
		t.Fatal("stashing a shell command left the composer in shell mode")
	}
	m = update(t, m, key)
	if !m.shellMode || m.input.Value() != "echo hello" {
		t.Fatal(m.View())
	}
}
