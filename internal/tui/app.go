package tui

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/jymchng/evra/internal/client"
	"github.com/jymchng/evra/internal/core"
)

// modeOrder is the shift+tab cycle order.
var modeOrder = []core.AutonomyMode{core.ModeGuided, core.ModeAdaptive, core.ModeAutonomous}

type (
	// turnStartedMsg carries the task id returned by submission.
	turnStartedMsg struct{ taskID string }
	// streamOpenedMsg carries an open SSE stream.
	streamOpenedMsg struct {
		stream *client.EventStream
		cancel context.CancelFunc
	}
	// eventMsg is one decoded SSE event.
	eventMsg struct{ ev *core.Event }
	// resultMsg is the terminal task result fetched after completion.
	resultMsg struct {
		res   *client.TaskResult
		err   error
		final *core.Event
	}
	// streamEndMsg reports the end of the stream.
	streamEndMsg struct{ err error }
	// turnErrMsg reports a failure before or during submission.
	turnErrMsg struct{ err error }
)

// model is the Bubble Tea model for the chat client.
type model struct {
	opts   Options
	styles styles
	width  int
	height int
	plain  bool

	input   textinput.Model
	history []string // committed transcript blocks
	scroll  int      // lines scrolled up from the bottom

	running   bool
	taskID    string
	started   time.Time
	tools     int
	toolNames []string
	// delegatedAgents records the agent ids passed to `task` tool calls this
	// turn, so `/subagents` can explain a list the server has not recorded yet.
	delegatedAgents []string
	lastTaskID      string
	answer          string
	tokens          int64
	cost            float64
	turn            int
	interrupts      int
	stream          *client.EventStream
	cancel          context.CancelFunc
	err             error
	showHelp        bool

	// Slash command menu state.
	menuOpen     bool
	menuSel      int
	mentionOpen  bool
	mentionSel   int
	knownAgents  []agentSummary
	subagents    []subagentEntry
	subagentSel  int
	footerSpans  []footerSpan
	overlay      *overlayState
	files        []string
	commandStart time.Time
	agents       int      // live session count for the footer badge
	pasteHead    []string // completed lines of a multi-line paste
	sessionID    string   // conversation session, reused across turns

	// Animation state: the glyph advances on a timer while the display verb
	// persists for a few seconds, matching the captured reference.
	animFrame int
	verb      string
	verbStart time.Time
	tip       string
	tipStart  time.Time
	lastFrame time.Time
}

// newModel builds the initial model.
func newModel(o Options) model {
	ti := textinput.New()
	ti.Placeholder = `Try "how does <filepath> work?"`
	ti.Prompt = "❯ "
	ti.Focus()
	ti.CharLimit = 8192

	plain := o.Plain || plainForced(o.Out)
	m := model{
		opts:   o,
		styles: newStyles(plain),
		plain:  plain,
		input:  ti,
		turn:   -1,
	}
	// Animation state: seed the verb and tip so the working view is complete
	// from the first frame.
	now := time.Now()
	m.verb, m.verbStart = randomVerbStart()
	m.tip = WorkingTips[0]
	m.tipStart = now
	m.lastFrame = now
	m.history = append(m.history, RenderHeader(o, 80))
	return m
}

// Init implements tea.Model. Focus returns the cursor blink command; calling
// it here (idempotent) guarantees the input cursor is visible and blinking.
func (m model) Init() tea.Cmd {
	return tea.Batch(m.input.Focus(), m.animTick(), m.refreshAgents(), m.loadMentionSources(), m.loadSubagents())
}

// agentsRefreshedMsg carries the live session count for the footer badge.
type agentsRefreshedMsg struct {
	count int
	err   error
}

// refreshAgents fetches the number of live sessions. A failure silently keeps
// the previous count — the badge is informational.
func (m model) refreshAgents() tea.Cmd {
	if m.opts.Client == nil {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		sessions, err := m.opts.Client.ListSessions(ctx, map[string]string{"alive": "true"})
		if err != nil {
			return agentsRefreshedMsg{err: err}
		}
		return agentsRefreshedMsg{count: len(sessions)}
	}
}

