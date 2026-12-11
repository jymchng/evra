package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jymchng/onlybash/internal/client"
)

func pickerModel(t *testing.T) model {
	m := agentModel()
	m.opts.Model, m.provider = "claude-sonnet-5-5", "anthropic"
	m.picker = &modelPicker{}
	m = update(t, m, modelCatalogMsg{catalog: &client.ModelCatalog{Providers: []client.ProviderModels{
		{Name: "openrouter", Title: "OpenRouter", Configured: false, KeyEnv: []string{"OPENROUTER_API_KEY"}, Models: []string{"openrouter/auto"}},
		{Name: "anthropic", Title: "Anthropic", Active: true, Configured: true, Source: "live",
			Models: []string{"claude-opus-5-5", "claude-sonnet-5-5"}},
		{Name: "ollama", Title: "Ollama", Configured: true, Local: true, Models: []string{"qwen3:8b"}},
	}}})
	return m
}

func TestModelPickerGroupsByProvider(t *testing.T) {
	t.Parallel()
	m := pickerModel(t)
	out := m.View()
	for _, want := range []string{"Select model", "Anthropic", "claude-opus-5-5", "Ollama", "qwen3:8b", "OpenRouter", "needs $OPENROUTER_API_KEY"} {
		if want == "openrouter/auto" {
			continue
		}
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	// Ready providers first, the active one leading; the cursor starts on
	// the current model.
	if a, o := strings.Index(out, "Anthropic"), strings.Index(out, "OpenRouter"); a > o {
		t.Fatal("unconfigured provider listed before ready ones")
	}
	if strings.Contains(out, "openrouter/auto") {
		t.Fatal("an unconfigured provider's models should stay collapsed")
	}
	if !strings.Contains(out, "❯ claude-sonnet-5-5") {
		t.Fatalf("cursor not on current model:\n%s", out)
	}
}

func TestModelPickerFilterAndChoose(t *testing.T) {
	t.Parallel()
	m := pickerModel(t)
	m = update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("qwen")})
	rows := m.selectableRows()
	if len(rows) != 1 || rows[0].model != "qwen3:8b" {
		t.Fatalf("filter rows = %+v", rows)
	}
	mm, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = mm.(model)
	if cmd == nil {
		t.Fatal("enter on a ready model did not switch")
	}
	m = update(t, m, modelSetMsg{provider: "ollama", model: "qwen3:8b"})
	if m.picker != nil || m.opts.Model != "qwen3:8b" || m.provider != "ollama" {
		t.Fatalf("after switch: picker=%v model=%q provider=%q", m.picker, m.opts.Model, m.provider)
	}
}

func TestModelPickerUnconfiguredExplains(t *testing.T) {
	t.Parallel()
	m := pickerModel(t)
	m = update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("openrouter")})
	m = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.picker == nil || !strings.Contains(m.picker.status, "OPENROUTER_API_KEY") {
		t.Fatalf("status = %+v", m.picker)
	}
	m = update(t, m, tea.KeyMsg{Type: tea.KeyEsc}) // clears filter
	m = update(t, m, tea.KeyMsg{Type: tea.KeyEsc}) // closes
	if m.picker != nil {
		t.Fatal("esc did not close the picker")
	}
}
