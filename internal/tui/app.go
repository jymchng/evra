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

// Mode cycling order for shift+tab.
var modeOrder = []core.AutonomyMode{core.ModeGuided, core.ModeAdaptive, core.ModeAutonomous}

type (
	eventMsg     struct{ ev *core.Event }
	streamEndMsg struct{ err error }
	turnDoneMsg  struct{ taskID string }
)

// model is the Bubble Tea model for the chat client.
type model struct {
	opts   Options
	styles styles
	width  int
	height int

	input    textinput.Model
	history  []string // rendered transcript blocks
	scroll   int      // lines scrolled up
	running  bool
	taskID   string
	started  time.Time
	tools    int
	tokens   int64
	cost     float64
	spinner  spinner.Model
	cancel   context.CancelFunc
	err      error
	showHelp bool
}

// newModel builds the initial model.
func newModel(o Options) model {
	ti := textinput.New()
	ti.Placeholder = `Try "summarise this repository"`
	ti.Prompt = "❯ "
	ti.Focus()
	ti.CharLimit = 8192

	sp := spinner.New()
	sp.Spinner = spinner.Spinner{Frames: SpinnerFrames, FPS: 10 * time.Second / 10}

	m := model{
		opts:    o,
		styles:  newStyles(o.Plain),
		input:   ti,
		spinner: sp,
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
		m.input.Width = msg.Width - 4

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			if m.running && m.cancel != nil {
				m.cancel()
				m.running = false
				m.history = append(m.history, m.styles.yellow.Render("■ cancelled")+"\n")
				return m, nil
			}
			return m, tea.Quit
		case "ctrl+d":
			if m.input.Value() == "" {
				return m, tea.Quit
			}
		case "ctrl+l":
			m.history = nil
			m.scroll = 0
		case "shift+tab":
			m.opts.Mode = nextMode(m.opts.Mode)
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
			m.input.Reset()
			m.history = append(m.history, RenderUserTurn(m.opts, text)+"\n")
			m.running = true
			m.started = time.Now()
			m.tools = 0
			m.tokens = 0
			m.cost = 0
			return m, tea.Batch(m.spinner.Tick, m.submit(text))
		}

	case spinner.TickMsg:
		if !m.running {
			return m, nil
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case eventMsg:
		return m.handleEvent(msg.ev)

	case streamEndMsg:
		m.running = false
		if msg.err != nil {
			m.history = append(m.history, m.styles.red.Render("✗ "+msg.err.Error())+"\n\n")
		}
		return m, nil
	}

	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m model) handleEvent(ev *core.Event) (tea.Model, tea.Cmd) {
	switch ev.Type {
	case "tool.start":
		m.tools++
		if line := RenderEvent(m.opts, ev); line != "" {
			m.history = append(m.history, line)
		}
	case "task.progress", "memory.updated":
		if n, ok := ev.Data["used_tokens"].(float64); ok {
			m.tokens = int64(n)
		}
		if c, ok := ev.Data["used_cost"].(float64); ok {
			m.cost = c
		}
	case "model.delta":
		if text, ok := ev.Data["text"].(string); ok {
			m.history = append(m.history, text)
		}
	case "task.completed":
		m.running = false
		output, _ := ev.Data["output"].(string)
		if output == "" {
			output = "task completed"
		}
		elapsed := time.Since(m.started)
		m.history = append(m.history,
			RenderStatus(m.opts, "Thought", elapsed, m.tools)+
				RenderAssistant(m.opts, output, m.width)+
				RenderCost(m.opts, CostVerbs[len(m.history)%len(CostVerbs)], elapsed, m.tokens, m.cost))
	case "task.failed":
		m.running = false
		msg, _ := ev.Data["error"].(string)
		m.history = append(m.history, m.styles.red.Render("✗ "+msg)+"\n\n")
	case "task.cancelled":
		m.running = false
		m.history = append(m.history, m.styles.yellow.Render("■ cancelled")+"\n\n")
	}
	return m, nil
}

