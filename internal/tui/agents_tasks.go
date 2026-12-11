package tui

// The /tasks sheet: running, recently completed and earlier agents.

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/jymchng/onlybash/internal/core"
)

// /tasks dialog

// tasksDialog is the background-task sheet opened by /tasks.
type tasksDialog struct {
	sel      int
	expanded bool
}

// tasksItem is a selectable row of the dialog: an entry or the "Earlier"
// header (entry == -1).
type tasksItem struct {
	entry int
	group string
}

// tasksItems groups agents like the reference: Running, Completed (the last
// 30s) and a collapsible "Earlier in this session".
func (m model) tasksItems() (running, recent, earlier []tasksItem) {
	now := time.Now()
	for i, e := range m.subagents {
		switch {
		case e.live():
			running = append(running, tasksItem{entry: i, group: "running"})
		case !e.Finished.IsZero() && now.Sub(e.Finished) < recentWindow:
			recent = append(recent, tasksItem{entry: i, group: "recent"})
		default:
			earlier = append(earlier, tasksItem{entry: i, group: "earlier"})
		}
	}
	return running, recent, earlier
}

// tasksSelectable flattens the dialog's selectable rows in display order.
func (m model) tasksSelectable() []tasksItem {
	running, recent, earlier := m.tasksItems()
	items := append(append([]tasksItem{}, running...), recent...)
	if len(earlier) > 0 {
		items = append(items, tasksItem{entry: -1, group: "earlier-header"})
		if m.tasks != nil && m.tasks.expanded {
			items = append(items, earlier...)
		}
	}
	return items
}

// handleTasksKey drives the /tasks dialog.
func (m *model) handleTasksKey(key string) tea.Cmd {
	items := m.tasksSelectable()
	switch key {
	case "esc", "q":
		m.tasks = nil
	case "up":
		if m.tasks.sel > 0 {
			m.tasks.sel--
		}
	case "down":
		if m.tasks.sel < len(items)-1 {
			m.tasks.sel++
		}
	case "enter":
		if m.tasks.sel >= len(items) {
			return nil
		}
		it := items[m.tasks.sel]
		if it.entry == -1 {
			m.tasks.expanded = !m.tasks.expanded
			return nil
		}
		e := m.subagents[it.entry]
		m.tasks = nil
		return m.viewAgent(e)
	case "x":
		if m.tasks.sel < len(items) && items[m.tasks.sel].entry >= 0 {
			if e := m.subagents[items[m.tasks.sel].entry]; e.live() {
				return m.stopAgent(e)
			}
		}
	}
	return nil
}

// renderTasksDialog renders the /tasks sheet in place of the prompt box.
func (m model) renderTasksDialog(width int) string {
	st := m.styles
	if width <= 0 {
		width = 80
	}
	now := time.Now()
	running, recent, earlier := m.tasksItems()
	items := m.tasksSelectable()
	sel := 0
	if m.tasks != nil {
		sel = m.tasks.sel
	}
	isSel := func(it tasksItem) bool {
		return sel < len(items) && items[sel] == it
	}
	labelW := width / 2
	if labelW > 52 {
		labelW = 52
	}
	row := func(it tasksItem, indent int) string {
		e := m.subagents[it.entry]
		glyph := ""
		meta := e.displayName()
		switch {
		case e.live():
			glyph = "◯ "
			meta += " · running · " + shortDuration(e.elapsed(now))
			if e.Tokens > 0 {
				meta += " · ↓ " + humanTokens(e.Tokens) + " tokens"
			}
		case it.group == "recent" && e.State == core.TaskFailed:
			glyph = st.red.Render("✗") + " "
			meta = "failed · " + meta
		case it.group == "recent" && e.State == core.TaskCancelled:
			glyph = st.yellow.Render("■") + " "
			meta = "stopped · " + meta
		case it.group == "recent":
			glyph = st.green.Render("✔") + " "
			meta = "done · " + meta
		default:
			meta += " · started " + agoString(now.Sub(e.Created)) + " ago"
			if !e.Finished.IsZero() {
				meta += " · last active " + agoString(now.Sub(e.Finished)) + " ago"
			}
		}
		pad := strings.Repeat(" ", 2*e.Depth)
		label := fitWidth(pad+e.Brief, labelW)
		label += strings.Repeat(" ", max(1, labelW-lipgloss.Width(label))+2)
		prefix := strings.Repeat(" ", indent)
		if isSel(it) {
			return prefix[:max(0, indent-2)] + st.accent.Render("❯ ") + glyph + st.accent.Render(label) + st.dim.Render(meta)
		}
		return prefix + glyph + label + st.dim.Render(meta)
	}

	var b strings.Builder
	b.WriteString(st.dim.Render(strings.Repeat("▔", width)) + "\n")
	b.WriteString("  " + st.bold.Render("Background") + "\n")
	if len(running) == 0 {
		b.WriteString("  " + st.dim.Render("No tasks currently running") + "\n")
	} else {
		b.WriteString("    " + st.bold.Render("Running") + "\n")
		for _, it := range running {
			b.WriteString(row(it, 4) + "\n")
		}
	}
	if len(recent) > 0 {
		b.WriteString("    " + st.bold.Render("Completed") + "\n")
		for _, it := range recent {
			b.WriteString(row(it, 4) + "\n")
		}
	}
	hint := "↑/↓ to navigate · enter to view · esc to close"
	if len(earlier) > 0 {
		header := tasksItem{entry: -1, group: "earlier-header"}
		text := fmt.Sprintf("Earlier in this session (%d)", len(earlier))
		if isSel(header) {
			b.WriteString("  " + st.accent.Render("❯ ") + st.bold.Render(text) + "\n")
			if !m.tasks.expanded {
				hint = "enter to show · esc to close"
			} else {
				hint = "enter to hide · esc to close"
			}
		} else {
			b.WriteString("    " + st.bold.Render(text) + "\n")
		}
		if m.tasks != nil && m.tasks.expanded {
			for _, it := range earlier {
				b.WriteString(row(it, 4) + "\n")
			}
		}
	}
	if len(m.subagents) == 0 {
		hint = "esc to close"
	} else if sel < len(items) && items[sel].entry >= 0 && m.subagents[items[sel].entry].live() {
		hint = "↑/↓ to navigate · enter to view · x to stop · esc to close"
	}
	b.WriteString("  " + st.dim.Render(hint) + "\n")
	return b.String()
}

// agoString renders a coarse age: 12s, 3m, 2h.
func agoString(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	default:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
}
