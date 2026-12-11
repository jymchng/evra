package tui

// The agent hub opened by ← on an empty prompt.

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/jymchng/onlybash/internal/client"
	"github.com/jymchng/onlybash/internal/core"
)

// Agent hub (← N agents)
//
// Observed in Claude Code (research/claude-code-agent-ux/screenshots/
// cc-22-agents-hub.txt): ← on an empty prompt opens a full-screen session
// manager grouped into "Needs input", "Working" and "Completed", with the
// current session listed first and a prompt that starts a new session.
// OnlyBash builds the same view from the Agent API: top-level tasks grouped by
// session, each session's newest task deciding its group.

// overlayState is the agent hub.
type overlayState struct {
	sessions  []hubSession
	sel       int
	err       error
	shortcuts bool
	input     string
}

// hubSession is one conversation in the hub.
type hubSession struct {
	SessionID string
	AgentID   string
	Name      string
	TaskID    string // newest top-level task in the session
	State     core.TaskState
	Brief     string
	Started   time.Time
	Finished  time.Time
	Current   bool
	Tasks     int
}

func (h hubSession) group() string {
	switch {
	case h.State == core.TaskWaitingApproval:
		return "needs"
	case h.Current && (h.State.Terminal() || h.State == ""):
		return "needs" // the operator's own idle session awaits input
	case !h.State.Terminal():
		return "working"
	}
	return "completed"
}

// agentHubLoadedMsg carries the hub's sessions.
type agentHubLoadedMsg struct {
	sessions []hubSession
	err      error
	refresh  bool
}

// fetchHubSessions groups top-level tasks by session, newest task first.
func fetchHubSessions(ctx context.Context, c *client.Client, current string, names map[string]string) ([]hubSession, error) {
	tasks, err := c.ListTasks(ctx, nil)
	if err != nil {
		return nil, err
	}
	bySession := map[string]*hubSession{}
	var order []string
	for _, t := range tasks {
		if t.ParentTaskID != "" || t.SessionID == "" {
			continue // subagents live in the panel, not the hub
		}
		h, ok := bySession[t.SessionID]
		if !ok {
			h = &hubSession{SessionID: t.SessionID, AgentID: t.AgentID, Current: t.SessionID == current}
			bySession[t.SessionID] = h
			order = append(order, t.SessionID)
		}
		h.Tasks++
		// ListTasks is oldest-first, so the last task seen is the newest.
		h.TaskID, h.State, h.Brief = t.ID, t.State, previewOneLine(t.Input)
		h.Started = t.CreatedAt
		if t.StartedAt != nil {
			h.Started = *t.StartedAt
		}
		h.Finished = time.Time{}
		if t.FinishedAt != nil {
			h.Finished = *t.FinishedAt
		}
	}
	out := make([]hubSession, 0, len(order))
	for i := len(order) - 1; i >= 0; i-- { // newest sessions first
		h := bySession[order[i]]
		h.Name = names[h.AgentID]
		if h.Name == "" && c != nil {
			if ag, err := c.GetAgent(ctx, h.AgentID); err == nil {
				h.Name = ag.Name
				names[h.AgentID] = ag.Name
			}
		}
		out = append(out, *h)
	}
	if current == "" {
		// No turn yet: the operator's session still exists as a row.
		out = append([]hubSession{{Current: true}}, out...)
	}
	return out, nil
}

// openAgentHub loads the hub (refresh=false opens it).
func (m model) openAgentHub() tea.Cmd { return m.loadHub(false) }

func (m model) loadHub(refresh bool) tea.Cmd {
	c := m.opts.Client
	if c == nil {
		return nil
	}
	current := m.sessionID
	names := make(map[string]string, len(m.agentNames))
	for k, v := range m.agentNames {
		names[k] = v
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		sessions, err := fetchHubSessions(ctx, c, current, names)
		return agentHubLoadedMsg{sessions: sessions, err: err, refresh: refresh}
	}
}

// hubOrder lists sessions in display order: Needs input, Working, Completed.
func hubOrder(sessions []hubSession) (needs, working, completed []int) {
	for i, h := range sessions {
		switch h.group() {
		case "needs":
			needs = append(needs, i)
		case "working":
			working = append(working, i)
		default:
			completed = append(completed, i)
		}
	}
	// The current session leads its group.
	for k, i := range needs {
		if sessions[i].Current && k > 0 {
			needs[0], needs[k] = needs[k], needs[0]
		}
	}
	return
}

