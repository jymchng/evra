package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// slashCommand is one entry in the command menu. It mirrors the two-column
// layout of the reference: name on the left, dim description on the right.
type slashCommand struct {
	Name        string
	Description string
	// Skill marks a skill's command (sent to the model as the turn).
	Skill bool
	// Hint is a skill's argument hint; selecting it fills the prompt.
	Hint string
}

// slashCommands is the command surface exposed by the client. Commands are
// real operations against the Agent API; none are decorative.
var slashCommands = []slashCommand{
	{Name: "/help", Description: "Show Keyboard Shortcuts and Usage"},
	{Name: "/model", Description: "Choose a Provider and Model"},
	{Name: "/compact", Description: "Summarise the Conversation to Free Context"},
	{Name: "/goal", Description: "Set a Goal OnlyBash Checks Before Stopping"},
	{Name: "/status", Description: "Show Version, Session, Model and Connections"},
	{Name: "/usage", Description: "Show Context and Session Usage"},
	{Name: "/config", Description: "Show the Effective Settings"},
	{Name: "/autocompact", Description: "Set How Full the Context Gets Before Auto-Summarizing"},
	{Name: "/mcp", Description: "Manage MCP Servers"},
	{Name: "/memory", Description: "View and Edit Project and User Memory"},
	{Name: "/skills", Description: "List Available Skills"},
	{Name: "/clear", Description: "Clear the Visible Transcript"},
	{Name: "/rename", Description: "Rename the Current Conversation"},
	{Name: "/export", Description: "Save the Conversation to a Text File"},
	{Name: "/background", Description: "Send This Session to the Background and Free the Terminal"},
	{Name: "/effort", Description: "Set the Model's Effort Level"},
	{Name: "/context", Description: "Show How Much of the Context Is in Use"},
	{Name: "/btw", Description: "Ask a Side Question Without Adding It to the Conversation"},
	{Name: "/recap", Description: "Recap Where This Conversation Stands"},
	{Name: "/plan", Description: "Turn On Plan Mode or View the Plan"},
	{Name: "/tasks", Description: "List This Session's Background Shells and Subagents"},
	{Name: "/reload-skills", Description: "Pick Up Skills Added or Changed on Disk"},
	{Name: "/doctor", Description: "Check the Installation and Settings"},
	{Name: "/color", Description: "Set the Prompt Bar Colour for This Session"},
	{Name: "/keybindings", Description: "Create or Reload Your Keybindings File"},
	{Name: "/statusline", Description: "Set a Command Whose Output Shows Under the Footer"},
	{Name: "/theme", Description: "Change the Colour Theme"},
	{Name: "/rewind", Description: "Rewind the Conversation to Before an Earlier Prompt"},
	{Name: "/resume", Description: "Resume Another Conversation From This Project"},
	{Name: "/branch", Description: "Branch the Conversation Into a New Session and Continue There"},
	{Name: "/diff", Description: "Show the Uncommitted Changes"},
	{Name: "/init", Description: "Write an AGENTS.md That Describes This Project"},
	{Name: "/permissions", Description: "Show the Permission Rules in Effect"},
	{Name: "/add-dir", Description: "Add a Working Directory"},
	{Name: "/copy", Description: "Copy the Last Response to the Clipboard (/copy 2 for the One Before)"},
	{Name: "/exit", Description: "Exit OnlyBash"},
	{Name: "/quit", Description: "Exit OnlyBash"},
}

// slashMenu renders the filtered command list above the input rule, matching
// the captured reference: the selected row carries the ❯ cursor, others are
// indented, and the description sits in a second column.
func slashMenu(filter string, selected int, width int, st styles, extra ...slashCommand) string {
	matches := filterSlash(filter, extra...)
	if len(matches) == 0 {
		return ""
	}
	// Cap the visible rows; the list scrolls with selection.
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

	// Column alignment: names padded to the longest visible name, capped.
	nameWidth := 0
	for _, c := range rows {
		if w := lipgloss.Width(c.Name); w > nameWidth {
			nameWidth = w
		}
	}
	if nameWidth > 24 {
		nameWidth = 24
	}
	if width > 0 && nameWidth+4 > width {
		nameWidth = width - 4
	}

	var b strings.Builder
	for i, c := range rows {
		idx := start + i
		cursor := "  "
		if idx == selected {
			cursor = st.accent.Render("❯ ")
		}
		name := c.Name
		if pad := nameWidth - lipgloss.Width(name); pad > 0 {
			name += strings.Repeat(" ", pad)
		}
		desc := truncate(c.Description, width-nameWidth-8)
		line := fmt.Sprintf("%s%s  %s", cursor, name, desc)
		if idx == selected {
			b.WriteString(line)
		} else {
			b.WriteString(st.dim.Render(line))
		}
		b.WriteString("\n")
	}
	return b.String()
}

// filterSlash returns commands whose name contains the filter (case
// insensitive). An empty filter returns everything.
func filterSlash(filter string, extra ...slashCommand) []slashCommand {
	all := slashCommands
	if len(extra) > 0 {
		all = append(append([]slashCommand{}, slashCommands...), extra...)
	}
	f := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(filter, "/")))
	if f == "" {
		return all
	}
	var out []slashCommand
	for _, c := range all {
		if strings.Contains(strings.ToLower(c.Name), f) {
			out = append(out, c)
		}
	}
	return out
}

// selectedSlash returns the command under the menu cursor, or ok=false when
// nothing matches.
func selectedSlash(filter string, selected int, extra ...slashCommand) (slashCommand, bool) {
	matches := filterSlash(filter, extra...)
	if selected < 0 || selected >= len(matches) {
		return slashCommand{}, false
	}
	return matches[selected], true
}

// parseSlashLine splits typed input such as "/compact focus on the API" into
// a known command and its arguments. ok is false for anything else, so a
// prompt that merely starts with "/" still goes to the model.
func parseSlashLine(text string, extra ...slashCommand) (name, args string, ok bool) {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "/") {
		return "", "", false
	}
	name, args, _ = strings.Cut(text, " ")
	for _, c := range append(append([]slashCommand{}, slashCommands...), extra...) {
		if c.Name == name {
			return name, strings.TrimSpace(args), true
		}
	}
	return "", "", false
}

// slashLine is parseSlashLine with the session's skills, or never a command
// under --disable-slash-commands (the text goes to the model as typed).
func (m *model) slashLine(text string) (name, args string, ok bool) {
	if m.opts.DisableSlashCommands {
		return "", "", false
	}
	return parseSlashLine(text, m.skillCmds...)
}
