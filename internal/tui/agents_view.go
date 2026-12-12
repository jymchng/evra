package tui

// The in-place agent view: a subagent or session transcript shown instead of
// the main conversation.

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jymchng/onlybash/internal/client"
	"github.com/jymchng/onlybash/internal/core"
)

// Agent view

// agentView holds the transcript shown while viewing an agent.
type agentView struct {
	entries []map[string]any
	err     error
	loading bool
	// turns are the session's tasks in order, each with its completion
	// figures once it has ended, for the "Thought for …" and "✻ … for …"
	// lines the main conversation draws around a finished turn.
	turns []viewTurn
}

// viewTurn is one task (turn) of the viewed session.
type viewTurn struct {
	TaskID  string
	Input   string
	State   core.TaskState
	Done    bool // completed, with the figures below
	Elapsed time.Duration
	Tokens  int64
	Cost    float64
}

// agentViewMsg carries a fetched transcript.
type agentViewMsg struct {
	key     string
	entries []map[string]any
	err     error
	// resumed is a follow-up task of a hub-opened session (not a subagent
	// row, so no snapshot reports it) that had ended when the transcript
	// was read; done carries its final state.
	resumed string
	done    *core.Task
	turns   []viewTurn
}

// loadView fetches the viewed agent's session transcript.
func (m model) loadView() tea.Cmd {
	c := m.opts.Client
	e := m.viewedEntry()
	if c == nil || e == nil {
		return nil
	}
	key, sessionID, taskID := m.viewKey, e.SessionID, e.TaskID
	resumed := ""
	if m.findEntry(m.viewKey) < 0 {
		resumed = e.Resumed
	}
	known := map[string]viewTurn{}
	if m.view != nil {
		for _, t := range m.view.turns {
			if t.Done {
				known[t.TaskID] = t
			}
		}
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		// Read the follow-up's state before the transcript, so a transcript
		// read after it ended holds the whole reply.
		var done *core.Task
		if resumed != "" {
			if t, err := c.GetTask(ctx, resumed); err == nil && t.State.Terminal() {
				done = t
			}
		}
		if sessionID == "" && taskID != "" {
			if t, err := c.GetTask(ctx, taskID); err == nil {
				sessionID = t.SessionID
			}
		}
		if sessionID == "" {
			return agentViewMsg{key: key} // not started yet
		}
		tr, err := c.Transcript(ctx, sessionID)
		if taskID == "" && client.IsNotFound(err) {
			return agentViewMsg{key: key}
		}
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
		return agentViewMsg{key: key, entries: entries, resumed: resumed, done: done, turns: loadViewTurns(ctx, c, sessionID, known)}
	}
}

// agentLiveStatus is the viewed agent's spinner and tip, drawn above the
// composer exactly where the main conversation draws its own ("" when the
// agent is not working).
func (m model) agentLiveStatus() string {
	e := m.viewedEntry()
	if e == nil || !e.live() {
		return ""
	}
	st := m.styles
	meta := shortDuration(e.elapsed(time.Now()))
	if e.Tokens > 0 {
		meta += " · ↓ " + humanTokens(e.Tokens) + " tokens"
	}
	verb := m.verb
	if verb == "" {
		verb = "Working"
	}
	glyph := m.spinnerGlyph()
	if m.plain {
		return "\n" + glyph + " " + verb + "… (" + meta + ")\n" + "  ⎿  " + m.tip + "\n"
	}
	return "\n" + st.accent.Render(glyph) + st.dim.Render(" "+verb+"… ("+meta+")") + "\n" + st.dim.Render("  ⎿  "+m.tip) + "\n"
}

// backgroundAgentShell moves the viewed agent's foreground shell to the
// background (ctrl+b), as the key does for the main conversation's.
func (m *model) backgroundAgentShell(e subagentEntry) tea.Cmd {
	if i := m.findEntry(e.TaskID); i >= 0 {
		m.subagents[i].openFg = false
	}
	m.toast, m.toastUntil = "command moved to the background", time.Now().Add(3*time.Second)
	c, task := m.opts.Client, e.activeTask()
	if c == nil || task == "" {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = c.BackgroundTask(ctx, task)
		return nil
	}
}