func (o *overlayState) flat() []int {
	n, w, c := hubOrder(o.sessions)
	return append(append(n, w...), c...)
}

// liveSessionCount is the `← N agents` badge: sessions at work or awaiting a
// decision, other than the operator's own.
func liveSessionCount(sessions []hubSession) int {
	n := 0
	for _, h := range sessions {
		if !h.Current && h.group() != "completed" {
			n++
		}
	}
	return n
}

// handleHubKey drives the hub. Typing fills its new-session prompt.
func (m *model) handleHubKey(msg tea.KeyMsg) tea.Cmd {
	o := m.overlay
	key := msg.String()
	if o.shortcuts && key != "?" {
		o.shortcuts = false
		if key == "esc" {
			return nil
		}
	}
	flat := o.flat()
	switch key {
	case "esc", "right":
		if o.input != "" && key == "esc" {
			o.input = ""
			return nil
		}
		m.overlay = nil
	case "?":
		if o.input == "" {
			o.shortcuts = !o.shortcuts
			return nil
		}
		o.input += "?"
	case "up":
		if o.sel > 0 {
			o.sel--
		}
	case "down":
		if o.sel < len(flat)-1 {
			o.sel++
		}
	case "backspace":
		if r := []rune(o.input); len(r) > 0 {
			o.input = string(r[:len(r)-1])
		}
	case "ctrl+x":
		if o.sel < len(flat) {
			h := o.sessions[flat[o.sel]]
			if h.TaskID != "" && !h.State.Terminal() {
				return m.stopTask(h.TaskID)
			}
		}
	case "enter":
		if strings.TrimSpace(o.input) != "" {
			text := o.input
			o.input = ""
			return m.startHubSession(text)
		}
		if o.sel >= len(flat) {
			return nil
		}
		h := o.sessions[flat[o.sel]]
		m.overlay = nil
		if h.Current {
			m.viewMain()
			return nil
		}
		e := subagentEntry{
			TaskID: h.TaskID, AgentID: h.AgentID, Name: h.Name, SessionID: h.SessionID,
			Brief: h.Brief, State: h.State, Started: h.Started, Finished: h.Finished,
		}
		if e.Name == "" {
			e.Name = h.AgentID
		}
		return m.viewAgent(e)
	default:
		switch {
		case msg.Type == tea.KeyRunes:
			o.input += string(msg.Runes)
		case msg.Type == tea.KeySpace:
			o.input += " " // a space key may or may not carry its rune
		}
	}
	return nil
}

// stopTask cancels a task by id (hub ctrl+x).
func (m *model) stopTask(taskID string) tea.Cmd {
	c := m.opts.Client
	if c == nil {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		if err := c.CancelTask(ctx, taskID); err != nil {
			return agentActionMsg{key: taskID, what: "stop", err: err}
		}
		return hubRefreshMsg{}
	}
}

// hubRefreshMsg asks for a hub reload.
type hubRefreshMsg struct{}

// startHubSession starts a task in a fresh session of the current agent,
// like the reference's "describe a task for a new session".
func (m *model) startHubSession(text string) tea.Cmd {
	c := m.opts.Client
	if c == nil || m.opts.AgentID == "" {
		return nil
	}
	agentID, mode := m.opts.AgentID, m.opts.Mode
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := c.SubmitTask(ctx, agentID, client.TaskSubmit{
			Input: text, Execution: &core.ExecutionConfig{Mode: mode},
		}, ""); err != nil {
			return agentActionMsg{what: "start", err: err}
		}
		return hubRefreshMsg{}
	}
}

