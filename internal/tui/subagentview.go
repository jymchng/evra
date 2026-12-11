package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jymchng/evra/internal/core"
)

// subagentEntry is one clickable subagent shown in the footer. The footer row
// carries its index so a mouse click can resolve to a specific child.
type subagentEntry struct {
	AgentID   string
	SessionID string
	State     core.TaskState
	Brief     string // first line of the delegated input
}

// footerSpan records where a clickable region sits on one rendered footer line.
// Cols are 0-based byte offsets into the plain text of that line.
type footerSpan struct {
	Line int
	Col  int
	End  int
	// Index is the subagent entry this span opens; -1 means the agent hub.
	Index int
}

// subagentOpenMsg asks the model to show a subagent transcript.
type subagentOpenMsg struct{ index int }

// subagentTranscriptMsg carries a fetched transcript for the overlay.
type subagentTranscriptMsg struct {
	entry   subagentEntry
	entries []map[string]any
	err     error
}

// loadSubagents fetches the current task's children for the footer.
func (m model) loadSubagents() tea.Cmd {
	c := m.opts.Client
	taskID := m.taskID
	if taskID == "" {
		taskID = m.lastTaskID
	}
	if c == nil || taskID == "" {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		tasks, err := c.Subagents(ctx, taskID)
		if err != nil {
			return subagentsLoadedMsg{err: err}
		}
		out := make([]subagentEntry, 0, len(tasks))
		for _, t := range tasks {
			out = append(out, subagentEntry{
				AgentID:   t.AgentID,
				SessionID: t.SessionID,
				State:     t.State,
				Brief:     previewOneLine(t.Input),
			})
		}
		return subagentsLoadedMsg{entries: out}
	}
}

// subagentsLoadedMsg carries the footer's subagent list.
type subagentsLoadedMsg struct {
	entries []subagentEntry
	err     error
}

// openSubagentTranscript fetches a subagent's transcript for the overlay.
func (m model) openSubagentTranscript(index int) tea.Cmd {
	c := m.opts.Client
	if c == nil || index < 0 || index >= len(m.subagents) {
		return nil
	}
	entry := m.subagents[index]
	if entry.SessionID == "" {
		return func() tea.Msg {
			return subagentTranscriptMsg{entry: entry, err: fmt.Errorf("subagent has no session")}
		}
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		tr, err := c.Transcript(ctx, entry.SessionID)
		if err != nil {
			return subagentTranscriptMsg{entry: entry, err: err}
		}
		raw, _ := tr["entries"].([]any)
		entries := make([]map[string]any, 0, len(raw))
		for _, v := range raw {
			if mm, ok := v.(map[string]any); ok {
				entries = append(entries, mm)
			}
		}
		return subagentTranscriptMsg{entry: entry, entries: entries}
	}
}

// renderFooterWithSubagents renders the footer and the clickable spans for the
// subagent rows. Each subagent occupies its own dim line under the status row.
func renderFooterWithSubagents(o Options, st styles, entries []subagentEntry, sel int, width int, agents int, mode core.AutonomyMode, cost float64, running bool) (string, []footerSpan) {
	if len(entries) == 0 {
		return "", nil
	}
	var b strings.Builder
	var spans []footerSpan
	line := 0
	// Line 0 of this block is the footer's status line, so the `← N agents`
	// segment on it becomes clickable.
	if col, end := FooterAgentsSegment(o, mode, 0, cost, agents, running); col >= 0 {
		spans = append(spans, footerSpan{Line: 0, Col: col, End: end, Index: -1})
	}
	b.WriteString("\n")
	line++
	for i, e := range entries {
		marker := "◌"
		switch e.State {
		case core.TaskCompleted:
			marker = "◉"
		case core.TaskFailed:
			marker = "✗"
		case core.TaskRunning:
			marker = "◐"
		}
		label := e.AgentID
		if e.Brief != "" {
			label += "  " + truncate(e.Brief, 40)
		}
		text := fmt.Sprintf("  %s %s", marker, label)
		if i == sel {
			text = fmt.Sprintf("  %s %s", marker, label)
			if o.Plain {
				b.WriteString("> " + strings.TrimLeft(text, " ") + "\n")
			} else {
				b.WriteString(st.accent.Render(text) + "\n")
			}
		} else if o.Plain {
			b.WriteString(text + "\n")
		} else {
			b.WriteString(st.dim.Render(text) + "\n")
		}
		spans = append(spans, footerSpan{Line: line, Col: 0, End: len(text), Index: i})
		line++
	}
	return b.String(), spans
}

// hitTestFooter returns the entry index under a click. Index -1 means the
// `← N agents` segment (the agent hub). noHit is returned when nothing matched.
const noHit = -2

func hitTestFooter(spans []footerSpan, y, x int) int {
	for _, s := range spans {
		if s.Line == y && x >= s.Col && x <= s.End {
			return s.Index
		}
	}
	return noHit
}