// stale reports that the view was read while one of its turns still ran,
// so one more read picks up how it ended.
func (v *agentView) stale() bool {
	if v == nil {
		return false
	}
	for _, t := range v.turns {
		if !t.State.Terminal() {
			return true
		}
	}
	return false
}

// loadViewTurns lists the session's tasks in order and reads each completed
// one's task.completed figures (once: known carries those already read).
func loadViewTurns(ctx context.Context, c *client.Client, sessionID string, known map[string]viewTurn) []viewTurn {
	tasks, err := c.ListTasks(ctx, map[string]string{"session_id": sessionID})
	if err != nil {
		return nil
	}
	sort.SliceStable(tasks, func(i, j int) bool { return tasks[i].CreatedAt.Before(tasks[j].CreatedAt) })
	out := make([]viewTurn, 0, len(tasks))
	for _, t := range tasks {
		if k, ok := known[t.ID]; ok {
			out = append(out, k)
			continue
		}
		vt := viewTurn{TaskID: t.ID, Input: t.Input, State: t.State}
		if t.State == core.TaskCompleted {
			vt.Done = true
			if t.StartedAt != nil && t.FinishedAt != nil {
				vt.Elapsed = t.FinishedAt.Sub(*t.StartedAt)
			}
			if evs, err := c.Events(ctx, t.ID, 0); err == nil {
				for _, ev := range evs {
					if ev.Type != "task.completed" {
						continue
					}
					if ms, ok := ev.Data["elapsed_ms"].(float64); ok && ms > 0 {
						vt.Elapsed = time.Duration(ms) * time.Millisecond
					}
					if n, ok := ev.Data["tokens"].(float64); ok {
						vt.Tokens = int64(n)
					}
					if c, ok := ev.Data["cost_usd"].(float64); ok {
						vt.Cost = c
					}
				}
			}
		}
		out = append(out, vt)
	}
	return out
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
		b.WriteString(renderTranscriptTurns(m.opts, st, v.entries, width, v.turns))
	}
	if e.live() {
		// As the main conversation draws a running turn: the call in
		// flight (not in the transcript until it returns), then the
		// spinner with its verb and the rotating tip.
		if e.openCall != "" && (v == nil || !transcriptHasCall(v.entries, e.openCall)) {
			avail := width - len(toolDisplayName(e.openName)) - 5
			b.WriteString(RenderTool(m.opts, e.openName, toolPreviewN(e.openName, e.openData, max(10, avail))))
			if e.openFg {
				b.WriteString("     " + st.dim.Render(ctrlBHint()) + "\n")
			}
		}
		// The spinner sits above the composer (agentLiveStatus).
	} else if e.State == core.TaskFailed {
		reason := previewOneLine(e.Error)
		if reason == "" {
			reason = "no reason recorded (onlybash logs " + firstNonEmptyStr(e.SessionID, e.TaskID) + ")"
		}
		b.WriteString("\n" + st.red.Render("✗ Failed: "+reason) + "\n")
	} else if e.State == core.TaskCancelled {
		b.WriteString("\n" + st.yellow.Render("■ Stopped") + "\n")
	}
	return b.String()
}

// renderTranscriptEntries renders session transcript entries exactly as the
// main conversation draws them live: ❯ prompt, ● Tool(args) for each call
// with its ⎿ result block beneath, ● answer text.
func renderTranscriptEntries(o Options, st styles, entries []map[string]any, width int) string {
	return renderTranscriptTurns(o, st, entries, width, nil)
}

// transcriptHasCall reports whether the transcript holds tool call id.
func transcriptHasCall(entries []map[string]any, id string) bool {
	for _, en := range entries {
		calls, _ := en["tool_calls"].([]any)
		for _, c := range calls {
			if call, _ := c.(map[string]any); call != nil && call["id"] == id {
				return true
			}
		}
	}
	return false
}

