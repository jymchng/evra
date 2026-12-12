package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/jymchng/onlybash/internal/core"
)

func TestTurnSummaryMatchesClaudeCode(t *testing.T) {
	t.Parallel()
	got := TurnSummary([]toolAct{
		{Name: "bash", Command: "pwd && find . -maxdepth 2 -type f | sort"},
		{Name: "bash", Command: "seq 1 12"},
		{Name: "bash", Command: "true"},
		{Name: "bash", Command: "ls /nope", Failed: true},
	})
	// cc-41: "listed 1 directory, ran 3 shell commands · 1 failed" (CC
	// counts the failing ls as a command; listing is decided by the verb).
	if got != "listed 2 directories, ran 2 shell commands · 1 failed" {
		t.Fatalf("got %q", got)
	}
	line := RenderStatusSummary(plainOpts(), "Thought", 8*time.Second, got)
	if !strings.HasPrefix(line, "Thought for 8s, listed 2 directories") {
		t.Fatalf("line %q", line)
	}
	if l := RenderStatusSummary(plainOpts(), "Thought", 8*time.Second, ""); l != "Thought for 8s\n\n" {
		t.Fatalf("no tools: %q", l)
	}
}

func TestShellResultBlock(t *testing.T) {
	t.Parallel()
	m := newModel(plainOpts())
	m.width = 60
	long := "pwd && find . -maxdepth 2 -type f | sed 's#^./##' | sort | head -n 40 | awk '{print NR}'"
	mm, _ := m.handleEvent(&core.Event{Type: "tool.start", Data: map[string]any{"tool": "bash", "tool_call_id": "c1", "command": long}})
	m = mm.(model)
	mm, _ = m.handleEvent(&core.Event{Type: "tool.end", Data: map[string]any{
		"tool": "bash", "tool_call_id": "c1", "summary": "1",
		"output": []any{"2", "3"}, "stderr": []any{}, "more": float64(9),
	}})
	m = mm.(model)
	mm, _ = m.handleEvent(&core.Event{Type: "tool.start", Data: map[string]any{"tool": "bash", "tool_call_id": "c2", "command": "ls /nope"}})
	m = mm.(model)
	mm, _ = m.handleEvent(&core.Event{Type: "tool.end", Data: map[string]any{
		"tool": "bash", "tool_call_id": "c2", "summary": "Error: Exit code 2",
		"stderr": []any{"ls: cannot access '/nope': No such file or directory"},
	}})
	m = mm.(model)
	out := strings.Join(m.history, "")
	for _, want := range []string{
		"● Bash(pwd && find . -maxdepth 2", "…)\n",
		"  ⎿  1\n     2\n     3\n     … +9 lines\n",
		"● Bash(ls /nope)\n  ⎿  Error: Exit code 2\n     ls: cannot access",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	for _, l := range strings.Split(strings.ReplaceAll(out, headerMarker, ""), "\n") {
		if len([]rune(l)) > 60 {
			t.Fatalf("line wider than the window: %q", l)
		}
	}
	if !m.toolActs[1].Failed || m.toolActs[0].Failed {
		t.Fatalf("acts %+v", m.toolActs)
	}
}

func TestAgentRowFollowsSessionEvents(t *testing.T) {
	t.Parallel()
	m := newModel(plainOpts())
	m.width = 100
	step := func(ev core.Event) {
		t.Helper()
		mm, _ := m.handleEvent(&ev)
		m = mm.(model)
	}
	view := func() string { return m.expandAgentRows(strings.Join(m.history, "")) }

	step(core.Event{Type: "tool.start", Data: map[string]any{
		"tool": "task", "tool_call_id": "call_9", "arguments": `{"description":"Inspect repository files","agent_id":"helper"}`,
	}})
	if v := view(); !strings.Contains(v, "● Agent(Inspect repository files)\n  ⎿  Initializing…") {
		t.Fatalf("initial row:\n%s", v)
	}
	step(core.Event{Type: "subagent.started", Data: map[string]any{"tool_call_id": "call_9", "child_task_id": "tsk_c", "description": "Inspect repository files"}})
	for i, cmd := range []string{"ls", "cat a.go", "pwd", "wc -l b.go"} {
		step(core.Event{Type: "subagent.progress", Data: map[string]any{
			"child_task_id": "tsk_c", "tool": "bash", "command": cmd, "tool_uses": float64(i + 1), "tokens": float64(1200 * (i + 1)),
		}})
	}
	v := view()
	if !strings.Contains(v, "  ⎿  Bash(cat a.go)\n     Bash(pwd)\n     Bash(wc -l b.go)\n     +1 more tool use") {
		t.Fatalf("running row:\n%s", v)
	}
	step(core.Event{Type: "subagent.finished", Data: map[string]any{
		"tool_call_id": "call_9", "child_task_id": "tsk_c", "state": "COMPLETED",
		"tool_uses": float64(4), "tokens": float64(34500), "elapsed_ms": float64(62000),
	}})
	step(core.Event{Type: "tool.end", Data: map[string]any{"tool": "task", "tool_call_id": "call_9", "summary": "Done"}})
	v = view()
	if !strings.Contains(v, "● Agent(Inspect repository files)\n  ⎿  Done (4 tool uses · 34.5k tokens · 1m02s)") {
		t.Fatalf("finished row:\n%s", v)
	}
	if strings.Count(v, "Agent(") != 1 || strings.Contains(v, "⎿  Done\n") {
		t.Fatalf("row duplicated or static Done left:\n%s", v)
	}
}

func TestSpaceBlocks(t *testing.T) {
	t.Parallel()
	in := "\x1b[34m● \x1b[0mAgent(Repository overview)\n  ⎿  Done (4 tool uses)\n● Agent(Inspect architecture)\n  ⎿  Done\n● Bash(pwd)\n  ⎿  Error: Exit code 2\n\n● Already spaced\n"
	want := "● Agent(Repository overview)\n  ⎿  Done (4 tool uses)\n\n● Agent(Inspect architecture)\n  ⎿  Done\n\n● Bash(pwd)\n  ⎿  Error: Exit code 2\n\n● Already spaced\n"
	if got := stripANSI(spaceBlocks(in)); got != want {
		t.Fatalf("got:\n%q\nwant:\n%q", got, want)
	}
}

func TestSubagentTranscriptLooksLikeMain(t *testing.T) {
	t.Parallel()
	o := plainOpts()
	entries := []map[string]any{
		{"role": "system", "content": "sys"},
		{"role": "user", "content": "Inspect the repo"},
		{"role": "assistant", "content": "", "tool_calls": []any{
			map[string]any{"id": "c1", "name": "bash", "arguments": `{"command":"ls -1"}`},
			map[string]any{"id": "c2", "name": "bash", "arguments": `{"command":"sed -n 1p README.md"}`},
		}},
		{"role": "tool", "tool_call_id": "c1", "name": "bash", "content": `{"exit_code":0,"stdout":"a\nb\nc\nd\ne\n","stderr":""}`},
		{"role": "tool", "tool_call_id": "c2", "content": `{"exit_code":2,"stdout":"","stderr":"sed: can't read README.md: No such file or directory\n"}`},
		{"role": "assistant", "content": "Two files."},
	}
	got := stripANSI(spaceBlocks(renderTranscriptEntries(o, newStyles(true), entries, 100)))
	for _, want := range []string{
		"❯ Inspect the repo",
		"● Bash(ls -1)\n  ⎿  a\n",
		"… +1 lines\n\n● Bash(sed -n 1p README.md)\n  ⎿  Error",
		"  ⎿  a\n     b\n     c\n     d\n     … +1 lines\n",
		"  ⎿  Error: Exit code 2\n     sed: can't read README.md: No such file or directory\n",
		"● Two files.",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

// A finished turn in the agent view ends exactly as the main conversation
// ends one: the "Thought for" summary above the answer and the "✻" cost
// line under it; a turn still running gets neither.
func TestAgentViewTurnLinesMatchMain(t *testing.T) {
	t.Parallel()
	o := plainOpts()
	turn := func(in, ls, answer string) []map[string]any {
		return []map[string]any{
			{"role": "user", "content": in},
			{"role": "assistant", "tool_calls": []any{map[string]any{"id": in + "1", "name": "bash", "arguments": `{"command":"ls"}`}}},
			{"role": "tool", "tool_call_id": in + "1", "name": "bash", "content": `{"exit_code":0,"stdout":"` + ls + `\n","stderr":""}`},
			{"role": "assistant", "tool_calls": []any{map[string]any{"id": in + "2", "name": "bash", "arguments": `{"command":"wc -l main.go"}`}}},
			{"role": "tool", "tool_call_id": in + "2", "name": "bash", "content": `{"exit_code":0,"stdout":"2 main.go\n","stderr":""}`},
			{"role": "assistant", "content": answer},
		}
	}
	entries := append(turn("first", "main.go", "DONE"), turn("second", "x.go", "AGAIN")...)
	turns := []viewTurn{
		{TaskID: "t1", Input: "first", Done: true, Elapsed: 6 * time.Second, Tokens: 15000},
		{TaskID: "t2", Input: "second"}, // still running
	}
	got := renderTranscriptTurns(o, newStyles(true), entries, 100, turns)
	want := RenderStatusSummary(o, "Thought", 6*time.Second, "listed 1 directory, ran 1 shell command") +
		RenderAssistant(o, "DONE", 100) + RenderCost(o, CostVerb(0), 6*time.Second, 15000, 0)
	if !strings.Contains(got, want) {
		t.Fatalf("finished turn should end as main's:\nwant %q\nin   %q", want, got)
	}
	if strings.Count(got, "Thought for") != 1 || strings.Count(got, "✻") != 1 {
		t.Fatalf("the running turn should have no summary or cost line:\n%s", got)
	}
	// Without turn figures (other callers) nothing is added.
	if plain := renderTranscriptEntries(o, newStyles(true), entries, 100); strings.Contains(plain, "Thought for") {
		t.Fatalf("no figures, no lines:\n%s", plain)
	}
}

// While an agent runs a tool, its view shows the call in flight and the
// spinner with main's verb and tip, as the main conversation does.
func TestAgentViewShowsCallInFlight(t *testing.T) {
	t.Parallel()
	m := agentModel()
	m.verb, m.tip = "Boondoggling", "Tip: Press esc to interrupt the current turn"
	e := subagentEntry{TaskID: "t_a", AgentID: "a", SessionID: "s", State: core.TaskRunning, Name: "runner"}
	e.absorbEvents("t_a", []*core.Event{{Seq: 1, Type: "tool.start", Data: map[string]any{"tool": "bash", "tool_call_id": "c9", "command": "sleep 30"}}})
	m.subagents = append(m.subagents, e)
	m.viewKey = "t_a"
	m.view = &agentView{}
	body := stripANSI(m.agentViewBody(100))
	if !strings.Contains(body, "● Bash(sleep 30)\n     (ctrl+b") {
		t.Fatalf("open call with its ctrl+b hint missing:\n%s", body)
	}
	if strings.Contains(body, "Boondoggling") {
		t.Fatalf("the spinner belongs above the composer, not in the body:\n%s", body)
	}
	status := stripANSI(m.agentLiveStatus())
	for _, want := range []string{"Boondoggling… (", "  ⎿  Tip: Press esc to interrupt the current turn"} {
		if !strings.Contains(status, want) {
			t.Fatalf("missing %q in:\n%s", want, status)
		}
	}
	m = update(t, m, keyMsg("ctrl+b"))
	if m.subagents[len(m.subagents)-1].openFg {
		t.Fatal("ctrl+b in the agent view should background the agent's shell")
	}
	e.absorbEvents("t_a", []*core.Event{{Seq: 2, Type: "tool.end", Data: map[string]any{"tool_call_id": "c9"}}})
	if e.openCall != "" {
		t.Fatal("tool.end should close the call")
	}
}
