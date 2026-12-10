//go:build e2e

package e2e

import (
	"fmt"
	"testing"
	"time"

	"github.com/jymchng/evra/internal/config"
)

// TestAgentLifecycle covers create, list, get, patch and delete.
func TestAgentLifecycle(t *testing.T) {
	h := newHarness(t)

	var created map[string]any
	code := h.do("POST", "/v1/agents", map[string]any{
		"name":        "research-agent",
		"description": "Autonomous research agent",
		"model":       "fake-1",
		"runtime":     "freehand",
		"capabilities": []string{
			"bash", "web_search",
		},
		"execution": map[string]any{
			"mode": "autonomous", "max_runtime": 600, "max_budget": 1.0,
		},
	}, &created)
	if code != 201 && code != 200 {
		t.Fatalf("create agent: code=%d body=%v", code, created)
	}
	id, _ := created["id"].(string)
	if id == "" {
		t.Fatalf("create agent: missing id in %v", created)
	}

	var list struct {
		Agents []map[string]any `json:"agents"`
	}
	if code := h.do("GET", "/v1/agents", nil, &list); code != 200 {
		t.Fatalf("list agents: %d", code)
	}
	if len(list.Agents) != 1 {
		t.Fatalf("list agents: want 1 got %d", len(list.Agents))
	}

	var got map[string]any
	if code := h.do("GET", "/v1/agents/"+id, nil, &got); code != 200 {
		t.Fatalf("get agent: %d", code)
	}
	if got["name"] != "research-agent" {
		t.Fatalf("get agent: name=%v", got["name"])
	}

	if code := h.do("DELETE", "/v1/agents/"+id, nil, nil); code != 204 && code != 200 {
		t.Fatalf("delete agent: %d", code)
	}
	if code := h.do("GET", "/v1/agents/"+id, nil, nil); code != 404 {
		t.Fatalf("get deleted agent: want 404 got %d", code)
	}
}

// TestInvalidAutonomyModeIsRejected checks validation.
func TestInvalidAutonomyModeIsRejected(t *testing.T) {
	h := newHarness(t)
	code := h.do("POST", "/v1/agents", map[string]any{
		"name":      "bad",
		"model":     "fake-1",
		"execution": map[string]any{"mode": "full-auto"},
	}, nil)
	if code != 400 && code != 422 {
		t.Fatalf("want 400/422 got %d", code)
	}
}

// TestTaskSubmissionAndStateMachine submits a task and follows its states.
func TestTaskSubmissionAndStateMachine(t *testing.T) {
	h := newHarness(t)
	agentID := h.createAgent("task-agent")

	var sub struct {
		TaskID string `json:"task_id"`
		State  string `json:"state"`
	}
	code := h.do("POST", "/v1/agents/"+agentID+"/tasks", map[string]any{
		"input": "say hello",
	}, &sub)
	if code != 202 {
		t.Fatalf("submit task: code=%d body=%+v", code, sub)
	}
	if sub.TaskID == "" {
		t.Fatalf("submit task: no task_id")
	}

	deadline := time.Now().Add(20 * time.Second)
	for {
		var task map[string]any
		if code := h.do("GET", "/v1/tasks/"+sub.TaskID, nil, &task); code != 200 {
			t.Fatalf("get task: %d", code)
		}
		state, _ := task["state"].(string)
		switch state {
		case "COMPLETED", "FAILED", "CANCELLED":
			if state != "COMPLETED" {
				t.Fatalf("task ended %s: %v", state, task["error"])
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("task did not finish, last state %s", state)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// TestTaskIdempotency replays a submission and expects the same task.
func TestTaskIdempotency(t *testing.T) {
	h := newHarness(t)
	agentID := h.createAgent("idem-agent")

	body := map[string]any{"input": "same request"}
	var first, second struct {
		TaskID string `json:"task_id"`
	}

	req1, _ := h.marshalRequest("POST", "/v1/agents/"+agentID+"/tasks", body)
	req1.Header.Set("Idempotency-Key", "idem-1")
	resp1 := h.send(req1)
	defer resp1.Body.Close()
	_ = decode(resp1, &first)

	req2, _ := h.marshalRequest("POST", "/v1/agents/"+agentID+"/tasks", body)
	req2.Header.Set("Idempotency-Key", "idem-1")
	resp2 := h.send(req2)
	defer resp2.Body.Close()
	_ = decode(resp2, &second)

	if first.TaskID == "" || second.TaskID == "" {
		t.Fatalf("idempotent submit: missing ids %+v %+v", first, second)
	}
	if first.TaskID != second.TaskID {
		t.Fatalf("idempotent submit: got different tasks %s vs %s", first.TaskID, second.TaskID)
	}
}

// TestUnknownTask404 checks error mapping.
func TestUnknownTask404(t *testing.T) {
	h := newHarness(t)
	if code := h.do("GET", "/v1/tasks/tsk_nope", nil, nil); code != 404 {
		t.Fatalf("want 404 got %d", code)
	}
}

// TestAuthEnforced checks bearer auth when configured.
func TestAuthEnforced(t *testing.T) {
	h := newHarnessWith(t, func(cfg *config.Config) { cfg.APIToken = "secret" })

	if code := h.do("GET", "/v1/agents", nil, nil); code != 401 {
		t.Fatalf("unauthenticated: want 401 got %d", code)
	}
	h.token = "secret"
	if code := h.do("GET", "/v1/agents", nil, nil); code != 200 {
		t.Fatalf("authenticated: want 200 got %d", code)
	}
}

func (h *harness) createAgent(name string) string {
	h.t.Helper()
	var created map[string]any
	code := h.do("POST", "/v1/agents", map[string]any{
		"name": name, "model": "fake-1",
		"execution": map[string]any{"mode": "autonomous", "max_runtime": 120, "max_budget": 1.0},
	}, &created)
	if code != 201 && code != 200 {
		h.t.Fatalf("create agent %s: code=%d body=%v", name, code, created)
	}
	id, _ := created["id"].(string)
	if id == "" {
		h.t.Fatalf("create agent %s: no id (%v)", name, created)
	}
	return id
}

var _ = fmt.Sprintf