// renderTranscriptTurns is renderTranscriptEntries that also draws, for each
// finished turn in turns, the lines the main conversation draws when a turn
// ends: "Thought for 6s, ran 2 shell commands" above the answer and
// "✻ Brewed for 6s · 15.0k tokens" under it.
func renderTranscriptTurns(o Options, st styles, entries []map[string]any, width int, turns []viewTurn) string {
	// Split the entries into turns: a user entry whose text is the next
	// task's input starts that task's turn.
	turnOf := make([]int, len(entries))
	cur, next := -1, 0
	for i, en := range entries {
		if role, _ := en["role"].(string); role == "user" && next < len(turns) {
			content, _ := en["content"].(string)
			for k := next; k < len(turns); k++ {
				if strings.TrimSpace(turns[k].Input) == strings.TrimSpace(content) {
					cur, next = k, k+1
					break
				}
			}
		}
		turnOf[i] = cur
	}
	// The answer of a finished turn is its last assistant text; the tool
	// calls before it make the summary.
	answerAt := map[int]int{} // turn → entry index
	acts := map[int][]toolAct{}
	lastOf := map[int]int{}
	failedCall := map[string]bool{}
	for _, en := range entries {
		if role, _ := en["role"].(string); role == "tool" {
			id, _ := en["tool_call_id"].(string)
			name, _ := en["name"].(string)
			content, _ := en["content"].(string)
			if _, _, _, _, failed := transcriptToolResult(name, content); failed {
				failedCall[id] = true
			}
		}
	}
	for i, en := range entries {
		t := turnOf[i]
		if t < 0 || !turns[t].Done {
			continue
		}
		lastOf[t] = i
		role, _ := en["role"].(string)
		if role != "assistant" {
			continue
		}
		if content, _ := en["content"].(string); strings.TrimSpace(content) != "" {
			answerAt[t] = i
		}
		calls, _ := en["tool_calls"].([]any)
		for _, c := range calls {
			call, _ := c.(map[string]any)
			name, _ := call["name"].(string)
			if name == "ask_user_question" || name == "exit_plan_mode" {
				continue
			}
			id, _ := call["id"].(string)
			raw, _ := call["arguments"].(string)
			command, _ := argsPreviewData(name, raw)["command"].(string)
			acts[t] = append(acts[t], toolAct{Name: name, Command: command, Failed: failedCall[id]})
		}
	}
	thought := func(t int) string {
		return RenderStatusSummary(o, "Thought", turns[t].Elapsed, TurnSummary(acts[t]))
	}
	cost := func(t int) string {
		return RenderCost(o, CostVerb(t), turns[t].Elapsed, turns[t].Tokens, turns[t].Cost)
	}
	var b strings.Builder
	names := map[string]string{} // tool call id → tool name
	results := map[string]map[string]any{}
	for _, en := range entries {
		if role, _ := en["role"].(string); role == "tool" {
			if id, _ := en["tool_call_id"].(string); id != "" {
				results[id] = en
			}
		}
	}
	done := map[string]bool{}
	writeResult := func(en map[string]any, name string) {
		content, _ := en["content"].(string)
		summary, detail, errs, more, failed := transcriptToolResult(name, content)
		if summary != "" {
			b.WriteString(RenderToolBlock(o, fitWidth(summary, width-6), fitLines(detail, width-6), fitLines(errs, width-6), more, failed))
		}
	}
	for idx, en := range entries {
		role, _ := en["role"].(string)
		content, _ := en["content"].(string)
		switch role {
		case "system":
			continue
		case "user":
			if strings.TrimSpace(content) != "" {
				b.WriteString(RenderUserTurn(o, wrapPrompt(content, width)))
			}
		case "tool":
			id, _ := en["tool_call_id"].(string)
			if done[id] {
				continue // drawn under its call
			}
			name, _ := en["name"].(string)
			if name == "" {
				name = names[id]
			}
			writeResult(en, name)
		default:
			closing := -1 // the finished turn this entry answers
			if t := turnOf[idx]; t >= 0 && turns[t].Done {
				if at, ok := answerAt[t]; ok && at == idx {
					closing = t
				}
			}
			if closing >= 0 {
				b.WriteString(thought(closing) + RenderAssistant(o, content, width))
			} else if strings.TrimSpace(content) != "" {
				b.WriteString(RenderAssistant(o, content, width) + "\n")
			}
			calls, _ := en["tool_calls"].([]any)
			for _, c := range calls {
				call, _ := c.(map[string]any)
				name, _ := call["name"].(string)
				id, _ := call["id"].(string)
				raw, _ := call["arguments"].(string)
				names[id] = name
				avail := width - len(toolDisplayName(name)) - 5
				b.WriteString(RenderTool(o, name, toolPreviewN(name, argsPreviewData(name, raw), max(10, avail))))
				// Its result right beneath, as the live view draws it.
				if r, ok := results[id]; ok && id != "" {
					writeResult(r, name)
					done[id] = true
				}
			}
			if closing >= 0 {
				b.WriteString(cost(closing))
			}
		}
	}
	return b.String()
}

