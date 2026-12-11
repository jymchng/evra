package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jymchng/onlybash/internal/core"
	"github.com/jymchng/onlybash/internal/model"
)

func askCall() model.ToolCall {
	args, _ := json.Marshal(map[string]any{"questions": []map[string]any{{
		"question": "Which library?", "header": "Library", "multiSelect": false,
		"options": []map[string]string{{"label": "React", "description": "r"}, {"label": "Vue", "description": "v"}},
	}}})
	return model.ToolCall{ID: "call_ask", Name: "ask_user_question", Arguments: string(args)}
}

func TestAskUserQuestionRoundTrip(t *testing.T) {
	srv, exec := executorHarness(t, []model.FakeTurn{
		{ToolCalls: []model.ToolCall{askCall()}, Usage: model.Usage{InputTokens: 10, OutputTokens: 5}},
		{Text: "done", Usage: model.Usage{InputTokens: 10, OutputTokens: 5}},
	})
	_, task := seedAgentAndTask(t, srv, "ask me")
	task.Metadata = map[string]string{InteractiveKey: "true"}
	_ = srv.Store.UpdateTask(context.Background(), task, task.Version)
	stored, _ := srv.Store.GetTask(context.Background(), task.ID)
	if stored.Metadata[InteractiveKey] != "true" {
		t.Skip("store does not update metadata in place; covered by the API path")
	}
	if err := exec.Run(context.Background(), task.ID); err != nil {
		t.Fatal(err)
	}

	var pending *core.Approval
	deadline := time.Now().Add(10 * time.Second)
	for pending == nil && time.Now().Before(deadline) {
		list, _ := srv.Store.ListApprovals(context.Background(), task.ID, core.ApprovalPending)
		if len(list) > 0 {
			pending = list[0]
		}
		time.Sleep(20 * time.Millisecond)
	}
	if pending == nil || pending.Kind != core.ApprovalKindQuestion || pending.Questions[0].Header != "Library" {
		t.Fatalf("pending question %+v", pending)
	}
	if got, _ := srv.Store.GetTask(context.Background(), task.ID); got.State != core.TaskWaitingApproval {
		t.Fatalf("task state while asking: %s", got.State)
	}

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	post := func(body string) int {
		resp, err := http.Post(ts.URL+"/v1/approvals/"+pending.ID+"/answer", "application/json", bytes.NewBufferString(body))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := post(`{"answers":{}}`); code != http.StatusBadRequest {
		t.Fatalf("missing answer accepted: %d", code)
	}
	if code := post(`{"answers":{"Which library?":"Svelte, actually"}}`); code != http.StatusOK {
		t.Fatalf("answer: %d", code)
	}
	if code := post(`{"answers":{"Which library?":"again"}}`); code != http.StatusConflict {
		t.Fatalf("second answer: %d", code)
	}

	got := waitTask(t, srv, task.ID)
	if got.State != core.TaskCompleted {
		t.Fatalf("state %s (%s)", got.State, got.Error)
	}
	events, _ := srv.Store.ListEvents(context.Background(), task.ID, 0, 0)
	var asked, answered bool
	var toolEnd string
	for _, ev := range events {
		switch ev.Type {
		case "question.asked":
			asked = ev.Data["approval_id"] == pending.ID
		case "question.answered":
			b, _ := json.Marshal(ev.Data["answers"])
			answered = strings.Contains(string(b), "Svelte, actually")
		case "tool.end":
			toolEnd, _ = ev.Data["summary"].(string)
		}
	}
	if !asked || !answered || toolEnd != "User answered 1 question" {
		t.Fatalf("events asked=%v answered=%v tool.end=%q", asked, answered, toolEnd)
	}
}

func TestAskUserQuestionNeedsInteractiveClient(t *testing.T) {
	srv, exec := executorHarness(t, []model.FakeTurn{
		{ToolCalls: []model.ToolCall{askCall()}, Usage: model.Usage{InputTokens: 10, OutputTokens: 5}},
		{Text: "done", Usage: model.Usage{InputTokens: 10, OutputTokens: 5}},
	})
	_, task := seedAgentAndTask(t, srv, "ask me")
	if err := exec.Run(context.Background(), task.ID); err != nil {
		t.Fatal(err)
	}
	if got := waitTask(t, srv, task.ID); got.State != core.TaskCompleted {
		t.Fatalf("state %s", got.State)
	}
	if list, _ := srv.Store.ListApprovals(context.Background(), task.ID, ""); len(list) != 0 {
		t.Fatalf("a headless task asked the user: %+v", list)
	}
}
