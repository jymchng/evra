package tui

import "strings"

// containsNewline reports whether s holds a line break.
func containsNewline(s string) bool {
	return strings.ContainsAny(s, "\n\r")
}

// splitLines breaks a pasted block into lines, dropping carriage returns and a
// single trailing newline so a paste ending in Enter does not submit an empty
// last line.
func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.TrimSuffix(s, "\n")
	return strings.Split(s, "\n")
}

// composedInput returns the full prompt: the completed pasted lines followed by
// the text currently in the input field.
func (m model) composedInput() string {
	var parts []string
	for _, line := range m.pasteHead {
		if strings.TrimSpace(line) != "" {
			parts = append(parts, line)
		}
	}
	if tail := strings.TrimSpace(m.input.Value()); tail != "" {
		parts = append(parts, tail)
	}
	return strings.Join(parts, "\n")
}

// inputLines returns the visible input rows for the frame: the stacked paste
// lines plus the live input line.
func (m model) inputLines() []string {
	lines := append([]string{}, m.pasteHead...)
	lines = append(lines, m.input.Value())
	return lines
}
