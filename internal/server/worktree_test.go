package server

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func gitRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q"}, {"config", "user.email", "t@example.test"}, {"config", "user.name", "t"},
		{"config", "commit.gpgsign", "false"},
	} {
		if _, err := git(context.Background(), dir, args...); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "."}, {"commit", "-q", "-m", "init"}} {
		if _, err := git(context.Background(), dir, args...); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestWorktreeRemovedWhenUnchanged(t *testing.T) {
	ctx := context.Background()
	repo := gitRepo(t)
	wt, err := addWorktree(ctx, filepath.Join(repo, "sub"), "agent-one")
	if err != nil {
		t.Fatal(err)
	}
	if wt.Dir != filepath.Join(wt.Path, "sub") || wt.Branch != "onlybash/agent-one" {
		t.Fatalf("worktree: %+v", wt)
	}
	if _, err := os.Stat(filepath.Join(wt.Dir, "a.txt")); err != nil {
		t.Fatalf("checkout missing: %v", err)
	}
	// The main checkout stays clean: the worktrees folder ignores itself.
	if st, _ := git(ctx, repo, "status", "--porcelain"); st != "" {
		t.Fatalf("main repo dirty: %q", st)
	}
	if note := wt.finish(ctx); note != "" {
		t.Fatalf("unchanged worktree kept: %s", note)
	}
	if _, err := os.Stat(wt.Path); !os.IsNotExist(err) {
		t.Fatalf("worktree not removed: %v", err)
	}
	if out, _ := git(ctx, repo, "branch", "--list", wt.Branch); out != "" {
		t.Fatalf("branch not deleted: %q", out)
	}
}

func TestWorktreeKeptWithChanges(t *testing.T) {
	ctx := context.Background()
	repo := gitRepo(t)
	wt, err := addWorktree(ctx, repo, "agent-two")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt.Path, "new.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	note := wt.finish(ctx)
	if !strings.Contains(note, wt.Path) || !strings.Contains(note, "onlybash/agent-two") || !strings.Contains(note, "1 changed file(s)") {
		t.Fatalf("note: %q", note)
	}
	if _, err := os.Stat(filepath.Join(wt.Path, "new.txt")); err != nil {
		t.Fatalf("changes lost: %v", err)
	}
}

func TestWorktreeNeedsGitRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	if _, err := addWorktree(context.Background(), t.TempDir(), "agent-x"); err == nil {
		t.Fatal("worktree outside a repository")
	}
}

func TestWorktreesAddedTogether(t *testing.T) {
	repo := gitRepo(t)
	errs := make(chan error, 4)
	for i := 0; i < 4; i++ {
		go func(i int) {
			_, err := addWorktree(context.Background(), repo, "agent-par"+string(rune('a'+i)))
			errs <- err
		}(i)
	}
	for i := 0; i < 4; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
}
