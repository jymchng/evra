package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// mention is one @-addressable target. Agents are the durable identities; files
// are resolved against the workspace so a prompt can name either.
type mention struct {
	// Token is what gets inserted into the input, e.g. "@agt_123" or
	// "@main.go".
	Token       string
	Description string
	// Kind is "agent" or "file".
	Kind string
}

// mentionTargets returns the candidates for a filter. Agents come from the API;
// files are the workspace listing. A failure on either side is silent — the
// menu simply shows what it could resolve.
func (m model) mentionTargets(filter string) []mention {
	f := strings.ToLower(strings.TrimPrefix(filter, "@"))
	var out []mention

	// Ephemeral CLI agents are noise: every turn that omits --agent creates
	// one, so they would flood the menu with identical rows.
	seenToken := make(map[string]bool, len(m.knownAgents))
	for _, a := range m.knownAgents {
		if strings.HasPrefix(a.Name, "onlybash-cli") {
			continue
		}
		token := "@" + a.ID
		if a.Name != "" {
			token = "@" + a.Name
		}
		if seenToken[token] {
			continue
		}
		seenToken[token] = true
		if f != "" && !strings.Contains(strings.ToLower(token), f) {
			continue
		}
		out = append(out, mention{
			Token:       token,
			Description: a.Model + " · " + a.Mode,
			Kind:        "agent",
		})
	}

	for _, path := range m.files {
		// Session internals are not things an operator mentions.
		if strings.HasPrefix(path, "data/") || strings.HasSuffix(path, ".log") {
			continue
		}
		token := "@" + path
		if f != "" && !strings.Contains(strings.ToLower(path), f) {
			continue
		}
		out = append(out, mention{Token: token, Description: "file", Kind: "file"})
	}
	return out
}

// mentionMenu renders the @-completion list above the input rule, using the same
// two-column shape as the slash menu.
func mentionMenu(matches []mention, selected int, width int, st styles) string {
	if len(matches) == 0 {
		return ""
	}
	const maxRows = 8
	start := 0
	if selected >= maxRows {
		start = selected - maxRows + 1
	}
	end := start + maxRows
	if end > len(matches) {
		end = len(matches)
	}
	rows := matches[start:end]

	width0 := 0
	for _, mt := range rows {
		if w := len(mt.Token); w > width0 {
			width0 = w
		}
	}
	if width0 > 32 {
		width0 = 32
	}

	var b strings.Builder
	for i, mt := range rows {
		idx := start + i
		cursor := "  "
		if idx == selected {
			cursor = st.accent.Render("❯ ")
		}
		tok := mt.Token
		if pad := width0 - len(tok); pad > 0 {
			tok += strings.Repeat(" ", pad)
		}
		line := fmt.Sprintf("%s%s  %s", cursor, tok, truncate(mt.Description, width-width0-8))
		if idx == selected {
			b.WriteString(line)
		} else {
			b.WriteString(st.dim.Render(line))
		}
		b.WriteString("\n")
	}
	return b.String()
}

// agentsLoadedMsg carries the agent list for @mentions.
type agentsLoadedMsg struct{ agents []agentSummary }

// agentSummary is the subset of an agent the mention menu needs.
type agentSummary struct {
	ID    string
	Name  string
	Model string
	Mode  string
}

// loadMentionSources fetches agents and workspace files for the @ menu.
func (m model) loadMentionSources() tea.Cmd {
	c := m.opts.Client
	return func() tea.Msg {
		var out agentsLoadedMsg
		if c != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if agents, err := c.ListAgents(ctx, nil); err == nil {
				for _, a := range agents {
					out.agents = append(out.agents, agentSummary{
						ID:    a.ID,
						Name:  a.Name,
						Model: a.Model,
						Mode:  string(a.Execution.Mode),
					})
				}
			}
		}
		return out
	}
}

// workspaceFiles lists the files an operator can mention, as workspace-relative
// paths. It is bounded so a large tree cannot stall the UI.
func workspaceFiles(root string, limit int) []string {
	if root == "" || limit <= 0 {
		return nil
	}
	var files []string
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if path != root && (strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor") {
				return filepath.SkipDir
			}
			return nil
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			return nil
		}
		files = append(files, rel)
		if len(files) >= limit {
			return filepath.SkipAll
		}
		return nil
	})
	sort.Strings(files)
	return files
}

// activeMention reports whether the input currently ends in an @token being
// typed, and returns that token.
func activeMention(input string) (string, bool) {
	// The mention must start at the beginning of the input or after a space.
	i := strings.LastIndex(input, "@")
	if i < 0 {
		return "", false
	}
	if i > 0 && input[i-1] != ' ' && input[i-1] != '\n' {
		return "", false
	}
	token := input[i:]
	if strings.ContainsAny(token, " \n") {
		return "", false
	}
	return token, true
}

// applyMention replaces the in-progress @token in the input with the chosen
// token plus a trailing space.
func applyMention(input, chosen string) string {
	i := strings.LastIndex(input, "@")
	if i < 0 {
		return input + chosen + " "
	}
	return input[:i] + chosen + " "
}

// activeToken returns the in-progress @token, or "" when none is being typed.
func activeToken(input string) string {
	if tok, ok := activeMention(input); ok {
		return tok
	}
	return ""
}

// selectedMention returns the token under the mention menu cursor.
func (m model) selectedMention() (string, bool) {
	matches := m.mentionTargets(activeToken(m.input.Value()))
	if m.mentionSel < 0 || m.mentionSel >= len(matches) {
		return "", false
	}
	return matches[m.mentionSel].Token, true
}
