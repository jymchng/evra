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

// immediateCommands run at once while a turn is running, as Claude Code's
// "immediate" commands do: they open a panel or picker, show information, or
// change a setting the next turn reads, and none of them starts a turn or
// rewrites the conversation. Everything else (/clear, /compact, /rewind,
// /resume, /branch, /init, skills, prompts) waits in the queue.
var immediateCommands = map[string]bool{
	"/help": true, "/model": true, "/status": true, "/config": true,
	"/usage": true, "/cost": true, "/context": true, "/effort": true,
	"/mcp": true, "/memory": true, "/skills": true, "/tasks": true,
	"/doctor": true, "/keybindings": true, "/statusline": true,
	"/theme": true, "/color": true, "/permissions": true,
	"/allowed-tools": true, "/diff": true, "/copy": true, "/btw": true,
	"/autocompact": true, "/rename": true, "/export": true,
	"/quit": true, "/exit": true,
}

func immediateCommand(name string) bool { return immediateCommands[name] }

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
	if name, args, ok := m.slashLine(text); ok {
		cmd := m.execCommandArgs(name, args)
		if !m.canDrainQueue() {
			return cmd
		}
		return tea.Sequence(cmd, func() tea.Msg { return advanceQueue{} })
	}
	if strings.HasPrefix(text, "!") && len(text) > 1 {
		return m.startShell(strings.TrimSpace(text[1:]))
	}
	m.addPrompt(text)
	if m.goal != nil {
		m.goal.paused = false
	}
	m.startTurn()
	return m.submit(text)
}
