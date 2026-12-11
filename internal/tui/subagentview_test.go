package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jymchng/evra/internal/core"
)

func TestRenderFooterWithSubagents(t *testing.T) {
	t.Parallel()
	st := newStyles(true)
	entries := []subagentEntry{
		{AgentID: "agt_alpha", State: core.TaskCompleted, Brief: "say ALPHA"},
		{AgentID: "agt_beta", State: core.TaskRunning, Brief: "say BETA"},
	}
	got, spans := renderFooterWithSubagents(plainOpts(), st, entries, 0, 80, 2, core.ModeAutonomous, 0, false)
	if !strings.Contains(got, "agt_alpha") || !strings.Contains(got, "say ALPHA") {
		t.Fatalf("missing entry:\n%s", got)
	}
	if !strings.Contains(got, "◉") || !strings.Contains(got, "◐") {
		t.Fatalf("state markers missing:\n%s", got)
	}
	// One span for the `← N agents` segment plus one per subagent row.
	if len(spans) != 3 {
		t.Fatalf("want 3 spans, got %d: %+v", len(spans), spans)
	}
	if spans[0].Index != -1 {
		t.Fatalf("agents segment span: %+v", spans[0])
	}
	if spans[2].Index != 1 {
		t.Fatalf("span index: %+v", spans[2])
	}
}

func TestHitTestFooter(t *testing.T) {
	t.Parallel()
	spans := []footerSpan{{Line: 2, Col: 0, End: 20, Index: 0}, {Line: 3, Col: 0, End: 20, Index: 1}}
	if got := hitTestFooter(spans, 3, 5); got != 1 {
		t.Fatalf("got %d, want 1", got)
	}
	if got := hitTestFooter(spans, 3, 40); got != noHit {
		t.Fatalf("out of range click got %d, want noHit", got)
	}
	if got := hitTestFooter(spans, 9, 1); got != noHit {
		t.Fatalf("wrong line got %d, want noHit", got)
	}
}

func TestRenderTranscriptOverlay(t *testing.T) {
	t.Parallel()
	entry := subagentEntry{AgentID: "agt_alpha"}
	entries := []map[string]any{
		{"role": "user", "content": "say ALPHA"},
		{"role": "assistant", "content": "ALPHA"},
	}
	got := renderTranscriptOverlay(plainOpts(), newStyles(true), entry, entries, 80, 30, nil, 0)
	for _, want := range []string{"agt_alpha", "❯ say ALPHA", "● ALPHA", "esc close"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestRenderTranscriptOverlayError(t *testing.T) {
	t.Parallel()
	got := renderTranscriptOverlay(plainOpts(), newStyles(true), subagentEntry{AgentID: "a"},
		nil, 80, 30, errTest("boom"), 0)
	if !strings.Contains(got, "boom") {
		t.Fatalf("error not shown:\n%s", got)
	}
}

func TestRenderTranscriptOverlayEmpty(t *testing.T) {
	t.Parallel()
	got := renderTranscriptOverlay(plainOpts(), newStyles(true), subagentEntry{AgentID: "a"}, nil, 80, 30, nil, 0)
	if !strings.Contains(got, "empty transcript") {
		t.Fatalf("got:\n%s", got)
	}
}

func TestSubagentOpenOnMouseClick(t *testing.T) {
	m := newModel(plainOpts())
	m.footerSpans = []footerSpan{{Line: 5, Col: 0, End: 20, Index: 0}}
	mm, cmd := m.handleMouse(teaMouseClick(5, 3))
	m2 := mm.(model)
	if cmd == nil {
		t.Fatal("expected a command from the click")
	}
	msg := cmd()
	if _, ok := msg.(subagentOpenMsg); !ok {
		t.Fatalf("got %T", msg)
	}
	_ = m2
}

func TestOverlayEscCloses(t *testing.T) {
	m := newModel(plainOpts())
	m.overlay = &overlayState{entry: subagentEntry{AgentID: "a"}}
	mm, _ := m.Update(teaKey("esc"))
	m2 := mm.(model)
	if m2.overlay != nil {
		t.Fatal("esc did not close the overlay")
	}
}

func errTest(s string) error { return &testErr{s} }

type testErr struct{ s string }

func (e *testErr) Error() string { return e.s }

func teaKey(k string) tea.KeyMsg {
	switch k {
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
}

func teaMouseClick(y, x int) tea.MouseMsg {
	return tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: x, Y: y}
}