// Update implements tea.Model.
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.MouseMsg:
		return m.handleMouse(msg)

	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		if msg.Width > 4 {
			m.input.Width = msg.Width - 4
		} else {
			m.input.Width = msg.Width
		}

	case tea.KeyMsg:
		if m.overlay != nil {
			switch msg.String() {
			case "esc", "q":
				m.overlay = nil
			case "up":
				m.overlay.scroll++
			case "down":
				if m.overlay.scroll > 0 {
					m.overlay.scroll--
				}
			}
			return m, nil
		}
		// A bracketed paste with embedded newlines is preserved as stacked
		// head rows: textinput's sanitizer replaces newlines with spaces by
		// design, so the model owns the full text and only the last line lives
		// in the textinput.
		if msg.Paste && containsNewline(string(msg.Runes)) {
			m.pasteHead = append(m.pasteHead, splitLines(string(msg.Runes))...)
			return m, nil
		}
		switch msg.String() {
		case "ctrl+c":
			if m.running {
				m.interrupt()
				return m, nil
			}
			if m.interrupts > 0 {
				return m, tea.Quit
			}
			m.interrupts++
			return m, nil
		case "ctrl+d":
			if m.input.Value() == "" {
				return m, tea.Quit
			}
		case "ctrl+l":
			m.history = m.history[:0]
			m.scroll = 0
		case "tab":
			// Tab completes the highlighted slash command.
			if m.menuOpen {
				if cmd, ok := selectedSlash(m.input.Value(), m.menuSel); ok {
					m.input.SetValue(cmd.Name)
					return m, nil
				}
			}
		case "ctrl+s":
			// Focus the next subagent row; a second press opens nothing, so
			// pair it with ctrl+o to open. Kept simple: ctrl+s opens the
			// currently selected subagent's transcript.
			if len(m.subagents) > 0 {
				idx := m.subagentSel % len(m.subagents)
				m.subagentSel = (idx + 1) % len(m.subagents)
				return m, m.openSubagentTranscript(idx)
			}
		case "ctrl+o":
			if len(m.subagents) > 0 {
				return m, m.openSubagentTranscript(m.subagentSel)
			}
		case "shift+tab":
			m.opts.Mode = nextMode(m.opts.Mode)
			m.applyMode()
		case "?":
			if m.input.Value() == "" {
				m.showHelp = !m.showHelp
				return m, nil
			}
		case "esc":
			if m.menuOpen {
				m.menuOpen = false
				return m, nil
			}
			m.showHelp = false
		case "up":
			if len(m.subagents) > 0 && m.input.Value() == "" && m.scroll == 0 {
				if m.subagentSel > 0 {
					m.subagentSel--
				}
				return m, nil
			}
			if m.mentionOpen {
				if m.mentionSel > 0 {
					m.mentionSel--
				}
				return m, nil
			}
			if m.menuOpen {
				if m.menuSel > 0 {
					m.menuSel--
				}
				return m, nil
			}
			m.scroll++
		case "down":
			if len(m.subagents) > 0 && m.input.Value() == "" && m.scroll == 0 {
				if m.subagentSel < len(m.subagents)-1 {
					m.subagentSel++
				}
				return m, nil
			}
			if m.mentionOpen {
				if n := len(m.mentionTargets(activeToken(m.input.Value()))); m.mentionSel < n-1 {
					m.mentionSel++
				}
				return m, nil
			}
			if m.menuOpen {
				if m.menuSel < len(filterSlash(m.input.Value()))-1 {
					m.menuSel++
				}
				return m, nil
			}
			if m.scroll > 0 {
				m.scroll--
			}
		case "enter":
			if m.mentionOpen {
				if token, ok := m.selectedMention(); ok {
					m.input.SetValue(applyMention(m.input.Value(), token))
					m.mentionOpen = false
					m.mentionSel = 0
					return m, nil
				}
				m.mentionOpen = false
				return m, nil
			}
			if m.menuOpen {
				if cmd, ok := selectedSlash(m.input.Value(), m.menuSel); ok {
					m.menuOpen = false
					m.input.Reset()
					return m, m.execCommand(cmd.Name)
				}
				m.menuOpen = false
				return m, nil
			}
			text := m.composedInput()
			if text == "" || m.running {
				return m, nil
			}
			m.interrupts = 0
			m.input.Reset()
			m.pasteHead = nil
			m.history = append(m.history, RenderUserTurn(m.opts, text))
			m.startTurn()
			return m, m.submit(text)
		}

	case animTickMsg:
		if !m.running {
			return m, nil
		}
		m.advanceAnimation(time.Now())
		return m, m.animTick()

	case turnStartedMsg:
		m.taskID = msg.taskID
		// Capture the session id so later turns continue this conversation.
		return m, tea.Batch(m.openStream(msg.taskID), m.learnSession(msg.taskID))

	case streamOpenedMsg:
		m.stream = msg.stream
		m.cancel = msg.cancel
		return m, m.readEvent()

	case sessionLearnedMsg:
		if msg.sessionID != "" {
			m.sessionID = msg.sessionID
		}
		return m, nil

	case subagentsLoadedMsg:
		if msg.err == nil {
			m.subagents = msg.entries
			if m.subagentSel >= len(m.subagents) {
				m.subagentSel = 0
			}
		}
		return m, nil

	case subagentTranscriptMsg:
		m.overlay = &overlayState{entry: msg.entry, entries: msg.entries, err: msg.err}
		return m, nil

	case openAgentHubMsg:
		return m, m.openAgentHub()

	case agentHubLoadedMsg:
		m.overlay = &overlayState{kind: "hub", hub: msg.rows, err: msg.err}
		return m, nil

	case subagentOpenMsg:
		return m, m.openSubagentTranscript(msg.index)

	case agentsLoadedMsg:
		m.knownAgents = msg.agents
		m.files = workspaceFiles(m.opts.Workspace, 200)
		return m, nil

	case agentsRefreshedMsg:
		if msg.err == nil {
			m.agents = msg.count
		}
		return m, nil

	case eventMsg:
		return m.handleEvent(msg.ev)

	case resultMsg:
		m.finishTurn(msg.final, msg.res, msg.err)
		return m, tea.Batch(m.refreshAgents(), m.loadSubagents())

	case commandResultMsg:
		m.running = false
		if msg.err != nil {
			m.history = append(m.history, m.styles.red.Render("  ✗ "+msg.err.Error())+"\n\n")
			return m, nil
		}
		elapsed := time.Since(m.commandStart).Round(time.Second)
		// RenderAssistant emits no trailing blank line because in a turn the
		// cost line follows it. A command has no cost line, so add the blank
		// separator here or the next ❯ glues to the output.
		m.history = append(m.history,
			RenderStatusSummary(m.opts, "Ran", elapsed, msg.label)+
				RenderAssistant(m.opts, msg.text, m.contentWidth())+"\n")
		return m, nil

	case streamEndMsg:
		if m.running {
			m.finishTurn(nil, nil, msg.err)
		}
		return m, nil

	case turnErrMsg:
		m.running = false
		m.err = msg.err
		m.history = append(m.history, m.styles.red.Render("✗ "+msg.err.Error())+"\n\n")
		return m, nil
	}

	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	// The @ menu tracks an in-progress mention token.
	if m.running {
		m.mentionOpen = false
	} else if tok, ok := activeMention(m.input.Value()); ok {
		m.mentionOpen = true
		if n := len(m.mentionTargets(tok)); n > 0 && m.mentionSel >= n {
			m.mentionSel = n - 1
		}
	} else {
		m.mentionOpen = false
	}
	// The command menu tracks any input that starts with "/", so it also opens
	// when the field was not already empty.
	if v := strings.TrimSpace(m.input.Value()); strings.HasPrefix(v, "/") && !strings.Contains(v, " ") {
		if !m.menuOpen {
			m.menuSel = 0
		}
		m.menuOpen = true
	} else if m.menuOpen && !strings.HasPrefix(strings.TrimSpace(m.input.Value()), "/") {
		m.menuOpen = false
	} else if m.menuOpen {
		// Keep the selection in range as the list filters.
		if n := len(filterSlash(m.input.Value())); n > 0 && m.menuSel >= n {
			m.menuSel = n - 1
		}
	}
	return m, cmd
}

