package tui

// The /model picker: every provider from the server's catalog (settings-
// driven; see internal/config/defaults/providers.json) with its models
// listed underneath. Choosing one switches this session's agent to that
// provider and model.

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/jymchng/onlybash/internal/client"
	"github.com/jymchng/onlybash/internal/config"
)

// modelPicker is the /model sheet.
type modelPicker struct {
	catalog *client.ModelCatalog
	err     error
	loading bool
	sel     int
	filter  string
	status  string // last action's result, e.g. an error
}

// pickerRow is one line: a provider header (model == "") or a model.
type pickerRow struct {
	provider *client.ProviderModels
	model    string
}

type modelCatalogMsg struct {
	catalog *client.ModelCatalog
	err     error
}

type modelSetMsg struct {
	provider, model string
	saveErr         error
	err             error
}

// openModelPicker starts /model.
func (m *model) openModelPicker() tea.Cmd {
	m.picker = &modelPicker{loading: true}
	m.panelFocus = false
	c := m.opts.Client
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		cat, err := c.ListModels(ctx)
		return modelCatalogMsg{catalog: cat, err: err}
	}
}

// pickerRows flattens the catalog under the current filter. Configured
// providers come first; the active one leads.
func (m model) pickerRows() []pickerRow {
	if m.picker == nil || m.picker.catalog == nil {
		return nil
	}
	f := strings.ToLower(strings.TrimSpace(m.picker.filter))
	var ready, other []pickerRow
	provs := m.picker.catalog.Providers
	order := make([]int, 0, len(provs))
	for i := range provs {
		if provs[i].Active {
			order = append([]int{i}, order...)
		} else {
			order = append(order, i)
		}
	}
	for _, i := range order {
		p := &provs[i]
		provMatch := f == "" || strings.Contains(strings.ToLower(p.Name+" "+p.Title), f)
		var rows []pickerRow
		// Providers that are not ready stay collapsed to their header unless
		// the filter is looking for them.
		if p.Configured || f != "" {
			for _, id := range p.Models {
				if provMatch || strings.Contains(strings.ToLower(id), f) {
					rows = append(rows, pickerRow{provider: p, model: id})
				}
			}
		}
		if len(rows) == 0 && !provMatch {
			continue
		}
		block := append([]pickerRow{{provider: p}}, rows...)
		if p.Configured {
			ready = append(ready, block...)
		} else {
			other = append(other, block...)
		}
	}
	return append(ready, other...)
}

// selectableRows are the model rows (headers are not selectable).
func (m model) selectableRows() []pickerRow {
	var out []pickerRow
	for _, r := range m.pickerRows() {
		if r.model != "" {
			out = append(out, r)
		}
	}
	return out
}

// handlePickerKey drives the picker: type to filter, ↑/↓ to move, enter to
// choose, esc to clear the filter or close.
func (m *model) handlePickerKey(msg tea.KeyMsg) tea.Cmd {
	p := m.picker
	rows := m.selectableRows()
	switch msg.Type {
	case tea.KeyEsc:
		if p.filter != "" {
			p.filter, p.sel = "", 0
			return nil
		}
		m.picker = nil
		return nil
	case tea.KeyUp:
		if p.sel > 0 {
			p.sel--
		}
		return nil
	case tea.KeyDown:
		if p.sel < len(rows)-1 {
			p.sel++
		}
		return nil
	case tea.KeyPgUp:
		p.sel = max(0, p.sel-10)
		return nil
	case tea.KeyPgDown:
		p.sel = min(max(0, len(rows)-1), p.sel+10)
		return nil
	case tea.KeyBackspace:
		if r := []rune(p.filter); len(r) > 0 {
			p.filter, p.sel = string(r[:len(r)-1]), 0
		}
		return nil
	case tea.KeySpace:
		p.filter += " "
		p.sel = 0
		return nil
	case tea.KeyRunes:
		p.filter += string(msg.Runes)
		p.sel = 0
		return nil
	case tea.KeyEnter:
		if p.sel >= len(rows) {
			return nil
		}
		r := rows[p.sel]
		if !r.provider.Configured {
			p.status = providerHint(r.provider)
			return nil
		}
		return m.setModel(r.provider.Name, r.model)
	}
	return nil
}

// providerHint says what an unconfigured provider needs.
func providerHint(p *client.ProviderModels) string {
	switch {
	case p.Local:
		return fmt.Sprintf("%s is not answering; start it, then reopen /model", p.Title)
	case p.Auth == "chatgpt-oauth":
		return "Sign in first: onlybash auth login " + p.Name
	case len(p.KeyEnv) > 0:
		return fmt.Sprintf("%s needs a key: export %s, or run onlybash auth login %s", p.Title, p.KeyEnv[0], p.Name)
	case p.Error != "":
		return p.Error
	}
	return fmt.Sprintf("Configure %s in ~/.onlybash/settings.json (providers.%s)", p.Title, p.Name)
}