// argsPreviewData shapes a call's raw arguments like a tool.start event's
// data, so toolPreviewN draws the same header.
func argsPreviewData(name, raw string) map[string]any {
	data := map[string]any{"arguments": raw}
	var args map[string]any
	if json.Unmarshal([]byte(raw), &args) != nil {
		return data
	}
	for k, v := range args {
		data[k] = v
	}
	switch {
	case name == "skill":
		data["command"], _ = args["name"].(string)
	case strings.HasPrefix(name, "mcp__"):
		keys := make([]string, 0, len(args))
		for k := range args {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, fmt.Sprintf("%s: %v", k, args[k]))
		}
		data["command"] = strings.Join(parts, ", ")
	}
	return data
}

// transcriptToolResult summarises a stored tool result as the live ⎿ block:
// the runtime's summary words, output lines, stderr in red.
func transcriptToolResult(name, content string) (summary string, detail, errs []string, more int, failed bool) {
	var obj map[string]any
	if json.Unmarshal([]byte(content), &obj) != nil {
		return previewOneLine(strings.TrimSpace(content)), nil, nil, 0, false
	}
	if msg, _ := obj["error"].(string); msg != "" {
		return "Error: " + previewOneLine(msg), nil, nil, 0, true
	}
	lines := func(s string) []string {
		s = strings.TrimRight(s, "\n")
		if s == "" {
			return nil
		}
		return strings.Split(s, "\n")
	}
	clip := func(ls []string) ([]string, int) {
		if len(ls) > 3 {
			return ls[:3], len(ls) - 3
		}
		return ls, 0
	}
	switch strings.ToLower(name) {
	case "bash":
		if _, ok := obj["shell_id"]; ok {
			return "Running in the background (↓ to manage)", nil, nil, 0, false
		}
		out, errOut := lines(str(obj["stdout"])), lines(str(obj["stderr"]))
		code, _ := obj["exit_code"].(float64)
		if code != 0 {
			e, n := clip(append(out, errOut...))
			return fmt.Sprintf("Error: Exit code %d", int(code)), nil, e, n, true
		}
		if len(out) == 0 && len(errOut) == 0 {
			return "(No output)", nil, nil, 0, false
		}
		all := append(out, errOut...)
		d, n := clip(all[1:])
		return all[0], d, nil, n, false
	case "read":
		if n, ok := obj["lines"].(float64); ok {
			return fmt.Sprintf("Read %d %s", int(n), pluralWord(int(n), "line", "lines")), nil, nil, 0, false
		}
	case "write":
		if n, ok := obj["lines"].(float64); ok {
			return fmt.Sprintf("Wrote %d %s to %s", int(n), pluralWord(int(n), "line", "lines"), str(obj["path"])), nil, nil, 0, false
		}
	case "edit":
		return "Updated " + str(obj["path"]), nil, nil, 0, false
	}
	return previewOneLine(toolContentPreview(content)), nil, nil, 0, false
}

func str(v any) string { s, _ := v.(string); return s }

func pluralWord(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func fitLines(ls []string, w int) []string {
	out := make([]string, len(ls))
	for i, l := range ls {
		out[i] = fitWidth(l, w)
	}
	return out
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

// PlainTranscript renders transcript entries as the conversation shows them,
// without colour: what `onlybash logs <session>` prints.
func PlainTranscript(entries []map[string]any, width int) string {
	return renderTranscriptEntries(Options{}, newStyles(true), entries, width)
}