// startTurn resets per-turn counters.
func (m *model) startTurn() {
	m.running = true
	m.started = time.Now()
	m.tools = 0
	m.toolNames = nil
	m.delegatedAgents = nil
	if m.taskID != "" {
		m.lastTaskID = m.taskID
	}
	m.answer = ""
	m.tokens = 0
	m.cost = 0
	m.taskID = ""
	m.err = nil
	m.turn++
}

// interrupt cancels the running turn.
func (m *model) interrupt() {
	if m.stream != nil {
		m.stream.Close()
	}
	if m.cancel != nil {
		m.cancel()
	}
	m.stream = nil
	m.cancel = nil
	m.running = false
	m.interrupts++
	m.history = append(m.history, m.styles.yellow.Render("■ interrupted")+"\n\n")
}

// applyMode persists a mode change best-effort. Failure is non-fatal because
// the local mode still governs the next turn's request.
func (m model) applyMode() tea.Cmd {
	agentID := m.opts.AgentID
	mode := m.opts.Mode
	c := m.opts.Client
	return func() tea.Msg {
		if c == nil || agentID == "" {
			return nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		ag, err := c.GetAgent(ctx, agentID)
		if err != nil {
			return nil
		}
		execCfg := ag.Execution
		execCfg.Mode = mode
		_, _ = c.UpdateAgent(ctx, agentID, client.AgentUpdate{
			Version:   ag.Version,
			Execution: &execCfg,
		})
		return nil
	}
}

// submit starts a task.
func (m model) submit(text string) tea.Cmd {
	c := m.opts.Client
	agentID := m.opts.AgentID
	mode := m.opts.Mode
	sessionID := m.sessionID
	return func() tea.Msg {
		if c == nil {
			return turnErrMsg{err: fmt.Errorf("no API client configured")}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		ref, err := c.SubmitTask(ctx, agentID, client.TaskSubmit{
			Input:     text,
			Execution: &core.ExecutionConfig{Mode: mode},
			// Continuing the session gives the model its transcript, so it
			// remembers earlier turns.
			SessionID: sessionID,
		}, "")
		if err != nil {
			return turnErrMsg{err: err}
		}
		return turnStartedMsg{taskID: ref.TaskID}
	}
}

// openStream opens the SSE stream for a task.
func (m model) openStream(taskID string) tea.Cmd {
	c := m.opts.Client
	return func() tea.Msg {
		ctx, cancel := context.WithCancel(context.Background())
		s, err := c.StreamEvents(ctx, taskID)
		if err != nil {
			cancel()
			return turnErrMsg{err: err}
		}
		return streamOpenedMsg{stream: s, cancel: cancel}
	}
}

// readEvent reads exactly one event (or a stream end) from the open stream.
func (m model) readEvent() tea.Cmd {
	s := m.stream
	if s == nil {
		return nil
	}
	return func() tea.Msg {
		ev, err, done := readStream(s)
		if done {
			return streamEndMsg{err: err}
		}
		return eventMsg{ev: ev}
	}
}

// readStream reads the next event, preferring buffered events over the error
// channel (both close together at end of stream).
func readStream(s *client.EventStream) (*core.Event, error, bool) {
	select {
	case ev, ok := <-s.Events:
		if !ok {
			return nil, nil, true
		}
		return ev, nil, false
	default:
	}
	select {
	case ev, ok := <-s.Events:
		if !ok {
			return nil, nil, true
		}
		return ev, nil, false
	case err, ok := <-s.Errs:
		if ok && err != nil {
			return nil, err, true
		}
		select {
		case ev, ok := <-s.Events:
			if ok {
				return ev, nil, false
			}
		default:
		}
		return nil, nil, true
	}
}

// fetchResult retrieves the final task result after a terminal event.
func (m model) fetchResult(ev *core.Event) tea.Cmd {
	c := m.opts.Client
	taskID := m.taskID
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		res, err := c.Result(ctx, taskID)
		return resultMsg{res: res, err: err, final: ev}
	}
}

// handleEvent folds one SSE event into the model.
func (m model) handleEvent(ev *core.Event) (tea.Model, tea.Cmd) {
	switch ev.Type {
	case "tool.start":
		m.tools++
		name, _ := ev.Data["tool"].(string)
		if name != "" {
			m.toolNames = append(m.toolNames, name)
		}
		// A `task` call delegates to a subagent; the event's command field
		// carries the child agent id (see commandPreview in the runtime loop).
		// Remember it so the operator can follow the delegation.
		if strings.EqualFold(name, "task") {
			if agentID, _ := ev.Data["command"].(string); agentID != "" {
				m.delegatedAgents = append(m.delegatedAgents, agentID)
			}
		}
		if line := RenderEvent(m.opts, ev); line != "" {
			m.history = append(m.history, line)
		}
	case "tool.end":
		// Render the ⎿ result line under the call, as the reference does,
		// including the line-numbered content preview when the tool produced
		// file content.
		if summary, _ := ev.Data["summary"].(string); summary != "" {
			var detail []string
			if raw, ok := ev.Data["preview"].([]any); ok {
				for _, v := range raw {
					if line, ok := v.(string); ok {
						detail = append(detail, line)
					}
				}
			}
			m.history = append(m.history, RenderToolResult(m.opts, summary, detail))
		}
	case "model.delta":
		if text, ok := ev.Data["text"].(string); ok {
			m.answer += text
		}
	case "task.progress", "memory.updated", "turn.start":
		m.readUsage(ev)
	case "task.completed":
		return m, m.fetchResult(ev)
	case "task.failed":
		msg, _ := ev.Data["error"].(string)
		m.running = false
		m.closeStream()
		m.history = append(m.history, m.styles.red.Render("✗ "+msg)+"\n\n")
		return m, m.readEvent()
	case "task.cancelled":
		m.running = false
		m.closeStream()
		m.history = append(m.history, m.styles.yellow.Render("■ cancelled")+"\n\n")
		return m, m.readEvent()
	}
	return m, m.readEvent()
}

// readUsage updates the token and cost counters from an event payload.
func (m *model) readUsage(ev *core.Event) {
	if n, ok := ev.Data["used_tokens"].(float64); ok {
		m.tokens = int64(n)
	}
	if n, ok := ev.Data["tokens"].(float64); ok {
		m.tokens = int64(n)
	}
	if c, ok := ev.Data["used_cost"].(float64); ok {
		m.cost = c
	}
	if c, ok := ev.Data["cost_usd"].(float64); ok {
		m.cost = c
	}
}

// finishTurn commits the completed turn to the transcript.
func (m *model) finishTurn(final *core.Event, res *client.TaskResult, err error) {
	m.running = false
	m.closeStream()
	if err != nil {
		m.history = append(m.history, m.styles.red.Render("✗ "+err.Error())+"\n\n")
		return
	}
	output := m.answer
	if res != nil && res.Output != "" {
		output = res.Output
	}
	elapsed := time.Since(m.started)
	if final != nil {
		m.readUsage(final)
		if ms, ok := final.Data["elapsed_ms"].(float64); ok && ms > 0 {
			elapsed = time.Duration(ms) * time.Millisecond
		}
	}
	if output == "" {
		output = "task completed"
	}
	summary := ToolSummary(m.tools, m.toolNames)
	m.history = append(m.history,
		RenderStatusSummary(m.opts, "Thought", elapsed, summary)+
			RenderAssistant(m.opts, output, m.contentWidth())+
			RenderCost(m.opts, CostVerb(m.turn), elapsed, m.tokens, m.cost))
}

// refreshAgentsCmd is a no-op placeholder retained for tests.

func (m *model) closeStream() {
	if m.stream != nil {
		m.stream.Close()
		m.stream = nil
	}
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
}

// contentWidth is the usable body width.
func (m model) contentWidth() int {
	if m.width <= 0 {
		return 80
	}
	return m.width
}

// View implements tea.Model.
func (m model) View() string {
	if m.overlay != nil {
		return renderTranscriptOverlay(m.opts, m.styles, m.overlay.entry, m.overlay.entries,
			m.contentWidth(), m.height, m.overlay.err, m.overlay.scroll)
	}
	if m.showHelp {
		return m.helpView()
	}
	var b strings.Builder
	b.WriteString(m.bodyView())
	b.WriteString("\n")
	if m.mentionOpen {
		if menu := mentionMenu(m.mentionTargets(activeToken(m.input.Value())), m.mentionSel, m.contentWidth(), m.styles); menu != "" {
			b.WriteString(menu)
		}
	}
	// The command menu renders above the upper rule, as in the reference.
	if m.menuOpen {
		if menu := slashMenu(m.input.Value(), m.menuSel, m.contentWidth(), m.styles); menu != "" {
			b.WriteString(menu)
		}
	}
	// Stack completed paste rows above the live input line.
	inputRows := append([]string{}, m.pasteHead...)
	inputRows = append(inputRows, m.input.View())
	frame := RenderInputFrameLines(m.opts, inputRows, m.contentWidth(), m.opts.Mode, m.running, m.agents)
	// The subagent rows sit under the footer status line and are clickable.
	block, spans := renderFooterWithSubagents(m.opts, m.styles, m.subagents, m.subagentSel, m.contentWidth(), m.agents, m.opts.Mode, m.cost, m.running)
	// Spans must be absolute view lines: everything written before the block
	// (transcript, live output, menus) plus the frame itself.
	m.footerSpans = shiftSpans(spans, strings.Count(b.String(), "\n")+strings.Count(frame, "\n"))
	b.WriteString(frame)
	b.WriteString(block)
	return b.String()
}

// bodyView renders the committed transcript plus any live turn output. It
// trims the top so the newest lines stay visible, honouring the scroll offset.
func (m model) bodyView() string {
	body := strings.Join(m.history, "")
	if m.running {
		body += m.liveView()
	}
	lines := strings.Split(strings.TrimRight(body, "\n"), "\n")
	avail := m.height - 7
	if avail < 1 {
		avail = 1
	}
	// Scroll 0 pins to the bottom.
	end := len(lines) - m.scroll
	if end < 1 {
		end = 1
	}
	if end > len(lines) {
		end = len(lines)
	}
	start := 0
	if end-avail > 0 {
		start = end - avail
	}
	visible := strings.Join(lines[start:end], "\n")
	// Pad *below* the transcript so the input frame stays anchored to the
	// bottom of the viewport while the header remains at the top, matching the
	// reference (header lines 1-3, input lines 41-43 of 45).
	if n := len(lines[start:end]); n < avail {
		visible += strings.Repeat("\n", avail-n)
	}
	return visible
}

// liveView renders the working state: the animated glyph + verb, a rotating
// tip line, and any streamed answer below.
func (m model) liveView() string {
	st := m.styles
	var b strings.Builder
	glyph := m.spinnerGlyph()
	if m.plain {
		b.WriteString("\n  " + glyph + " " + m.verb + "…\n")
		b.WriteString("    " + m.tip + "\n")
	} else {
		b.WriteString("\n  " + st.accent.Render(glyph) + st.dim.Render(" "+m.verb+"…") + "\n")
		b.WriteString("    " + st.dim.Render(m.tip) + "\n")
	}
	if m.answer != "" {
		b.WriteString(RenderAssistant(m.opts, m.answer, m.contentWidth()))
	}
	return b.String()
}

func (m model) helpView() string {
	return `EVRA shortcuts

  enter        submit
  shift+tab    cycle mode (guided → adaptive → autonomous)
  ctrl+c       interrupt the running turn (twice to exit)
  ctrl+d       exit when the input is empty
  ctrl+l       clear the visible transcript
  ↑ / ↓        scroll history
  ?            toggle this help
  esc          close help
`
}

// Run starts the interactive client. It returns when the user exits or the
// context ends. When output is not a TTY (or NO_COLOR is set) it falls back to
// the plain line renderer and reads one task from stdin.
func Run(ctx context.Context, opts Options) error {
	if opts.Out == nil {
		opts.Out = io.Discard
	}
	if opts.Mode == "" {
		opts.Mode = core.ModeAutonomous
	}

	if opts.Plain || plainForced(opts.Out) {
		return runPlain(ctx, opts)
	}

	// Alternate screen: the TUI owns the viewport and restores the operator's
	// scrollback on exit, as the reference does.
	p := tea.NewProgram(newModel(opts),
		tea.WithContext(ctx),
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)
	_, err := p.Run()
	return err
}

// runPlain prints the header and, when input is piped, submits a single task
// and streams its result as plain text.
func runPlain(ctx context.Context, opts Options) error {
	out := opts.Out
	fmt.Fprint(out, RenderHeader(opts, 0))

	text, _ := readAllStrings()
	text = strings.TrimSpace(text)
	if text == "" {
		fmt.Fprintln(out, "(interactive input unavailable; pipe a task on stdin)")
		return nil
	}
	fmt.Fprint(out, RenderUserTurn(opts, text))

	if opts.Client == nil {
		return fmt.Errorf("no API client configured")
	}
	ref, err := opts.Client.SubmitTask(ctx, opts.AgentID, client.TaskSubmit{
		Input:     text,
		Execution: &core.ExecutionConfig{Mode: opts.Mode},
	}, "")
	if err != nil {
		return err
	}
	stream, err := opts.Client.StreamEvents(ctx, ref.TaskID)
	if err != nil {
		return err
	}
	defer stream.Close()

	start := time.Now()
	var tools int
	var names []string
	for {
		ev, serr, done := readStream(stream)
		if done {
			if serr != nil {
				return serr
			}
			return nil
		}
		switch ev.Type {
		case "tool.start":
			tools++
			if name, _ := ev.Data["tool"].(string); name != "" {
				names = append(names, name)
			}
			if line := RenderEvent(opts, ev); line != "" {
				fmt.Fprint(out, line)
			}
		case "task.completed":
			var tokens int64
			var cost float64
			if n, ok := ev.Data["tokens"].(float64); ok {
				tokens = int64(n)
			}
			if c, ok := ev.Data["cost_usd"].(float64); ok {
				cost = c
			}
			elapsed := time.Since(start)
			if ms, ok := ev.Data["elapsed_ms"].(float64); ok && ms > 0 {
				elapsed = time.Duration(ms) * time.Millisecond
			}
			output := ""
			if res, rerr := opts.Client.Result(ctx, ref.TaskID); rerr == nil {
				output = res.Output
			}
			if output == "" {
				output = "task completed"
			}
			fmt.Fprint(out,
				RenderStatusSummary(opts, "Thought", elapsed, ToolSummary(tools, names))+
					RenderAssistant(opts, output, 80)+
					RenderCost(opts, CostVerb(0), elapsed, tokens, cost))
			return nil
		case "task.failed":
			msg, _ := ev.Data["error"].(string)
			return fmt.Errorf("%s", msg)
		case "task.cancelled":
			return nil
		}
	}
}

// stdinReader is overridden in tests to supply piped input.
var stdinReader io.Reader

func readAllStrings() (string, error) {
	r := stdinReader
	if r == nil {
		r = defaultStdin
	}
	b, err := io.ReadAll(r)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func nextMode(m core.AutonomyMode) core.AutonomyMode {
	for i, x := range modeOrder {
		if x == m {
			return modeOrder[(i+1)%len(modeOrder)]
		}
	}
	return core.ModeAutonomous
}
