//go:build e2e

package e2e

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// TestSessionLifecycle covers create, transcript access, heartbeat and close.
func TestSessionLifecycle(t *testing.T) {
	h := newHarness(t)
	agentID := h.createAgent("session-agent")

	var sess map[string]any
	code := h.do("POST", "/v1/agents/"+agentID+"/sessions", map[string]any{}, &sess)
	if code != 201 && code != 200 {
		t.Fatalf("create session: code=%d body=%v", code, sess)
	}
	sid, _ := sess["session_id"].(string)
	if sid == "" {
		sid, _ = sess["id"].(string)
	}
	if sid == "" {
		t.Fatalf("create session: no id in %v", sess)
	}

	// Transcript is absent until written.
	if code := h.do("GET", "/v1/sessions/"+sid+"/transcript", nil, nil); code != 404 {
		t.Fatalf("empty transcript: want 404 got %d", code)
	}

	if code := h.do("PUT", "/v1/sessions/"+sid+"/transcript", map[string]any{
		"entries": []map[string]any{
			{"role": "user", "content": "hello"},
			{"role": "assistant", "content": "hi"},
		},
	}, nil); code != 200 && code != 204 {
		t.Fatalf("put transcript: %d", code)
	}

	var tr map[string]any
	if code := h.do("GET", "/v1/sessions/"+sid+"/transcript", nil, &tr); code != 200 {
		t.Fatalf("get transcript: %d", code)
	}

	if code := h.do("POST", "/v1/sessions/"+sid+"/heartbeat", nil, nil); code != 204 && code != 200 {
		t.Fatalf("heartbeat: %d", code)
	}

	if code := h.do("POST", "/v1/sessions/"+sid+"/close", nil, nil); code != 200 && code != 204 {
		t.Fatalf("close: %d", code)
	}
	// Closing twice conflicts.
	if code := h.do("POST", "/v1/sessions/"+sid+"/close", nil, nil); code != 409 {
		t.Fatalf("close twice: want 409 got %d", code)
	}
}

// TestSSEStream receives live task events.
func TestSSEStream(t *testing.T) {
	h := newHarness(t)
	agentID := h.createAgent("sse-agent")
	taskID := h.submit(agentID, "stream me")

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, "GET",
		h.http.URL+"/v1/tasks/"+taskID+"/events/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept", "text/event-stream")
	resp, err := h.client.Do(req)
	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("stream status %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("stream content type %q", ct)
	}

	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	var frames int
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "data: ") {
			frames++
			var ev map[string]any
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &ev); err != nil {
				t.Fatalf("bad frame %q: %v", line, err)
			}
			if frames >= 3 {
				return
			}
		}
	}
	if frames < 1 {
		t.Fatalf("no SSE frames received (scan err %v)", sc.Err())
	}
}

// TestCancellation stops a running task.
func TestCancellation(t *testing.T) {
	h := newHarness(t)
	agentID := h.createAgent("cancel-agent")
	taskID := h.submit(agentID, "cancel me")

	// Give the executor a moment to accept the task.
	time.Sleep(50 * time.Millisecond)

	var out map[string]any
	code := h.do("POST", "/v1/tasks/"+taskID+"/cancel", nil, &out)
	if code != 200 && code != 202 && code != 409 {
		t.Fatalf("cancel: %d %v", code, out)
	}
}

// TestListFilters checks query filtering.
func TestListFilters(t *testing.T) {
	h := newHarness(t)
	a1 := h.createAgent("alpha")
	_ = h.createAgent("beta")

	var list struct {
		Agents []map[string]any `json:"agents"`
	}
	if code := h.do("GET", "/v1/agents?name=alpha", nil, &list); code != 200 {
		t.Fatalf("filter: %d", code)
	}
	if len(list.Agents) != 1 || list.Agents[0]["id"] != a1 {
		t.Fatalf("filter: got %v", list.Agents)
	}
}

func (h *harness) submit(agentID, input string) string {
	h.t.Helper()
	var sub struct {
		TaskID string `json:"task_id"`
	}
	code := h.do("POST", "/v1/agents/"+agentID+"/tasks", map[string]any{"input": input}, &sub)
	if code != 202 {
		h.t.Fatalf("submit: code=%d body=%+v", code, sub)
	}
	if sub.TaskID == "" {
		h.t.Fatalf("submit: no task_id")
	}
	return sub.TaskID
}