// View implements tea.Model.
func (m model) View() string {
	if m.showHelp {
		return m.helpView()
	}

	var b strings.Builder
	// Header and transcript, limited to the visible height.
	body := strings.Join(m.history, "")
	lines := strings.Split(strings.TrimRight(body, "\n"), "\n")
	avail := m.height - 6
	if avail < 1 {
		avail = 1
	}
	if len(lines) > avail {
		lines = lines[len(lines)-avail:]
	}
	b.WriteString(strings.Join(lines, "\n"))
	b.WriteString("\n\n")

	rule := strings.Repeat("─", m.width)
	if m.opts.Plain {
		rule = strings.Repeat("-", 40)
	}
	if !m.opts.Plain {
		b.WriteString(m.styles.dim.Render(rule) + "\n")
	} else {
		b.WriteString(rule + "\n")
	}
	if m.running {
		b.WriteString(m.spinner.View() + " working…" + "\n")
	} else {
		b.WriteString(m.input.View() + "\n")
	}
	if !m.opts.Plain {
		b.WriteString(m.styles.dim.Render(rule) + "\n")
	} else {
		b.WriteString(rule + "\n")
	}
	ctxPct := int(m.tokens % 100)
	b.WriteString(RenderFooter(m.opts, m.opts.Mode, ctxPct, m.cost, 1))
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

func (m model) submit(text string) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		ref, err := m.opts.Client.SubmitTask(ctx, m.opts.AgentID,
			client.TaskSubmit{Input: text}, "")
		if err != nil {
			return streamEndMsg{err: err}
		}
		return turnDoneMsg{taskID: ref.TaskID}
	}
}

// Run starts the interactive client. It returns when the user exits or the
// context ends.
func Run(ctx context.Context, opts Options) error {
	if opts.Out == nil {
		opts.Out = io.Discard
	}

	if opts.Plain || plainForced(opts.Out) {
		return runPlain(ctx, opts)
	}

	p := tea.NewProgram(newModel(opts), tea.WithContext(ctx))
	_, err := p.Run()
	return err
}

// runPlain prints a non-interactive REPL-less banner and, when input is
// piped, submits a single task and streams its result as plain text.
func runPlain(ctx context.Context, opts Options) error {
	out := opts.Out
	fmt.Fprint(out, RenderHeader(opts, 0))

	lines, _ := readAllStrings()
	if strings.TrimSpace(lines) == "" {
		fmt.Fprintln(out, "(interactive input unavailable; pipe a task on stdin)")
		return nil
	}
	fmt.Fprint(out, RenderUserTurn(opts, strings.TrimSpace(lines)))

	ref, err := opts.Client.SubmitTask(ctx, opts.AgentID, client.TaskSubmit{Input: strings.TrimSpace(lines)}, "")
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
	for ev := range stream.Events {
		if line := RenderEvent(opts, ev); line != "" {
			fmt.Fprint(out, line)
			if ev.Type == "tool.start" {
				tools++
			}
		}
		switch ev.Type {
		case "task.completed":
			output, _ := ev.Data["output"].(string)
			tokens, _ := ev.Data["tokens"].(float64)
			cost, _ := ev.Data["cost_usd"].(float64)
			elapsed := time.Since(start)
			fmt.Fprint(out, RenderStatus(opts, "Thought", elapsed, tools))
			fmt.Fprint(out, RenderAssistant(opts, output, 80))
			fmt.Fprint(out, RenderCost(opts, CostVerbs[0], elapsed, int64(tokens), cost))
			return nil
		case "task.failed":
			msg, _ := ev.Data["error"].(string)
			return fmt.Errorf("%s", msg)
		case "task.cancelled":
			return nil
		}
	}
	return streamErr(stream)
}

func streamErr(s *client.EventStream) error {
	select {
	case err, _ := <-s.Errs:
		return err
	default:
		return nil
	}
}

// readAllStrings reads all of stdin as one string. It is a variable so tests
// can substitute input.
var stdinReader io.Reader = nil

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
