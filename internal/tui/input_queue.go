package tui

import (
	"context"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *model) enqueue(text string) {
	m.queued = append(m.queued, text)
	m.input.Reset()
	m.pasteHead = nil
	m.menuOpen = false
	m.queuePlaceholder()
}
func (m *model) queuePlaceholder() {
	m.input.Placeholder = defaultPlaceholder
	if len(m.queued) > 0 {
		m.input.Placeholder = "Press up to edit queued messages"
	}
}

type queueCancelError struct {
	task string
	err  error
}

// Cancel the server task and let its terminal event release the queue.
func (m *model) cancelForQueue() tea.Cmd {
	if m.cancelRequested || !m.sendNow || m.taskID == "" || m.sessionID == "" || m.opts.Client == nil {
		return nil
	}
	m.cancelRequested = true
	id, c := m.taskID, m.opts.Client
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := c.CancelTask(ctx, id); err != nil {
			return queueCancelError{id, err}
		}
		return nil
	}
}

func (m model) canDrainQueue() bool {
	return len(m.queued) > 0 && !m.running && !m.compacting && !m.shellRunning && m.question == nil && m.overlay == nil && m.picker == nil && m.memoryPanel == nil && m.skillsPanel == nil && m.info == nil && m.mcpPanel == nil && m.autocompact == nil && m.bg == nil
}

type advanceQueue struct{}

func (m *model) dispatchQueued() tea.Cmd {
	text := m.queued[0]
	m.queued = m.queued[1:]
	m.queuePlaceholder()
	if name, args, ok := parseSlashLine(text, m.skillCmds...); ok {
		cmd := m.execCommandArgs(name, args)
		if !m.canDrainQueue() {
			return cmd
		}
		return tea.Sequence(cmd, func() tea.Msg { return advanceQueue{} })
	}
	if strings.HasPrefix(text, "!") && len(text) > 1 {
		return m.startShell(strings.TrimSpace(text[1:]))
	}
	m.history = append(m.history, RenderUserTurn(m.opts, wrapPrompt(text, m.contentWidth())))
	if m.goal != nil {
		m.goal.paused = false
	}
	m.startTurn()
	return m.submit(text)
}
