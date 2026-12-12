package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// `onlybash config init` writes the starter file once and never again;
// `config env` lists Claude Code's variables under OnlyBash's names.
func TestCLIConfigInitAndEnv(t *testing.T) {
	home := t.TempDir()
	t.Setenv("ONLYBASH_HOME", home)
	t.Chdir(t.TempDir())
	code, out, errOut := run("config", "init")
	if code != exitOK || !strings.Contains(out, "wrote "+filepath.Join(home, "settings.json")) {
		t.Fatalf("init: %d %q %q", code, out, errOut)
	}
	b, _ := os.ReadFile(filepath.Join(home, "settings.json"))
	if !strings.Contains(string(b), `"discoverModels": true`) {
		t.Fatal("template has no discoverModels example")
	}
	// A second init keeps settings.json and writes the annotated example beside it.
	before, _ := os.ReadFile(filepath.Join(home, "settings.json"))
	if code, out, errOut := run("config", "init"); code != exitOK || !strings.Contains(out, "already exists") || !strings.Contains(out, "settings.example.json") {
		t.Fatalf("second init: %d %q %q", code, out, errOut)
	}
	if after, _ := os.ReadFile(filepath.Join(home, "settings.json")); string(after) != string(before) {
		t.Fatal("second init changed settings.json")
	}
	if ex, err := os.ReadFile(filepath.Join(home, "settings.example.json")); err != nil || !strings.Contains(string(ex), "my-anthropic-local") {
		t.Fatalf("example not written: %v", err)
	}
	if code, out, _ := run("config", "providers"); code != exitOK || strings.Contains(out, "my-gateway") {
		t.Fatalf("disabled examples listed:\n%s", out)
	}
	if code, out, _ := run("config"); code != exitOK || strings.Contains(out, "Ignored") {
		t.Fatalf("config show: %s", out)
	}
	t.Setenv("BASH_MAX_TIMEOUT_MS", "9000")
	code, out, _ = run("config", "env")
	if code != exitOK || !strings.Contains(out, "ONLYBASH_MAX_RETRIES") || !strings.Contains(out, "CLAUDE_CODE_MAX_RETRIES") || !strings.Contains(out, "9000") {
		t.Fatalf("env:\n%s", out)
	}
	code, out, _ = run("config", "env", "--all")
	if code != exitOK || !strings.Contains(out, "CLAUDE_CODE_SHELL_PREFIX") || !strings.Contains(out, "ONLYBASH_SHELL_PREFIX") {
		t.Fatalf("env --all:\n%s", out)
	}
}
