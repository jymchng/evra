package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// rewoundMsg reports /rewind: the conversation now ends before prompt.
type rewoundMsg struct {
	command string
	list    []string         // /rewind with no argument: the prompts, oldest first
	entries []map[string]any // what is left
	prompt  string           // the prompt rewound to, put back in the input
	fresh   bool             // rewound past the first prompt: start a new session
	err     error
}

// rewindCommand runs /rewind [n]: with no argument it lists the prompts of
// this conversation; /rewind n drops prompt n and everything after it from
// the conversation (what the model remembers) and puts the prompt back in
// the input to edit or resend. Files the agent changed are not restored.
func (m *model) rewindCommand(args string) tea.Cmd {
	command := strings.TrimSpace("/rewind " + args)
	c, id := m.opts.Client, m.sessionID
	if c == nil || id == "" {
		m.sessionReply(command, "Nothing to rewind yet.", true)
		return nil
	}
	if m.running {
		m.sessionReply(command, "Wait for the turn to finish before rewinding.", true)
		return nil
	}
	sel := strings.TrimSpace(args)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		tr, err := c.Transcript(ctx, id)
		if err != nil {
			return rewoundMsg{command: command, err: err}
		}
		raw, _ := tr["entries"].([]any)
		var entries []map[string]any
		var prompts []int // index of each user prompt in entries
		for _, v := range raw {
			e, ok := v.(map[string]any)
			if !ok {
				continue
			}
			if role, _ := e["role"].(string); role == "user" {
				if s, _ := e["content"].(string); strings.TrimSpace(s) != "" {
					prompts = append(prompts, len(entries))
				}
			}
			entries = append(entries, e)
		}
		if sel == "" {
			var list []string
			for _, i := range prompts {
				s, _ := entries[i]["content"].(string)
				list = append(list, firstLine(s))
			}
			return rewoundMsg{command: command, list: list}
		}
		n, err := strconv.Atoi(sel)
		if err != nil || n < 1 || n > len(prompts) {
			return rewoundMsg{command: command, err: fmt.Errorf("no prompt %q: /rewind lists them (1–%d)", sel, len(prompts))}
		}
		cut := prompts[n-1]
		prompt, _ := entries[cut]["content"].(string)
		kept := entries[:cut]
		if n == 1 {
			// Nothing of the conversation is left: go on in a new session.
			return rewoundMsg{command: command, prompt: prompt, fresh: true}
		}
		if err := c.PutTranscript(ctx, id, map[string]any{"entries": kept}); err != nil {
			return rewoundMsg{command: command, err: err}
		}
		return rewoundMsg{command: command, entries: kept, prompt: prompt}
	}
}

// rewindListText numbers the prompts for /rewind.
func rewindListText(list []string) string {
	if len(list) == 0 {
		return "No prompts to rewind to."
	}
	var b strings.Builder
	b.WriteString("Rewind the conversation to before a prompt with /rewind <n> (files are not restored):")
	for i, p := range list {
		fmt.Fprintf(&b, "\n%2d. %s", i+1, p)
	}
	return b.String()
}
