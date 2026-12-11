package server

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jymchng/evra/internal/core"
	"github.com/jymchng/evra/internal/model"
	"github.com/jymchng/evra/internal/store"
)

// childTaskOf finds the single task assigned to the given agent.
func childTaskOf(t *testing.T, srv *Server, agentID string) *core.Task {
	t.Helper()
	tasks, err := srv.Store.ListTasks(context.Background(), store.TaskFilter{AgentID: agentID})
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 {
		t.Fatalf("tasks for %s = %d, want 1", agentID, len(tasks))
	}
	return tasks[0]
}

// spawnCount counts agents labelled delegated=true.
func spawnCount(t *testing.T, srv *Server) int {
	t.Helper()
	agents, err := srv.Store.ListAgents(context.Background(),
		store.AgentFilter{Label: map[string]string{"delegated": "true"}})
	if err != nil {
		t.Fatal(err)
	}
	return len(agents)
}

// These tests drive delegator.Delegate directly rather than through the task
// tool inside a parent run: the executor's single runtime engine is
// non-reentrant (runSerial), so a synchronous delegation from inside a running
// turn cannot complete (see the delegation deadlock noted in the changelog
// work). Delegate is exactly what the runtime's task tool calls.

func TestDelegatorSpawnsScopedChild(t *testing.T) {
	srv, exec := executorHarness(t, []model.FakeTurn{{Text: "child done"}})
	parent, task := seedAgentAndTask(t, srv, "delegate please")

	d := &delegator{exec: exec, parent: task, depth: 0}
	answer, err := d.Delegate(context.Background(), "helper", "do the thing")
	if err != nil {
		t.Fatalf("Delegate: %v", err)
	}
	if answer != "child done" {
		t.Fatalf("answer = %q, want the child's final text", answer)
	}

	// A child agent named "helper" was spawned from the parent, with halved
	// budgets (floored at safe minimums) and a delegated label.
	ctx := context.Background()
	agents, err := srv.Store.ListAgents(ctx, store.AgentFilter{Name: "helper"})
	if err != nil {
		t.Fatal(err)
	}
	if len(agents) != 1 {
		t.Fatalf("agents named helper = %d, want 1", len(agents))
	}
	child := agents[0]
	if child.ID == parent.ID {
		t.Fatal("child agent reuses the parent's id")
	}
	if child.Labels["delegated"] != "true" {
		t.Fatalf("child labels = %v, want delegated=true", child.Labels)
	}
	if child.Labels["parent"] != parent.ID {
		t.Fatalf("child parent label = %q, want %q", child.Labels["parent"], parent.ID)
	}
	// seedAgentAndTask sets MaxRuntimeSec=30; halving would fall below the
	// floor, so the child gets the 60s floor. The other budgets halve cleanly.
	if child.Execution.MaxRuntimeSec != 60 {
		t.Fatalf("child max_runtime = %d, want 60", child.Execution.MaxRuntimeSec)
	}
	if child.Execution.MaxBudgetUSD != 2.5 {
		t.Fatalf("child max_budget = %v, want 2.5", child.Execution.MaxBudgetUSD)
	}
	if child.Execution.MaxTokens != 1_000_000 {
		t.Fatalf("child max_tokens = %d, want 1000000", child.Execution.MaxTokens)
	}
	if child.Execution.MaxTurns != 100 {
		t.Fatalf("child max_turns = %d, want 100", child.Execution.MaxTurns)
	}
	if child.Model != parent.Model || child.Provider != parent.Provider {
		t.Fatalf("child model/provider = %s/%s, want %s/%s",
			child.Model, child.Provider, parent.Model, parent.Provider)
	}

	// The child task is its own task, linked to the parent, and completed with
	// the child's answer.
	childTask := childTaskOf(t, srv, child.ID)
	if childTask.ParentTaskID != task.ID {
		t.Fatalf("child parent_task_id = %q, want %q", childTask.ParentTaskID, task.ID)
	}
	if childTask.State != core.TaskCompleted {
		t.Fatalf("child state = %s error=%q", childTask.State, childTask.Error)
	}
	if childTask.Result != "child done" {
		t.Fatalf("child result = %q", childTask.Result)
	}
	if childTask.Input != "do the thing" {
		t.Fatalf("child input = %q", childTask.Input)
	}

	// The acceptance event records the delegation linkage.
	events, err := srv.Store.ListEvents(ctx, childTask.ID, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	var accepted map[string]any
	for _, ev := range events {
		if ev.Type == "task.accepted" {
			accepted = ev.Data
		}
	}
	if accepted == nil {
		t.Fatalf("no task.accepted event for child: %+v", events)
	}
	if accepted["delegated"] != true {
		t.Fatalf("accepted event delegated = %v", accepted["delegated"])
	}
	if accepted["parent_task_id"] != task.ID {
		t.Fatalf("accepted event parent_task_id = %v", accepted["parent_task_id"])
	}
}

func TestDelegatorReusesExistingAgent(t *testing.T) {
	srv, exec := executorHarness(t, []model.FakeTurn{{Text: "child done"}})
	_, task := seedAgentAndTask(t, srv, "delegate please")

	// A pre-existing agent the parent addresses by id: it must be reused, not
	// duplicated.
	now := core.Now()
	helper := &core.Agent{
		ID:        "agt_helper",
		Name:      "helper",
		Model:     "fake-1",
		Provider:  "fake",
		Runtime:   core.RuntimeFreehand,
		Execution: core.DefaultExecutionConfig(),
		Sandbox:   core.SandboxConfig{Executor: "local"},
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := srv.Store.CreateAgent(context.Background(), helper); err != nil {
		t.Fatal(err)
	}

	d := &delegator{exec: exec, parent: task, depth: 0}
	answer, err := d.Delegate(context.Background(), "agt_helper", "do the thing")
	if err != nil {
		t.Fatalf("Delegate: %v", err)
	}
	if answer != "child done" {
		t.Fatalf("answer = %q", answer)
	}

	// The child task ran on the existing agent.
	childTask := childTaskOf(t, srv, "agt_helper")
	if childTask.ParentTaskID != task.ID {
		t.Fatalf("child parent_task_id = %q, want %q", childTask.ParentTaskID, task.ID)
	}
	if childTask.State != core.TaskCompleted {
		t.Fatalf("child state = %s error=%q", childTask.State, childTask.Error)
	}

	// No scoped subagent was spawned for this delegation.
	if n := spawnCount(t, srv); n != 0 {
		t.Fatalf("spawned %d agents for an existing ref, want 0", n)
	}
}

func TestDelegatorDepthLimit(t *testing.T) {
	srv, exec := executorHarness(t, nil)
	_, task := seedAgentAndTask(t, srv, "delegate please")

	d := &delegator{exec: exec, parent: task, depth: maxDelegationDepth}
	_, err := d.Delegate(context.Background(), "helper", "x")
	if err == nil || !strings.Contains(err.Error(), "depth limit") {
		t.Fatalf("err = %v, want delegation depth limit error", err)
	}

	// Nothing was spawned: the limit is checked before any resolution.
	if n := spawnCount(t, srv); n != 0 {
		t.Fatalf("spawned %d agents despite the depth limit, want 0", n)
	}
}

func TestDelegatorCancelledContext(t *testing.T) {
	srv, exec := executorHarness(t, nil)
	_, task := seedAgentAndTask(t, srv, "delegate please")

	d := &delegator{exec: exec, parent: task, depth: 0}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := d.Delegate(ctx, "helper", "x")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if n := spawnCount(t, srv); n != 0 {
		t.Fatalf("spawned %d agents despite a cancelled context, want 0", n)
	}
}
