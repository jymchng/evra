package tui

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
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

	running    bool
	taskID     string
	started    time.Time
	tools      int
	toolNames  []string
	answer     string
	tokens     int64
	cost       float64
	turn       int
	interrupts int
	stream     *client.EventStream
	cancel     context.CancelFunc
	err        error
	showHelp   bool

	spinner spinner.Model
}

// newModel builds the initial model.
func newModel(o Options) model {
	ti := textinput.New()
	ti.Placeholder = `Try "summarise this repository"`
	ti.Prompt = "❯ "
	ti.Focus()
	ti.CharLimit = 8192

	sp := spinner.New()
	sp.Spinner = spinner.Spinner{Frames: SpinnerFrames, FPS: 100 * time.Millisecond}

	plain := o.Plain || plainForced(o.Out)
	m := model{
		opts:    o,
		styles:  newStyles(plain),
		plain:   plain,
		input:   ti,
		spinner: sp,
		turn:    -1,
	}
	m.history = append(m.history, RenderHeader(o, 80))
	return m
}

// Init implements tea.Model.
func (m model) Init() tea.Cmd { return tea.Batch(textinput.Blink, m.spinner.Tick) }

// Update implements tea.Model.
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		if msg.Width > 4 {
			m.input.Width = msg.Width - 4
		} else {
			m.input.Width = msg.Width
		}

	case tea.KeyMsg:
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
		case "shift+tab":
			m.opts.Mode = nextMode(m.opts.Mode)
			m.applyMode()
		case "esc":
			m.showHelp = false
		case "?":
			if m.input.Value() == "" {
				m.showHelp = !m.showHelp
				return m, nil
			}
		case "up":
			m.scroll++
		case "down":
			if m.scroll > 0 {
				m.scroll--
			}
		case "enter":
			text := strings.TrimSpace(m.input.Value())
			if text == "" || m.running {
				return m, nil
			}
			m.interrupts = 0
			m.input.Reset()
			m.history = append(m.history, RenderUserTurn(m.opts, text))
			m.startTurn()
			return m, m.submit(text)
		}

	case spinner.TickMsg:
		if !m.running {
			return m, nil
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case turnStartedMsg:
		m.taskID = msg.taskID
		return m, m.openStream(msg.taskID)

	case streamOpenedMsg:
		m.stream = msg.stream
		m.cancel = msg.cancel
		return m, m.readEvent()

	case eventMsg:
		return m.handleEvent(msg.ev)

	case resultMsg:
		m.finishTurn(msg.final, msg.res, msg.err)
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
	return m, cmd
}

// startTurn resets per-turn counters.
func (m *model) startTurn() {
	m.running = true
	m.started = time.Now()
	m.tools = 0
	m.toolNames = nil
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
	return func() tea.Msg {
		if c == nil {
			return turnErrMsg{err: fmt.Errorf("no API client configured")}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		ref, err := c.SubmitTask(ctx, agentID, client.TaskSubmit{
			Input:     text,
			Execution: &core.ExecutionConfig{Mode: mode},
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
		if name, _ := ev.Data["tool"].(string); name != "" {
			m.toolNames = append(m.toolNames, name)
		}
		if line := RenderEvent(m.opts, ev); line != "" {
			m.history = append(m.history, line)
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
	if m.showHelp {
		return m.helpView()
	}
	var b strings.Builder
	b.WriteString(m.bodyView())
	b.WriteString("\n")
	b.WriteString(RenderInputFrame(m.opts, m.input.Value(), m.contentWidth(), m.opts.Mode))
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
	return strings.Join(lines[start:end], "\n")
}

// liveView renders the in-progress spinner and any streamed answer.
func (m model) liveView() string {
	var b strings.Builder
	b.WriteString("\n  " + m.spinner.View() + " Thinking…\n")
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

	p := tea.NewProgram(newModel(opts), tea.WithContext(ctx))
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