// renderTranscriptOverlay renders a subagent's transcript as a modal panel.
func renderTranscriptOverlay(o Options, st styles, entry subagentEntry, entries []map[string]any, width, height int, err error, scroll int) string {
	var b strings.Builder
	title := "Subagent " + entry.AgentID
	if o.Plain {
		b.WriteString(title + "\n\n")
	} else {
		b.WriteString(st.accent.Render(title) + "\n\n")
	}
	if err != nil {
		msg := "  ✗ " + err.Error()
		if o.Plain {
			b.WriteString(msg + "\n")
		} else {
			b.WriteString(st.red.Render(msg) + "\n")
		}
		return b.String()
	}
	if len(entries) == 0 {
		b.WriteString("  (Empty Transcript)\n")
		return b.String()
	}
	var lines []string
	for _, e := range entries {
		role, _ := e["role"].(string)
		content, _ := e["content"].(string)
		if content == "" {
			continue
		}
		glyph := " "
		switch role {
		case "user":
			glyph = "❯"
		case "assistant":
			glyph = "●"
		case "tool":
			glyph = "⏺"
		}
		body := wrap(content, width-4)
		for i, l := range strings.Split(body, "\n") {
			if i == 0 {
				lines = append(lines, "  "+glyph+" "+l)
			} else {
				lines = append(lines, "    "+l)
			}
		}
	}
	// Scroll from the bottom; 0 pins to the newest content.
	avail := height - 8
	if avail < 1 {
		avail = 1
	}
	end := len(lines) - scroll
	if end > len(lines) {
		end = len(lines)
	}
	if end < 1 {
		end = 1
	}
	start := end - avail
	if start < 0 {
		start = 0
	}
	for _, l := range lines[start:end] {
		if o.Plain {
			b.WriteString(l + "\n")
		} else {
			b.WriteString(l + "\n")
		}
	}
	b.WriteString("\n")
	hint := "  ↑/↓ Scroll · Esc Close"
	if o.Plain {
		b.WriteString(hint + "\n")
	} else {
		b.WriteString(st.dim.Render(hint) + "\n")
	}
	return b.String()
}

// overlayState is the transcript modal.
type overlayState struct {
	// kind is "transcript" or "hub".
	kind    string
	entry   subagentEntry
	entries []map[string]any
	hub     []agentHubRow
	hubSel  int
	err     error
	scroll  int
}

// shiftSpans offsets relative footer spans to absolute view lines.
func shiftSpans(spans []footerSpan, by int) []footerSpan {
	out := make([]footerSpan, len(spans))
	for i, s := range spans {
		s.Line += by
		out[i] = s
	}
	return out
}

// handleMouse routes a click over a subagent footer row to its transcript.
func (m model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if msg.Action != tea.MouseActionPress || msg.Button != tea.MouseButtonLeft {
		return m, nil
	}
	if idx := hitTestFooter(m.footerSpans, msg.Y, msg.X); idx != noHit {
		if idx == -1 {
			return m, func() tea.Msg { return openAgentHubMsg{} }
		}
		return m, func() tea.Msg { return subagentOpenMsg{index: idx} }
	}
	return m, nil
}

// openAgentHubMsg opens the agent hub overlay (a session/agent list).
type openAgentHubMsg struct{}

// renderAgentHub renders the agent hub: live sessions grouped by agent, with a
// way in to each subagent's transcript. It is the destination of the footer's
// `← N agents` affordance.
func renderAgentHub(o Options, st styles, sessions []agentHubRow, width, height int, err error, sel int) string {
	var b strings.Builder
	title := "Agent Hub"
	if o.Plain {
		b.WriteString(title + "\n\n")
	} else {
		b.WriteString(st.accent.Render(title) + "\n\n")
	}
	if err != nil {
		msg := "  ✗ " + err.Error()
		if o.Plain {
			b.WriteString(msg + "\n")
		} else {
			b.WriteString(st.red.Render(msg) + "\n")
		}
		return b.String()
	}
	if len(sessions) == 0 {
		b.WriteString("  No Live Sessions\n")
		return b.String()
	}
	for i, row := range sessions {
		cursor := "  "
		if i == sel {
			cursor = st.accent.Render("❯ ")
		}
		line := fmt.Sprintf("%s%s  %s  %s", cursor, row.AgentID, row.Status, truncate(row.Model, 24))
		if i == sel && !o.Plain {
			b.WriteString(st.accent.Render(strings.TrimSpace(line)) + "\n")
		} else {
			b.WriteString(line + "\n")
		}
	}
	b.WriteString("\n")
	hint := "  Enter Opens the Session Transcript · Esc Close"
	if o.Plain {
		b.WriteString(hint + "\n")
	} else {
		b.WriteString(st.dim.Render(hint) + "\n")
	}
	return b.String()
}

// agentHubRow is one line in the agent hub.
type agentHubRow struct {
	AgentID   string
	SessionID string
	Status    string
	Model     string
}

// agentHubLoadedMsg carries the hub's session rows.
type agentHubLoadedMsg struct {
	rows []agentHubRow
	err  error
}

// openAgentHub lists live sessions for the hub overlay.
func (m model) openAgentHub() tea.Cmd {
	c := m.opts.Client
	if c == nil {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		sessions, err := c.ListSessions(ctx, map[string]string{"alive": "true"})
		if err != nil {
			return agentHubLoadedMsg{err: err}
		}
		rows := make([]agentHubRow, 0, len(sessions))
		for _, s := range sessions {
			rows = append(rows, agentHubRow{
				AgentID:   s.AgentID,
				SessionID: s.ID,
				Status:    string(s.Status),
				Model:     s.Model,
			})
		}
		return agentHubLoadedMsg{rows: rows}
	}
}
