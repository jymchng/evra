package main

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/jymchng/onlybash/internal/client"
	"github.com/jymchng/onlybash/internal/core"
)

func conversationTasks(tasks []*core.Task, inScope func(string) bool) []*core.Task {
	var rows []*core.Task
	seen := map[string]bool{}
	sort.SliceStable(tasks, func(i, j int) bool { return tasks[i].CreatedAt.After(tasks[j].CreatedAt) })
	for _, t := range tasks {
		if t.ParentTaskID != "" || t.SessionID == "" || seen[t.SessionID] || !inScope(t.Metadata["project_dir"]) {
			continue
		}
		rows = append(rows, t)
		seen[t.SessionID] = true
	}
	return rows
}

func selectConversation(ctx context.Context, c *client.Client, ws string, latest bool, args []string, out io.Writer) (*core.Session, []map[string]any, error) {
	var id string
	if len(args) == 1 && strings.HasPrefix(args[0], "ses_") {
		id = args[0]
	} else {
		tasks, err := c.ListTasks(ctx, nil)
		if err != nil {
			return nil, nil, err
		}
		ws, err = filepath.Abs(ws)
		if err != nil {
			return nil, nil, err
		}
		rows := conversationTasks(tasks, func(dir string) bool { return dir == ws })
		if len(rows) == 0 {
			return nil, nil, fmt.Errorf("no conversations in %s", ws)
		}
		id = rows[0].SessionID
		if !latest {
			sessions, err := c.ListSessions(ctx, nil)
			if err != nil {
				return nil, nil, err
			}
			titles := map[string]string{}
			for _, session := range sessions {
				titles[session.ID] = session.Title
			}
			picker := &conversationPicker{rows: rows, titles: titles}
			if len(args) == 1 {
				picker.query = args[0]
				for _, row := range rows {
					if strings.EqualFold(titles[row.SessionID], picker.query) {
						picker.chosen = row.SessionID
						break
					}
				}
			}
			if picker.chosen == "" {
				_, err := tea.NewProgram(picker, tea.WithContext(ctx), tea.WithOutput(out)).Run()
				if err != nil {
					return nil, nil, err
				}
				if picker.chosen == "" {
					return nil, nil, nil
				}
			}
			id = picker.chosen
		}
	}
	session, err := c.GetSession(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	tr, err := c.Transcript(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	raw, _ := tr["entries"].([]any)
	var entries []map[string]any
	for _, v := range raw {
		if entry, ok := v.(map[string]any); ok {
			entries = append(entries, entry)
		}
	}
	return session, entries, nil
}

type conversationPicker struct {
	rows     []*core.Task
	titles   map[string]string
	query    string
	selected int
	chosen   string
}

func (p *conversationPicker) filtered() []*core.Task {
	if p.query == "" {
		return p.rows
	}
	var rows []*core.Task
	for _, row := range p.rows {
		if strings.Contains(strings.ToLower(p.titles[row.SessionID]+" "+row.Input+" "+row.SessionID), strings.ToLower(p.query)) {
			rows = append(rows, row)
		}
	}
	return rows
}
func (p *conversationPicker) Init() tea.Cmd { return nil }
func (p *conversationPicker) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok {
		switch key.String() {
		case "up":
			p.selected = max(0, p.selected-1)
		case "down":
			p.selected = max(0, min(len(p.filtered())-1, p.selected+1))
		case "enter":
			rows := p.filtered()
			if len(rows) == 0 {
				return p, nil
			}
			p.chosen = rows[p.selected].SessionID
			return p, tea.Quit
		case "esc", "ctrl+c":
			return p, tea.Quit
		case "backspace":
			r := []rune(p.query)
			if len(r) > 0 {
				p.query = string(r[:len(r)-1])
			}
			p.selected = 0
		default:
			if key.Type == tea.KeyRunes || key.Type == tea.KeySpace {
				p.query += key.String()
				p.selected = 0
			}
		}
	}
	return p, nil
}
func (p *conversationPicker) View() string {
	var b strings.Builder
	b.WriteString("Resume conversation\n\n")
	fmt.Fprintf(&b, "Search: %s\n\n", p.query)
	rows := p.filtered()
	if len(rows) == 0 {
		b.WriteString("No matching conversations\n")
	}
	start := max(0, p.selected-7)
	for i := start; i < min(start+8, len(rows)); i++ {
		prefix := "  "
		if i == p.selected {
			prefix = "❯ "
		}
		t := rows[i]
		label := p.titles[t.SessionID]
		if label == "" {
			label = t.Input
		}
		fmt.Fprintf(&b, "%s%.60s  %s\n", prefix, strings.Join(strings.Fields(label), " "), t.SessionID)
	}
	b.WriteString("\n↑/↓ select · enter resume · esc cancel\n")
	return b.String()
}
