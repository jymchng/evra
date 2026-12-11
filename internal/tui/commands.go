package tui

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// execCommand runs a slash command against the live client. Every command is a
// real operation; results are appended to the transcript like any other turn.
func (m *model) execCommand(name string) tea.Cmd {
	switch name {
	case "/help":
		m.history = append(m.history, m.helpView()+"\n")
		return nil
	case "/model":
		return m.openModelPicker()
	case "/clear":
		m.history = m.history[:0]
		m.scroll = 0
		m.history = append(m.history, headerMarker)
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

// commandResultMsg carries the outcome of a slash command fetch.
type commandResultMsg struct {
	label string
	text  string
	err   error
}
