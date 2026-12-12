package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEffortAddDirCopyCommands(t *testing.T) {
	m := newModel(plainOpts())
	m.effortCommand("high")
	if m.opts.Effort != "high" || taskMetadata(m.opts)["effort"] != "high" {
		t.Fatalf("effort %q", m.opts.Effort)
	}
	m.effortCommand("huge")
	if m.opts.Effort != "high" || !strings.Contains(stripANSI(strings.Join(m.history, "")), `Unknown effort level "huge"`) {
		t.Fatal("bad level changed effort or said nothing")
	}
	dir := t.TempDir()
	m.addDirCommand(dir)
	m.addDirCommand(dir)
	if len(m.opts.AddDirs) != 1 || !strings.Contains(taskMetadata(m.opts)["add_dirs"], dir) {
		t.Fatalf("add dirs %v", m.opts.AddDirs)
	}
	var copied []string
	osc52 = func(s string) { copied = append(copied, s) }
	m.copyCommand("")
	if len(copied) != 0 || !strings.Contains(stripANSI(strings.Join(m.history, "")), "No response to copy yet.") {
		t.Fatal("copied with no answers")
	}
	m.answers = []string{"first", "second"}
	m.copyCommand("2")
	if len(copied) != 1 || copied[0] != "first" {
		t.Fatalf("copied %v", copied)
	}
}

func TestContextCommand(t *testing.T) {
	m := newModel(plainOpts())
	m.width = 100
	m.contextCommand()
	if !strings.Contains(stripANSI(strings.Join(m.history, "")), "nothing yet") {
		t.Fatal("empty context")
	}
	m.ctxUsed, m.ctxLimit = 50_000, 200_000
	m.contextCommand()
	out := stripANSI(strings.Join(m.history, ""))
	if strings.Count(out, "⛁") != 50+1 || !strings.Contains(out, "50.0k/200k tokens (25%)") && !strings.Contains(out, "50k/200k tokens (25%)") {
		t.Fatalf("grid:\n%s", out)
	}
}

func TestPermissionsCommand(t *testing.T) {
	home := t.TempDir()
	t.Setenv("ONLYBASH_HOME", home)
	t.Setenv("HOME", home)
	if err := os.WriteFile(filepath.Join(home, "settings.json"), []byte(`{"permissions":{"allow":["Bash(git *)"],"ask":["Write"]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	o := plainOpts()
	o.DisallowedTools = []string{"WebSearch"}
	m := newModel(o)
	m.width = 120
	m.permissionsCommand()
	out := stripANSI(strings.Join(m.history, ""))
	for _, want := range []string{"Allow (runs without asking): Bash(git *)", "Ask (always asks): Write", "Deny (refused): WebSearch"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}
