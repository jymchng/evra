package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jymchng/onlybash/internal/core"
)

func TestConversationSelection(t *testing.T) {
	task := func(id, dir string, stamp int64) *core.Task {
		return &core.Task{SessionID: id, Metadata: map[string]string{"project_dir": dir}, CreatedAt: time.Unix(stamp, 0)}
	}
	child := task("child", "/one", 8)
	child.ParentTaskID = "parent"
	rows := conversationTasks([]*core.Task{task("a", "/one", 1), task("b", "/one", 2), child, task("c", "/two", 4), task("a", "/one", 6)}, func(dir string) bool { return dir == "/one" })
	if len(rows) != 2 || rows[0].SessionID != "a" || rows[1].SessionID != "b" {
		t.Fatalf("wrong conversations %v", rows)
	}
	p := conversationPicker{rows: rows, titles: map[string]string{"b": "Gateway fix"}}
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("gateway")})
	p.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if p.chosen != "b" {
		t.Fatalf("picked %q", p.chosen)
	}
}

func TestAgentsJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/tasks" {
			t.Errorf("unexpected request %s", r.URL.Path)
		}
		fmt.Fprint(w, `{"tasks":[{"session_id":"ses_1","task_id":"tsk_old","state":"RUNNING","metadata":{"project_dir":"/a"}},{"session_id":"ses_1","task_id":"tsk_done","state":"COMPLETED","created_at":"2026-01-05T00:00:00Z","metadata":{"project_dir":"/a"}},{"session_id":"ses_2","state":"RUNNING","metadata":{"project_dir":"/ab"}},{"session_id":"ses_3","state":"RUNNING","metadata":{"project_dir":"/a/sub"}}]}`)
	}))
	defer server.Close()
	for _, tc := range []struct {
		all  bool
		want int
	}{{false, 1}, {true, 2}} {
		args := []string{"agents", "--json", "--server", server.URL, "--cwd", "/a"}
		if tc.all {
			args = append(args, "--all")
		}
		var out, stderr bytes.Buffer
		if code := runCLI(args, &out, &stderr); code != 0 {
			t.Fatalf("agents exited %d: %s", code, stderr.String())
		}
		var rows []agentSessionRow
		if err := json.Unmarshal(out.Bytes(), &rows); err != nil || len(rows) != tc.want {
			t.Fatalf("agents returned %s (%v)", out.String(), err)
		}
	}
}
