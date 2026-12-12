package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jymchng/onlybash/internal/core"
)

func TestQueuedCommandAndMessage(t *testing.T) {
	m := newModel(plainOpts())
	m.startTurn()
	m.taskID = "tsk_original"
	for _, key := range []string{"/help", "enter", "follow up", "enter"} {
		next, _ := m.Update(keyMsg(key))
		m = next.(model)
	}
	if len(m.queued) != 2 || m.queued[0] != "/help" || m.queued[1] != "follow up" {
		t.Fatalf("queue %q", m.queued)
	}
	next, _ := m.Update(keyMsg("up"))
	m = next.(model)
	if m.input.Value() != "follow up" || len(m.queued) != 1 {
		t.Fatalf("edit queue %q, draft %q", m.queued, m.input.Value())
	}
	next, _ = m.Update(keyMsg("enter"))
	m = next.(model)
	next, _ = m.Update(keyMsg("ctrl+x"))
	next, _ = next.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	m = next.(model)
	if !m.sendNow || !m.running || len(m.queued) != 2 {
		t.Fatal("send-now must wait for the active task to finish")
	}
	next, _ = m.Update(eventMsg{ev: &core.Event{TaskID: m.taskID, SessionID: "ses_original", Type: "task.cancelled"}})
	m = next.(model)
	if m.sessionID != "ses_original" || m.running || len(m.queued) != 1 {
		t.Fatalf("first queued command was not dispatched, pending %q", m.queued)
	}
	if m.info == nil {
		t.Fatal("queued help did not open")
	}
	next, _ = m.Update(keyMsg("esc"))
	m = next.(model)
	next, _ = m.Update(advanceQueue{})
	m = next.(model)
	if !m.running || len(m.queued) != 0 || !strings.Contains(strings.Join(m.history, ""), "follow up") {
		t.Fatal("follow-up missing")
	}
}

func TestAgentHubEntry(t *testing.T) {
	opts := plainOpts()
	opts.AgentHub = true
	m := newModel(opts)
	m.width, m.height = 100, 35
	if m.overlay == nil || !strings.Contains(m.View(), "Completed") {
		t.Fatal("agents should open its hub")
	}
	_, cmd := m.Update(keyMsg("esc"))
	if cmd == nil {
		t.Fatal("esc should close standalone hub")
	}
}
