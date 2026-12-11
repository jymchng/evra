package tui

import (
	"strings"
	"testing"

	"github.com/jymchng/onlybash/internal/client"
)

func TestGoalFlow(t *testing.T) {
	t.Parallel()
	m := newModel(plainOpts())
	m.width, m.height = 100, 40
	m.goalCommand("")
	if v := m.View(); !strings.Contains(v, "Goal") || !strings.Contains(v, "No goal set") || !strings.Contains(v, "/goal <condition> to set one") {
		t.Fatalf("empty sheet:\n%s", v)
	}
	m = pressKeys(t, m, kEsc)
	m.running = true // the set keeps the running turn
	m.goalCommand("tests pass")
	h := strings.Join(m.history, "")
	if !strings.Contains(h, "❯ /goal tests pass") || !strings.Contains(h, "⎿  Goal set: tests pass") {
		t.Fatalf("set:\n%s", h)
	}
	if v := m.View(); !strings.Contains(v, "◎ /goal active (") {
		t.Fatalf("indicator:\n%s", v)
	}
	// Not met: the reason goes back and a turn starts.
	m.running = false
	m.sessionID = "ses_1"
	m.goal.turns = 1
	cmd := m.applyGoalCheck(goalCheckedMsg{res: &client.GoalCheck{Met: false, Reason: "No test run is shown."}})
	if cmd == nil || !m.running || !strings.Contains(strings.Join(m.history, ""), "◎ Goal not met yet: No test run is shown.") {
		t.Fatal("not-met path")
	}
	m.running = false
	m.goal.turns = 2
	m.applyGoalCheck(goalCheckedMsg{res: &client.GoalCheck{Met: true, Reason: "ok", Tokens: 300}})
	if m.goal != nil || !strings.Contains(strings.Join(m.history, ""), "✔ Goal achieved (") || !strings.Contains(strings.Join(m.history, ""), "· 2 turns · 300 tokens)") {
		t.Fatalf("met:\n%s", strings.Join(m.history, ""))
	}
	m.goalCommand("clear")
	if !strings.Contains(strings.Join(m.history, ""), "⎿  No goal set") {
		t.Fatal("clear")
	}
	if goalContinue("x", "y.") != "Goal check: «x» is not met yet: y. Keep working toward it and stop when it is met." {
		t.Fatal(goalContinue("x", "y."))
	}
}

func TestSettingsSheet(t *testing.T) {
	t.Setenv("ONLYBASH_HOME", t.TempDir())
	m := newModel(plainOpts())
	m.width, m.height = 100, 40
	m.openInfo("Status")
	v := m.View()
	for _, w := range []string{"Settings", "Status", "Config", "Usage", "Stats", "Version:", "Session kind:", "interactive", "MCP servers:", "←/→ to switch · esc to close"} {
		if !strings.Contains(v, w) {
			t.Fatalf("missing %q:\n%s", w, v)
		}
	}
	m = pressKeys(t, m, kRight)
	if v := m.View(); !strings.Contains(v, "Max output tokens:") || !strings.Contains(v, "onlybash config set") {
		t.Fatalf("config:\n%s", v)
	}
	m = pressKeys(t, m, kRight)
	if v := m.View(); !strings.Contains(v, "Context window") || !strings.Contains(v, "Estimated cost:") {
		t.Fatalf("usage:\n%s", v)
	}
	m = pressKeys(t, m, kEsc)
	if m.info != nil {
		t.Fatal("esc")
	}
}
