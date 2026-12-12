package tui

import (
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// effortLevels are the --effort levels, lowest first, with what each is for.
var effortLevels = []struct{ name, about string }{
	{"low", "quick answers and simple edits; fewest tokens"},
	{"medium", "most everyday tasks"},
	{"high", "careful work on harder problems"},
	{"xhigh", "long, difficult coding and agent work"},
	{"max", "the hardest problems, when cost matters least"},
}

// effortCommand runs /effort [level]: it sets the reasoning effort of the
// next turns (as --effort does), or says the current one.
func (m *model) effortCommand(args string) {
	level := strings.ToLower(strings.TrimSpace(args))
	command := strings.TrimSpace("/effort " + args)
	var names []string
	for _, l := range effortLevels {
		names = append(names, l.name)
		if l.name == level {
			m.opts.Effort = level
			m.sessionReply(command, fmt.Sprintf("Set effort level to %s for this session: %s", level, l.about), false)
			return
		}
	}
	switch level {
	case "":
		current := m.opts.Effort
		if current == "" {
			current = "the provider's default"
		}
		m.sessionReply(command, fmt.Sprintf("Effort level: %s. Usage: /effort %s", current, strings.Join(names, "|")), false)
	case "auto", "default", "reset":
		m.opts.Effort = ""
		m.sessionReply(command, "Effort level reset to the provider's default.", false)
	default:
		m.sessionReply(command, fmt.Sprintf("Unknown effort level %q. Use one of: %s", level, strings.Join(names, ", ")), true)
	}
}

// addDirCommand runs /add-dir <path>: the file tools may use the folder
// from the next turn on (as --add-dir does).
func (m *model) addDirCommand(args string) {
	command := strings.TrimSpace("/add-dir " + args)
	dir := strings.TrimSpace(args)
	if dir == "" {
		m.sessionReply(command, "Usage: /add-dir <path>", true)
		return
	}
	if rest, ok := strings.CutPrefix(dir, "~/"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			dir = filepath.Join(home, rest)
		}
	}
	abs, err := filepath.Abs(dir)
	if err == nil {
		if fi, serr := os.Stat(abs); serr != nil || !fi.IsDir() {
			err = fmt.Errorf("%s is not a folder", dir)
		}
	}
	if err != nil {
		m.sessionReply(command, err.Error(), true)
		return
	}
	for _, d := range m.opts.AddDirs {
		if d == abs {
			m.sessionReply(command, abs+" is already a working directory.", false)
			return
		}
	}
	m.opts.AddDirs = append(m.opts.AddDirs, abs)
	m.sessionReply(command, "Added "+abs+" as a working directory for this session.", false)
}

// copyCommand runs /copy [n]: the nth latest answer goes to the clipboard,
// through the system's clipboard tool when there is one and the terminal's
// OSC 52 sequence (which also works over SSH).
func (m *model) copyCommand(args string) tea.Cmd {
	command := strings.TrimSpace("/copy " + args)
	n := 1
	if a := strings.TrimSpace(args); a != "" {
		v, err := strconv.Atoi(a)
		if err != nil || v < 1 {
			m.sessionReply(command, "Usage: /copy [n] — n counts back from the latest response", true)
			return nil
		}
		n = v
	}
	if n > len(m.answers) {
		if len(m.answers) == 0 {
			m.sessionReply(command, "No response to copy yet.", true)
		} else {
			noun := "responses"
			if len(m.answers) == 1 {
				noun = "response"
			}
			m.sessionReply(command, fmt.Sprintf("There is no response %d: this conversation has %d %s.", n, len(m.answers), noun), true)
		}
		return nil
	}
	text := m.answers[len(m.answers)-n]
	via := copyToClipboard(text)
	m.sessionReply(command, fmt.Sprintf("Copied %d characters to the clipboard%s.", len([]rune(text)), via), false)
	return nil
}

// copyToClipboard writes text with the first system clipboard tool found,
// and always with OSC 52. It names the tool used, if any.
func copyToClipboard(text string) string {
	via := ""
	for _, tool := range [][]string{{"pbcopy"}, {"wl-copy"}, {"xclip", "-selection", "clipboard"}, {"xsel", "--clipboard", "--input"}, {"clip.exe"}} {
		if _, err := exec.LookPath(tool[0]); err != nil {
			continue
		}
		cmd := exec.Command(tool[0], tool[1:]...)
		cmd.Stdin = strings.NewReader(text)
		if cmd.Run() == nil {
			via = " (" + tool[0] + ")"
			break
		}
	}
	osc52(text)
	return via
}

// osc52 asks the terminal to set its clipboard. It writes to the
// terminal itself, so it reaches the user's machine over SSH and tmux
// passes it on when set-clipboard is on.
var osc52 = func(text string) {
	tty, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0)
	if err != nil {
		return
	}
	defer tty.Close()
	fmt.Fprintf(tty, "\x1b]52;c;%s\a", base64.StdEncoding.EncodeToString([]byte(text)))
}
