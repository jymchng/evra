package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jymchng/evra/internal/core"
)

// execCommand runs a slash command against the live client. Every command is a
// real operation; results are appended to the transcript like any other turn.
func (m *model) execCommand(name string) tea.Cmd {
	switch name {
	case "/help":
		m.history = append(m.history, m.helpView()+"\n")
		return nil
	case "/agents":
		m.commandStart = time.Now()
		return m.listCommand("agents", func(ctx context.Context) (string, error) {
			agents, err := m.opts.Client.ListAgents(ctx, nil)
			if err != nil {
				return "", err
			}
			if len(agents) == 0 {
				return "no agents", nil
			}
			var b strings.Builder
			for _, a := range agents {
				fmt.Fprintf(&b, "%s  %s  model=%s mode=%s", a.ID, a.Name, a.Model, a.Execution.Mode)
				b.WriteString("\n")
			}
			return strings.TrimRight(b.String(), "\n"), nil
		})
	case "/tasks":
		m.commandStart = time.Now()
		return m.listCommand("tasks", func(ctx context.Context) (string, error) {
			tasks, err := m.opts.Client.ListTasks(ctx, nil)
			if err != nil {
				return "", err
			}
			if len(tasks) == 0 {
				return "no tasks", nil
			}
			var b strings.Builder
			for _, t := range tasks {
				fmt.Fprintf(&b, "%s  %s  %s", t.ID, t.State, truncate(t.Input, 50))
				b.WriteString("\n")
			}
			return strings.TrimRight(b.String(), "\n"), nil
		})
	case "/sessions":
		m.commandStart = time.Now()
		return m.listCommand("sessions", func(ctx context.Context) (string, error) {
			sessions, err := m.opts.Client.ListSessions(ctx, map[string]string{"alive": "true"})
			if err != nil {
				return "", err
			}
			if len(sessions) == 0 {
				return "no live sessions", nil
			}
			var b strings.Builder
			for _, s := range sessions {
				fmt.Fprintf(&b, "%s  %s  %s", s.ID, s.AgentID, s.Status)
				b.WriteString("\n")
			}
			return strings.TrimRight(b.String(), "\n"), nil
		})
	case "/subagents":
		// Fall back to the last task so the command works between turns.
		taskID := m.taskID
		if taskID == "" {
			taskID = m.lastTaskID
		}
		if taskID == "" {
			m.history = append(m.history, m.styles.dim.Render("  no task yet in this session")+"\n\n")
			return nil
		}
		seen := append([]string(nil), m.delegatedAgents...)
		m.commandStart = time.Now()
		return m.listCommand("subagents", func(ctx context.Context) (string, error) {
			if m.opts.Client == nil {
				return "", fmt.Errorf("no API client configured")
			}
			subs, err := m.opts.Client.Subagents(ctx, taskID)
			if err != nil {
				return "", err
			}
			text := RenderSubagents(subs)
			// Delegations observed on the event stream whose child task is not
			// yet in the store are called out so they are not invisible.
			if pending := pendingDelegations(subs, seen); len(pending) > 0 {
				text += "\n  pending: " + strings.Join(pending, ", ")
			}
			return text, nil
		})
	case "/mode":
		m.opts.Mode = nextMode(m.opts.Mode)
		m.applyMode()
		m.history = append(m.history, m.styles.dim.Render(
			fmt.Sprintf("  mode → %s (shift+tab to cycle)", m.opts.Mode))+"\n\n")
		return nil
	case "/clear":
		m.history = m.history[:0]
		m.scroll = 0
		m.history = append(m.history, RenderHeader(m.opts, 80))
		return nil
	case "/quit":
		return tea.Quit
	default:
		m.history = append(m.history, m.styles.red.Render("  unknown command "+name)+"\n\n")
		return nil
	}
}

// listCommand fetches data in the background and appends the result.
func (m *model) listCommand(label string, fetch func(context.Context) (string, error)) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		text, err := fetch(ctx)
		if err != nil {
			return commandResultMsg{label: label, err: err}
		}
		return commandResultMsg{label: label, text: text}
	}
}

// pendingDelegations returns the agent ids seen on `task` tool calls that do
// not (yet) have a corresponding child task in the fetched list.
func pendingDelegations(tasks []*core.Task, seen []string) []string {
	have := make(map[string]bool, len(tasks))
	for _, t := range tasks {
		have[t.AgentID] = true
	}
	var out []string
	for _, id := range seen {
		if !have[id] {
			have[id] = true
			out = append(out, id)
		}
	}
	return out
}

// commandResultMsg carries the outcome of a slash command fetch.
type commandResultMsg struct {
	label string
	text  string
	err   error
}
