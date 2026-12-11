package tui

// /goal, after Claude Code's (research/claude-code-agent-ux/screenshots/
// cc-69..71):
//
//	❯ /goal a file named done.txt exists
//	  ⎿  Goal set: a file named done.txt exists
//	● …the agent works…
//	✔ Goal achieved (5s · 1 turn · 280 tokens)
//
// While a goal is set, "◎ /goal active (5s)" sits flush right above the
// prompt. When a turn ends, the server checks the condition against the
// conversation (POST /v1/sessions/{id}/goal/check); if it is not met yet,
// the reason goes back to the agent and the next turn starts. Esc pauses
// the loop; /goal clear ends it; /goal alone shows it.

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jymchng/onlybash/internal/client"
)

type goalState struct {
	cond     string
	set      time.Time
	turns    int
	tokens   int64
	checking bool
	paused   bool // interrupted: no automatic next turn
}

type goalCheckedMsg struct {
	res *client.GoalCheck
	err error
}

// goalPrompt is the first turn's prompt; goalContinue the next ones'.
func goalPrompt(cond string) string {
	return "Work toward this goal and stop when it is met: " + cond
}

func goalContinue(cond, reason string) string {
	return fmt.Sprintf("Goal check: «%s» is not met yet: %s Keep working toward it and stop when it is met.", cond, strings.TrimSpace(reason))
}

// goalCommand runs /goal [condition|clear].
func (m *model) goalCommand(args string) tea.Cmd {
	args = strings.TrimSpace(args)
	line := m.styles.dim.Render("  ⎿  ")
	switch {
	case args == "":
		m.openInfo("Goal")
		return nil
	case args == "clear" || args == "off" || args == "stop":
		m.history = append(m.history, RenderUserTurn(m.opts, "/goal "+args))
		if m.goal == nil {
			m.history = append(m.history, line+"No goal set\n\n")
			return nil
		}
		m.history = append(m.history, line+"Goal cleared: "+m.goal.cond+"\n\n")
		m.goal = nil
		return nil
	}
	m.history = append(m.history, RenderUserTurn(m.opts, "/goal "+args), line+"Goal set: "+args+"\n\n")
	m.goal = &goalState{cond: args, set: time.Now()}
	if m.running {
		// The running turn goes on; the check follows it.
		return nil
	}
	m.startTurn()
	return m.submit(goalPrompt(args))
}

// afterTurnGoal starts the check when a turn ends with a goal set.
func (m *model) afterTurnGoal(err error) tea.Cmd {
	g := m.goal
	if g == nil || g.paused {
		return nil
	}
	g.turns++
	g.tokens += m.tokens
	if err != nil {
		g.paused = true
		return nil
	}
	c, sid := m.opts.Client, m.sessionID
	if c == nil || sid == "" {
		return nil
	}
	g.checking = true
	cond := g.cond
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		res, err := c.CheckGoal(ctx, sid, cond)
		return goalCheckedMsg{res: res, err: err}
	}
}

// applyGoalCheck ends the goal or starts the next turn.
func (m *model) applyGoalCheck(msg goalCheckedMsg) tea.Cmd {
	g := m.goal
	if g == nil {
		return nil // cleared meanwhile
	}
	g.checking = false
	if msg.err != nil {
		g.paused = true
		m.history = append(m.history, m.errorLine("goal check: "+msg.err.Error()))
		return nil
	}
	g.tokens += msg.res.Tokens
	if msg.res.Met {
		m.history = append(m.history, m.styles.green.Render("✔")+" Goal achieved "+m.styles.dim.Render(fmt.Sprintf("(%s · %s · %s tokens)",
			shortDuration(time.Since(g.set).Round(time.Second)), plural(g.turns, "turn", "turns"), humanTokens(g.tokens)))+"\n\n")
		m.goal = nil
		return nil
	}
	m.history = append(m.history, m.styles.dim.Render("◎ Goal not met yet: "+msg.res.Reason)+"\n\n")
	if m.running || m.question != nil {
		return nil
	}
	m.startTurn()
	return m.submit(goalContinue(g.cond, msg.res.Reason))
}

// goalIndicator is "◎ /goal active (5s)", or nil text with no goal.
func (m model) goalIndicator() string {
	g := m.goal
	if g == nil {
		return ""
	}
	state := "active"
	if g.paused {
		state = "paused"
	}
	return fmt.Sprintf("◎ /goal %s (%s)", state, shortDuration(time.Since(g.set).Round(time.Second)))
}

// goalTab is the /goal sheet's body.
func (m model) goalTab() []string {
	st := m.styles
	g := m.goal
	if g == nil {
		return []string{st.dim.Render("No goal set"), "", st.dim.Render("/goal <condition> to set one")}
	}
	state := "active"
	switch {
	case g.checking:
		state = "checking"
	case g.paused:
		state = "paused · send a message to resume"
	}
	return []string{
		g.cond, "",
		st.bold.Render("Status:") + "  " + state,
		st.bold.Render("Set:") + "     " + shortDuration(time.Since(g.set).Round(time.Second)) + " ago",
		st.bold.Render("Turns:") + "   " + fmt.Sprint(g.turns),
		st.bold.Render("Tokens:") + "  " + humanTokens(g.tokens),
		"", st.dim.Render("/goal clear to stop"),
	}
}