// renderAgentHub renders the full-screen hub.
func (m model) renderAgentHub(width, height int) string {
	st := m.styles
	o := m.overlay
	if width <= 0 {
		width = 80
	}
	now := time.Now()
	needs, working, completed := hubOrder(o.sessions)
	flat := o.flat()
	selIdx := -1
	if o.sel < len(flat) {
		selIdx = flat[o.sel]
	}

	var b strings.Builder
	// Header, as the reference: logo, what new sessions get, what waits.
	logo := []string{" ▐▛███▛█ ", "▝▜██████▀", " ▝▝   ▝▝ "}
	ws := m.opts.Workspace
	info := []string{
		st.bold.Render("OnlyBash") + " " + st.dim.Render(versionLabel(m.opts.Version)),
		st.dim.Render("New sessions: " + m.opts.Model + " · " + string(m.opts.Mode) + " · " + ws),
		st.dim.Render(fmt.Sprintf("%d awaiting input", len(needs))),
	}
	for i := range logo {
		b.WriteString(st.accent.Render(logo[i]) + "  " + info[i] + "\n")
	}
	b.WriteString("  " + st.dim.Render("Agents · enter to open · esc to return · ctrl+c twice to exit") + "\n")
	if o.err != nil {
		b.WriteString("  " + st.red.Render("✗ "+o.err.Error()) + "\n")
	}

	row := func(i int) string {
		h := o.sessions[i]
		glyph, name := "◯", h.Name
		switch {
		case h.Current:
			glyph, name = st.yellow.Render("✻"), "current session"
		case h.State == core.TaskWaitingApproval:
			glyph = st.yellow.Render("?")
		case h.State == core.TaskCompleted:
			glyph = st.green.Render("✔")
		case h.State == core.TaskFailed:
			glyph = st.red.Render("✗")
		case h.State == core.TaskCancelled:
			glyph = st.yellow.Render("■")
		}
		if name == "" {
			name = h.AgentID
		}
		brief := h.Brief
		if h.Current && brief == "" {
			brief = filepathBase(ws)
		}
		var right string
		if !h.Started.IsZero() {
			end := now
			if !h.Finished.IsZero() && h.State.Terminal() {
				end = h.Finished
			}
			right = shortDuration(end.Sub(h.Started))
		}
		left := name + "  "
		avail := width - 4 - lipgloss.Width(left) - lipgloss.Width(right) - 3
		brief = fitWidth(brief, avail)
		gap := width - 4 - lipgloss.Width(left) - lipgloss.Width(brief) - lipgloss.Width(right) - 1
		if gap < 1 {
			gap = 1
		}
		pointer := "  "
		nameStyle := st.body
		if i == selIdx {
			pointer = st.accent.Render("❯ ")
			nameStyle = st.accent.Bold(true)
		}
		return pointer + glyph + " " + nameStyle.Render(name) + "  " + st.dim.Render(brief) + strings.Repeat(" ", gap) + st.dim.Render(right) + "\n"
	}
	group := func(title, empty string, idx []int) {
		b.WriteString("  " + st.bold.Render(title) + "\n")
		if len(idx) == 0 {
			b.WriteString("  " + st.dim.Render(empty) + "\n")
			return
		}
		limit := len(idx)
		if title == "Completed" && limit > 8 {
			limit = 8
		}
		for _, i := range idx[:limit] {
			b.WriteString(row(i))
		}
		if limit < len(idx) {
			b.WriteString("  " + st.dim.Render(fmt.Sprintf("… +%d more", len(idx)-limit)) + "\n")
		}
	}
	group("Needs input", "Sessions that have a question or need your decision land here", needs)
	group("Working", "Sessions at work, even after you exit", working)
	group("Completed", "Finished sessions wait here for you to review", completed)

	// Bottom: prompt for a new session and the footer (or the shortcut sheet).
	var bottom strings.Builder
	rule := st.dim.Render(strings.Repeat("─", width))
	bottom.WriteString(rule + "\n")
	if o.input == "" {
		bottom.WriteString(st.accent.Render("❯ ") + st.dim.Render("describe a task for a new session") + "\n")
	} else {
		bottom.WriteString(st.accent.Render("❯ ") + o.input + "█\n")
	}
	bottom.WriteString(rule + "\n")
	if o.shortcuts {
		bottom.WriteString(st.dim.Render("  ↑/↓ to select            enter to open             ctrl+x to stop") + "\n")
		bottom.WriteString(st.dim.Render("  type to describe a task  enter to start it         esc to return") + "\n")
		bottom.WriteString(st.dim.Render("  → to return              ? to close") + "\n")
	} else {
		glyph, word := modeGlyph(m.opts.Mode)
		bottom.WriteString(st.dim.Render("  "+glyph+" "+word+" mode · enter to open · ctrl+x to stop · ? for shortcuts") + "\n")
	}
	top := b.String()
	pad := height - strings.Count(top, "\n") - strings.Count(bottom.String(), "\n")
	if pad < 0 {
		pad = 0
	}
	return top + strings.Repeat("\n", pad) + bottom.String()
}

// filepathBase returns the last path element ("" stays "").
func filepathBase(p string) string {
	p = strings.TrimRight(p, "/")
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[i+1:]
	}
	return p
}
