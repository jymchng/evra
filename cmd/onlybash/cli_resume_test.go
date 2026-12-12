package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestAttachSessionSelectors(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/sessions", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"sessions":[{"session_id":"ses_aaa1","title":"Analysis alpha"},{"session_id":"ses_aaa2","title":"Analysis beta"},{"session_id":"ses_xyz","agent_id":"agt_xyz"}]}`)
	})
	mux.HandleFunc("/v1/agents", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"agents":[{"id":"agt_xyz","name":"runner"}]}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	for _, tc := range []struct {
		query, message string
		code           int
	}{
		{"ses_aaa2", "Session ses_aaa2 · Analysis beta", 0}, {"ALPHA", "Session ses_aaa1", 0}, {"ses_x", "Session ses_xyz", 0}, {"unner", "Session ses_xyz", 0}, {"aaa-no", "no session matching", 1}, {"Analysis", "2 sessions match", 1},
	} {
		code, out, errOut := run("--server", srv.URL, "attach", tc.query)
		if code != tc.code || !strings.Contains(out+errOut, tc.message) {
			t.Errorf("%s: %d %q %q", tc.query, code, out, errOut)
		}
	}
}
