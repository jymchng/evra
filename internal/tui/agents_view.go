package tui

// The in-place agent view: a subagent or session transcript shown instead of
// the main conversation.

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jymchng/onlybash/internal/core"
)

// Agent view

// agentView holds the transcript shown while viewing an agent.
type agentView struct {
	entries []map[string]any
	err     error
	loading bool
}

// agentViewMsg carries a fetched transcript.
type agentViewMsg struct {
	key     string
	entries []map[string]any
	err     error
}

// loadView fetches the viewed agent's session transcript.
func (m model) loadView() tea.Cmd {
	c := m.opts.Client
	e := m.viewedEntry()
	if c == nil || e == nil {
		return nil
	}
	key, sessionID, taskID := m.viewKey, e.SessionID, e.TaskID
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if sessionID == "" && taskID != "" {
			if t, err := c.GetTask(ctx, taskID); err == nil {
				sessionID = t.SessionID
			}
		}
		if sessionID == "" {
			return agentViewMsg{key: key} // not started yet
		}
		tr, err := c.Transcript(ctx, sessionID)
		if err != nil {
			return agentViewMsg{key: key, err: err}
		}
		raw, _ := tr["entries"].([]any)
		entries := make([]map[string]any, 0, len(raw))
		for _, v := range raw {
			if mm, ok := v.(map[string]any); ok {
				entries = append(entries, mm)
			}
		}
		return agentViewMsg{key: key, entries: entries}
	}
}

// agentViewBody renders the viewed agent's conversation for the body area.
func (m model) agentViewBody(width int) string {
	st := m.styles
	e := m.viewedEntry()
	if e == nil {
		return ""
	}
	var b strings.Builder
	origin := "› From main"
	if e.TaskID == "" {
		origin = "› Session " + e.SessionID
	}
	b.WriteString(st.dim.Render(origin) + "\n")
	v := m.view
	switch {
	case v == nil || (v.loading && len(v.entries) == 0 && v.err == nil):
		b.WriteString(st.dim.Render("  Loading transcript…") + "\n")
	case v.err != nil && len(v.entries) == 0:
		b.WriteString(st.red.Render("✗ "+v.err.Error()) + "\n")
	}
	if v != nil {
		b.WriteString(renderTranscriptEntries(m.opts, st, v.entries, width))
	}
	if e.live() {
		glyph := m.spinnerGlyph()
		meta := shortDuration(e.elapsed(time.Now()))
		if e.Tokens > 0 {
			meta += " · ↓ " + humanTokens(e.Tokens) + " tokens"
		}
		b.WriteString("\n" + st.accent.Render(glyph) + st.dim.Render(" Working… ("+meta+")") + "\n")
		if e.Activity != "" {
			b.WriteString(st.dim.Render("  ⎿  "+e.Activity) + "\n")
		}
	} else if e.State == core.TaskFailed {
		b.WriteString("\n" + st.red.Render("✗ Failed: "+previewOneLine(e.Error)) + "\n")
	} else if e.State == core.TaskCancelled {
		b.WriteString("\n" + st.yellow.Render("■ Stopped") + "\n")
	}
	return b.String()
}

// renderTranscriptEntries renders session transcript entries with the same
// glyphs as the main conversation: ❯ user, ● assistant, ⎿ tool output.
func renderTranscriptEntries(o Options, st styles, entries []map[string]any, width int) string {
	var b strings.Builder
	for _, en := range entries {
		role, _ := en["role"].(string)
		content, _ := en["content"].(string)
		if strings.TrimSpace(content) == "" || role == "system" {
			continue
		}
		switch role {
		case "user":
			b.WriteString(RenderUserTurn(o, wrapPrompt(content, width)))
		case "tool":
			line := previewOneLine(toolContentPreview(content))
			b.WriteString(st.dim.Render("  ⎿  "+fitWidth(line, width-6)) + "\n")
		default:
			b.WriteString(RenderAssistant(o, content, width) + "\n")
		}
	}
	return b.String()
}

// toolContentPreview pulls a readable line out of a JSON tool result.
func toolContentPreview(s string) string {
	var obj map[string]any
	if json.Unmarshal([]byte(s), &obj) == nil {
		for _, k := range []string{"summary", "error", "answer", "stdout", "content", "status"} {
			if v, ok := obj[k].(string); ok && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
	}
	return strings.TrimSpace(s)
}