// setModel switches this session's agent.
func (m *model) setModel(provider, modelID string) tea.Cmd {
	c, agentID := m.opts.Client, m.opts.AgentID
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, err := c.UpdateAgent(ctx, agentID, client.AgentUpdate{Model: &modelID, Provider: &provider})
		result := modelSetMsg{provider: provider, model: modelID, err: err}
		if err == nil {
			result.saveErr = config.SetModelSelection(provider, modelID)
		}
		return result
	}
}

// renderModelPicker draws the sheet in place of the prompt box.
func (m model) renderModelPicker(width, height int) string {
	st := m.styles
	if width <= 0 {
		width = 80
	}
	p := m.picker
	var b strings.Builder
	b.WriteString(st.dim.Render(strings.Repeat("▔", width)) + "\n")
	b.WriteString("  " + st.bold.Render("Select model") + "  " +
		st.dim.Render("current: "+firstNonEmptyStr(m.provider, "?")+" · "+m.opts.Model) + "\n")
	filter := p.filter
	if filter == "" {
		filter = st.dim.Render("type to filter providers and models")
	}
	b.WriteString("  " + st.accent.Render("⌕ ") + filter + "\n")

	switch {
	case p.loading:
		b.WriteString("  " + st.dim.Render("Loading models from every provider…") + "\n")
	case p.err != nil:
		b.WriteString("  " + st.red.Render("Could not load models: "+p.err.Error()) + "\n")
	default:
		rows := m.pickerRows()
		sel := m.selectableRows()
		var selRow pickerRow
		if p.sel < len(sel) {
			selRow = sel[p.sel]
		}
		// Window the list around the selection.
		maxRows := min(18, max(6, height-14))
		selIdx := 0
		for i, r := range rows {
			if r.model != "" && r.provider == selRow.provider && r.model == selRow.model {
				selIdx = i
			}
		}
		start := 0
		if selIdx >= maxRows {
			start = selIdx - maxRows + 1
		}
		end := min(len(rows), start+maxRows)
		if start > 0 {
			b.WriteString("  " + st.dim.Render(fmt.Sprintf("↑ %d more", start)) + "\n")
		}
		for _, r := range rows[start:end] {
			if r.model == "" {
				b.WriteString(m.pickerHeader(r.provider, width) + "\n")
				continue
			}
			mark := ""
			if r.provider.Name == m.provider && r.model == m.opts.Model {
				mark = st.green.Render(" ✔")
			}
			label := fitWidth(r.model, width-8)
			if r.provider == selRow.provider && r.model == selRow.model {
				b.WriteString("  " + st.accent.Render("❯ "+label) + mark + "\n")
			} else if !r.provider.Configured {
				b.WriteString("    " + st.dim.Render(label) + "\n")
			} else {
				b.WriteString("    " + label + mark + "\n")
			}
		}
		if end < len(rows) {
			b.WriteString("  " + st.dim.Render(fmt.Sprintf("↓ %d more", len(rows)-end)) + "\n")
		}
		if len(rows) == 0 {
			b.WriteString("  " + st.dim.Render("No provider or model matches") + "\n")
		}
	}
	if p.status != "" {
		b.WriteString("  " + st.yellow.Render(p.status) + "\n")
	}
	b.WriteString("  " + st.dim.Render("↑/↓ to select · enter to use · type to filter · esc to close") + "\n")
	return b.String()
}

func (m model) pickerHeader(p *client.ProviderModels, width int) string {
	st := m.styles
	state := ""
	switch {
	case p.Configured && p.Source == "live":
		state = st.green.Render("● ready") + st.dim.Render(fmt.Sprintf(" · %d models", len(p.Models)))
	case p.Configured:
		state = st.green.Render("● ready")
	default:
		state = st.dim.Render("○ " + shortHint(p))
	}
	title := st.bold.Render(p.Title)
	if p.Active {
		title += st.dim.Render(" (default)")
	}
	line := "  " + title + "  " + st.dim.Render(p.Name) + "  " + state
	if lipgloss.Width(line) > width {
		line = fitWidth(line, width)
	}
	return line
}

func shortHint(p *client.ProviderModels) string {
	switch {
	case p.Local:
		return "not running"
	case p.Auth == "chatgpt-oauth":
		return "onlybash auth login " + p.Name
	case len(p.KeyEnv) > 0:
		return "needs $" + p.KeyEnv[0]
	}
	return "not configured"
}

func firstNonEmptyStr(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}
