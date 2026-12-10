package tui

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/jymchng/evra/internal/core"
)

func plainOpts() Options {
	return Options{
		AgentID:   "agt_1",
		Model:     "claude-sonnet-5-5",
		Mode:      core.ModeAutonomous,
		Version:   "0.1.0",
		Workspace: "/home/user/project",
		Plain:     true,
		Out:       &bytes.Buffer{},
	}
}

func TestRenderHeaderPlain(t *testing.T) {
	t.Parallel()
	got := RenderHeader(plainOpts(), 80)
	for _, want := range []string{"EVRA v0.1.0", "claude-sonnet-5-5", "autonomous", "freehand", "/home/user/project"} {
		if !strings.Contains(got, want) {
			t.Fatalf("header missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "\x1b[") {
		t.Fatalf("plain header contains ANSI: %q", got)
	}
}

func TestRenderHeaderStyledHasLogo(t *testing.T) {
	t.Parallel()
	o := plainOpts()
	o.Plain = false
	got := RenderHeader(o, 80)
	if !strings.Contains(got, "▐▛███▛█") {
		t.Fatalf("missing logo:\n%s", got)
	}
}

func TestRenderUserTurn(t *testing.T) {
	t.Parallel()
	got := RenderUserTurn(plainOpts(), "hello world")
	if !strings.HasPrefix(got, "❯ hello world") {
		t.Fatalf("got %q", got)
	}
}

func TestRenderAssistantHangingIndent(t *testing.T) {
	t.Parallel()
	got := RenderAssistant(plainOpts(), "the quick brown fox jumps over the lazy dog and keeps running", 30)
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	if !strings.HasPrefix(lines[0], "● ") {
		t.Fatalf("first line %q", lines[0])
	}
	for _, l := range lines[1:] {
		if !strings.HasPrefix(l, "  ") {
			t.Fatalf("continuation %q lacks hanging indent", l)
		}
	}
}

func TestRenderStatus(t *testing.T) {
	t.Parallel()
	got := RenderStatus(plainOpts(), "Thought", 4*time.Second, 1)
	if !strings.Contains(got, "Thought for 4s, 1 tool call") {
		t.Fatalf("got %q", got)
	}
	got = RenderStatus(plainOpts(), "Thought", 65*time.Second, 3)
	if !strings.Contains(got, "1m05s") || !strings.Contains(got, "3 tool calls") {
		t.Fatalf("got %q", got)
	}
}

func TestRenderCost(t *testing.T) {
	t.Parallel()
	got := RenderCost(plainOpts(), "Brewed", 18*time.Second, 12400, 0.04)
	for _, want := range []string{"Brewed for 18s", "12.4k tokens", "$0.04"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %q", want, got)
		}
	}
}

func TestRenderFooter(t *testing.T) {
	t.Parallel()
	got := RenderFooter(plainOpts(), core.ModeAutonomous, 34, 0.04, 2)
	if !strings.Contains(got, "AUTONOMOUS") {
		t.Fatalf("missing mode chip: %q", got)
	}
	if !strings.Contains(got, "⏵⏵ auto mode on (shift+tab to cycle)") {
		t.Fatalf("missing footer text: %q", got)
	}
}

func TestRenderTool(t *testing.T) {
	t.Parallel()
	got := RenderTool(plainOpts(), "bash", "ls -la")
	if !strings.Contains(got, "⏺ bash") || !strings.Contains(got, "ls -la") {
		t.Fatalf("got %q", got)
	}
}

func TestRenderEvent(t *testing.T) {
	t.Parallel()
	o := plainOpts()
	if got := RenderEvent(o, &core.Event{Type: "tool.start", Data: map[string]any{"tool": "bash", "command": "go test"}}); !strings.Contains(got, "bash") {
		t.Fatalf("tool.start: %q", got)
	}
	if got := RenderEvent(o, &core.Event{Type: "task.failed", Data: map[string]any{}}); !strings.Contains(got, "failed") {
		t.Fatalf("task.failed: %q", got)
	}
	if got := RenderEvent(o, &core.Event{Type: "unrelated"}); got != "" {
		t.Fatalf("unexpected output %q", got)
	}
}

func TestHumanTokens(t *testing.T) {
	t.Parallel()
	cases := map[int64]string{
		950:     "950",
		12400:   "12.4k",
		1500000: "1.5M",
	}
	for in, want := range cases {
		if got := humanTokens(in); got != want {
			t.Fatalf("%d: got %q want %q", in, got, want)
		}
	}
}

func TestWrap(t *testing.T) {
	t.Parallel()
	got := wrap("aaa bbb ccc ddd", 7)
	if got != "aaa bbb\nccc ddd" {
		t.Fatalf("got %q", got)
	}
}

func TestNextMode(t *testing.T) {
	t.Parallel()
	if got := nextMode(core.ModeGuided); got != core.ModeAdaptive {
		t.Fatalf("guided -> %s", got)
	}
	if got := nextMode(core.ModeAutonomous); got != core.ModeGuided {
		t.Fatalf("autonomous -> %s", got)
	}
}

func TestModeChipUpper(t *testing.T) {
	t.Parallel()
	got := RenderFooter(plainOpts(), core.ModeGuided, 0, 0, 0)
	if !strings.Contains(got, "GUIDED") {
		t.Fatalf("got %q", got)
	}
}

func TestPlainForcedRespectsNoColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	if !plainForced(&bytes.Buffer{}) {
		t.Fatal("NO_COLOR should force plain output")
	}
}

func TestViewHasFramingRules(t *testing.T) {
	t.Parallel()
	o := plainOpts()
	m := newModel(o)
	m.width, m.height = 80, 30
	view := m.View()
	if !strings.Contains(view, "----") && !strings.Contains(view, "─") {
		t.Fatalf("input frame missing:\n%s", view)
	}
	if !strings.Contains(view, "❯") {
		t.Fatalf("prompt marker missing:\n%s", view)
	}
}
