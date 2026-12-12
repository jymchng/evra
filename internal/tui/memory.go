package tui

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jymchng/onlybash/internal/config"
	"github.com/jymchng/onlybash/internal/memory"
)

type memorySheet struct {
	files    []memory.File
	notes    *memory.Notes
	selected int
	problem  string
}

func (m *model) openMemory() {
	if m.opts.RemoteServer {
		m.history = append(m.history, m.styles.dim.Render("  /memory is available with the per-user daemon.")+"\n\n")
		return
	}
	dir := projectDir(m.opts)
	files, notes, err := config.ProjectMemory(dir)
	base, _ := filepath.EvalSymlinks(dir)
	p := &memorySheet{notes: notes}
	if err != nil {
		p.problem = err.Error()
	}
	for _, f := range files {
		info, err := os.Stat(f.Path())
		if err == nil && info.Mode().IsRegular() {
			p.files = append(p.files, f)
		} else if errors.Is(err, fs.ErrNotExist) && f.Name == "ONLYBASH.md" &&
			(f.Scope == "User" || f.Root == base) {
			p.files = append(p.files, f)
		}
	}
	if notes != nil {
		p.files = append(p.files, notes.File())
	}
	m.memoryPanel = p
}

func (m *model) handleMemoryKey(msg tea.KeyMsg) tea.Cmd {
	p := m.memoryPanel
	switch msg.String() {
	case "esc", "ctrl+c":
		m.memoryPanel = nil
	case "up", "k":
		p.selected = max(0, p.selected-1)
	case "down", "j":
		p.selected = min(len(p.files), p.selected+1)
	case "enter":
		if p.selected == 0 {
			if err := config.SetProjectAutoMemory(projectDir(m.opts), p.notes == nil); err != nil {
				p.problem = err.Error()
				return nil
			}
			enabled := p.notes == nil
			m.openMemory()
			if (m.memoryPanel.notes != nil) != enabled && m.memoryPanel.problem == "" {
				m.memoryPanel.problem = "Auto memory is controlled by a higher-priority setting."
			}
			return nil
		}
		f := p.files[p.selected-1]
		cmd, err := editMemoryFile(f, p.notes)
		if err != nil {
			p.problem = err.Error()
			return nil
		}
		return cmd
	}
	return nil
}

func editMemoryFile(file memory.File, notes *memory.Notes) (tea.Cmd, error) {
	editor := strings.Fields(os.Getenv("VISUAL"))
	if len(editor) == 0 {
		editor = strings.Fields(os.Getenv("EDITOR"))
	}
	if len(editor) == 0 {
		editor = []string{"vi"}
		if runtime.GOOS == "windows" {
			editor[0] = "notepad"
		}
	}
	executable, err := exec.LookPath(editor[0])
	if err != nil {
		return nil, fmt.Errorf("open memory editor: %w", err)
	}
	path := file.Path()
	if notes == nil || file != notes.File() {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, err
		}
		return tea.ExecProcess(exec.Command(executable, append(editor[1:], path)...), func(err error) tea.Msg {
			return memoryEditorMsg{err}
		}), nil
	}

	// Lock only at save time. The editor can stay open while runs use memory.
	before, truncated, err := notes.Read()
	if err != nil {
		return nil, err
	}
	if truncated {
		return nil, fmt.Errorf("edit %s directly to trim it to %d bytes", path, memory.MaxNotesBytes)
	}
	temp, err := os.CreateTemp("", "onlybash-memory-*.md")
	if err != nil {
		return nil, err
	}
	_, writeErr := temp.WriteString(before)
	if err := errors.Join(writeErr, temp.Close()); err != nil {
		_ = os.Remove(temp.Name())
		return nil, err
	}
	path = temp.Name()
	return tea.ExecProcess(exec.Command(executable, append(editor[1:], path)...), func(err error) tea.Msg {
		if err == nil {
			draft := memory.File{Root: filepath.Dir(path), Name: filepath.Base(path)}
			text, truncated, readErr := draft.Read()
			err = readErr
			if err == nil && truncated {
				err = fmt.Errorf("auto memory is limited to %d bytes", memory.MaxNotesBytes)
			}
			if err == nil && text != before {
				_, err = notes.Save(context.Background(), memory.Version(before), text)
			}
		}
		if err != nil {
			return memoryEditorMsg{fmt.Errorf("%w (draft kept at %s)", err, path)}
		}
		_ = os.Remove(path)
		return memoryEditorMsg{}
	}), nil
}

type memoryEditorMsg struct{ err error }

func (m model) renderMemorySheet(width int) string {
	p, st := m.memoryPanel, m.styles
	var b strings.Builder
	b.WriteString(st.dim.Render(strings.Repeat("▔", max(1, width))) + "\n  " + st.bold.Render("Memory") + "\n\n")
	state := "off"
	if p.notes != nil {
		state = "on"
	}
	row := func(i int, line string) {
		cursor := "  "
		if p.selected == i {
			cursor = st.accent.Render("❯ ")
		}
		fmt.Fprintf(&b, "  %s%s\n", cursor, truncate(line, max(1, width-4)))
	}
	row(0, "Auto-memory  "+state)
	visible := min(6, max(1, (m.height-10)/2))
	start := max(0, p.selected-visible)
	for i := start; i < min(len(p.files), start+visible); i++ {
		f := p.files[i]
		row(i+1, f.Scope+" · "+stripANSI(filepath.Base(f.Name)))
		b.WriteString("    " + st.dim.Render(truncate(stripANSI(f.Path()), max(1, width-4))) + "\n")
	}
	if p.problem != "" {
		b.WriteString("  " + st.yellow.Render(truncate(stripANSI(p.problem), max(1, width-2))) + "\n")
	}
	b.WriteString("\n  " + st.dim.Render("↑/↓ navigate · enter edit or toggle · esc close") + "\n")
	return b.String()
}
