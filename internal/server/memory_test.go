package server

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jymchng/onlybash/internal/core"
	"github.com/jymchng/onlybash/internal/memory"
	"github.com/jymchng/onlybash/internal/model"
)

func TestMemoryAcrossProjectSessions(t *testing.T) {
	home := t.TempDir()
	project, otherProject := t.TempDir(), t.TempDir()
	for _, dir := range []string{project, otherProject} {
		gitDir := filepath.Join(dir, ".git")
		if err := os.Mkdir(gitDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(gitDir, "HEAD"), []byte("ref: refs/heads/main\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("ONLYBASH_HOME", home)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ONLYBASH_MANAGED_SETTINGS", filepath.Join(t.TempDir(), "settings.json"))
	t.Setenv("ONLYBASH_DISABLE_AUTO_MEMORY", "")
	if err := os.WriteFile(filepath.Join(home, "ONLYBASH.md"), []byte("onlybash-user-instruction"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"ONLYBASH.md", "AGENTS.md", "CLAUDE.md"} {
		if err := os.WriteFile(filepath.Join(project, file), []byte("project-instruction-"+file), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	const note = "cross-session project note"
	args, err := json.Marshal(map[string]string{"version": memory.Version(""), "content": note})
	if err != nil {
		t.Fatal(err)
	}
	p := model.NewFake([]model.FakeTurn{
		{ToolCalls: []model.ToolCall{{ID: "mem_1", Name: "auto_memory", Arguments: string(args)}}},
		{Text: "saved"}, {Text: "recalled"}, {Text: "isolated"}, {Text: "disabled"},
	})
	srv, err := New(t.Context(), testConfig(t), Options{Provider: p, LocalProjects: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Close() })

	agent, seed := seedAgentAndTask(t, srv, "seed")
	run := func(index int, dir string, permission core.PermissionMode) *core.Task {
		t.Helper()
		task := &core.Task{
			ID: fmt.Sprintf("tsk_memory_%d", index), AgentID: agent.ID,
			State: core.TaskAccepted, Input: "Task", Execution: seed.Execution,
			Metadata: map[string]string{ProjectDirKey: dir}, CreatedAt: core.Now(), Version: 1,
		}
		task.Execution.PermissionMode = permission
		if err := srv.Store.CreateTask(t.Context(), task); err != nil {
			t.Fatal(err)
		}
		if err := srv.executor.Run(t.Context(), task.ID); err != nil {
			t.Fatal(err)
		}
		out := waitTask(t, srv, task.ID)
		if out.State != core.TaskCompleted {
			t.Fatalf("task %d: %s (%s)", index, out.State, out.Error)
		}
		return out
	}
	first := run(1, project, core.PermAuto)
	second := run(2, project, core.PermAuto)
	run(3, otherProject, core.PermAuto)
	t.Setenv("ONLYBASH_DISABLE_AUTO_MEMORY", "1")
	run(4, project, core.PermAuto)

	reqs := p.Requests()
	if len(reqs) != 5 || first.SessionID == second.SessionID {
		t.Fatalf("requests=%d first=%s second=%s", len(reqs), first.SessionID, second.SessionID)
	}
	for _, marker := range []string{"onlybash-user-instruction", "project-instruction-ONLYBASH.md", "project-instruction-AGENTS.md", "project-instruction-CLAUDE.md"} {
		if !strings.Contains(reqs[0].System, marker) {
			t.Errorf("missing %s from prompt", marker)
		}
	}
	if !strings.Contains(reqs[1].System, note) || !strings.Contains(reqs[2].System, note) {
		t.Fatal("saved notes were not loaded in the subsequent turns and sessions")
	}
	if strings.Contains(reqs[3].System, note) {
		t.Error("notes leaked to a different project")
	}
	if strings.Contains(reqs[4].System, note) {
		t.Error("disabled notes still present")
	}
	for _, tool := range reqs[4].Tools {
		if tool.Name == "auto_memory" {
			t.Error("disabled tool still registered")
		}
	}
	if !strings.Contains(reqs[4].System, "project-instruction-AGENTS.md") {
		t.Error("disabling auto memory removed instructions")
	}
}
