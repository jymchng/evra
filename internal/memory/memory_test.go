package memory

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestNotesCompareAndSwap(t *testing.T) {
	t.Parallel()
	n := Notes{Dir: filepath.Join(t.TempDir(), "notes")}
	version := Version("")
	type outcome struct {
		text    string
		changed bool
		err     error
	}
	results := make(chan outcome, 2)
	for _, text := range []string{"First note", "Second note"} {
		go func() {
			changed, err := n.Save(t.Context(), version, text)
			results <- outcome{text, changed, err}
		}()
	}
	var saved string
	var conflicts int
	for range 2 {
		res := <-results
		switch {
		case res.err == nil && res.changed:
			saved = res.text
		case errors.Is(res.err, ErrConflict):
			conflicts++
		default:
			t.Fatalf("unexpected save result: %+v", res)
		}
	}
	if saved == "" || conflicts != 1 {
		t.Fatalf("saved=%q conflicts=%d", saved, conflicts)
	}
	if text, truncated, err := n.Read(); err != nil || truncated || text != saved {
		t.Fatalf("read = %q, %t, %v", text, truncated, err)
	}
	if changed, err := n.Save(t.Context(), version, saved); err != nil || changed {
		t.Fatalf("replayed save = %t, %v", changed, err)
	}
	if _, err := n.Save(t.Context(), Version(saved), strings.Repeat("x", MaxNotesBytes+1)); err == nil {
		t.Fatal("oversized write accepted")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := n.Save(ctx, Version(saved), "cancelled"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled save: %v", err)
	}
}

func TestReadBoundaries(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "AGENTS.md")
	text := strings.Repeat("x", maxFileBytes-1) + "é"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	file := File{Root: dir, Name: "AGENTS.md"}
	got, truncated, err := file.Read()
	if err != nil || !truncated || !utf8.ValidString(got) || got != text[:maxFileBytes-1] {
		t.Fatalf("read bytes=%d truncated=%t err=%v", len(got), truncated, err)
	}
	outside := File{Root: t.TempDir(), Name: "link"}
	if err := os.Symlink(path, outside.Path()); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, _, err := outside.Read(); err == nil {
		t.Fatal("followed a memory file outside its root")
	}
}
