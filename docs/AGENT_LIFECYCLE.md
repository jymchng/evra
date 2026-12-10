# Agent lifecycle, end to end

This document traces one task from submission to result, naming the code that
implements each step.

## 1. Definition

An agent is created once and reused:

```http
POST /v1/agents
{
  "name": "research-agent",
  "model": "claude-sonnet-5-5",
  "provider": "anthropic",
  "runtime": "freehand",
  "capabilities": ["bash", "delegation"],
  "execution": {"mode": "autonomous", "max_runtime": 3600, "max_budget": 5.0},
  "sandbox": {"executor": "docker", "network": true}
}
```

The definition sets identity and **boundaries**. It does not describe a
workflow. `internal/api/routes_agents.go` validates and stores it.

## 2. Submission

```http
POST /v1/agents/{agent_id}/tasks
{ "input": "Compare MCP and A2A for enterprise agent integration" }
```

* `internal/api/routes_tasks.go` creates a task in `CREATED`, transitions it to
  `ACCEPTED`, persists it and returns `202 {task_id, state:ACCEPTED}`.
* If `Idempotency-Key` is present and was seen before, the original task is
  returned unchanged.
* The handler calls the injected `TaskExecutor` (wired in
  `internal/server/server.go` → `Executor.Run`), which returns immediately.

## 3. Session

`internal/server/executor.go`:

1. Creates a `core.Session` for the agent with its own workspace path, budget
   snapshot and endpoint (`agent.session.<id>.inbox`).
2. Registers the session with the fabric registry under a lease.
3. Transitions the task to `RUNNING`.

An agent can have many sessions. The session, not the agent, owns resources.

## 4. Execution

`internal/runtime` runs the Freehand loop:

1. Build a short system prompt: workspace, tools, context management, remaining
   budget, approval policy. No plan, no prescribed steps.
2. Run a model turn with the tools available.
3. For each tool call, execute it (`sandbox.Executor` for `bash`; workspace-safe
   file tools for read/write/edit; the transcript tool for memory; delegation for
   `task`).
4. Append results to `transcript.json`, emit events, record usage in the meter.
5. Checkpoint every few turns and after tool errors.
6. Repeat until the model stops calling tools, the budget ends, the task is
   cancelled, or an approval is denied.

## 5. Observation

* `GET /v1/tasks/{id}/events` replays the event log.
* `GET /v1/tasks/{id}/events/stream` streams new events over SSE.
* `GET /v1/sessions/{id}` shows the resource meter.
* `GET /v1/sessions/{id}/transcript` shows the model-editable working memory.
* `GET /v1/sessions/{id}/checkpoints` shows infrastructure-owned state.

## 6. Completion

The task ends in exactly one of `COMPLETED`, `FAILED` or `CANCELLED`.

* `COMPLETED` carries `result` (the model's final answer) and the task's
  `artifact_refs`.
* `FAILED` carries `error` (provider failure, budget exhaustion, sandbox error).
* `CANCELLED` is set when the operator cancels or the session is closed.

The session is unregistered from the fabric when the task finishes; its
workspace remains on disk for inspection.

## 7. Delegation

An agent may call the `task` tool to delegate. That produces an AMP
`task.delegation.request` addressed to another agent. The fabric resolves the
destination (local or remote), delivers it at least once, and returns the
response as a tool result. A delegated child session gets its own budget and
sandbox configuration — it never inherits the parent's credentials.

## 8. Recovery

If the server dies mid-task:

1. The task stays `RUNNING` in the store.
2. `POST /v1/tasks/{id}/resume` loads the latest checkpoint.
3. The runtime replays the transcript, re-establishes the workspace and lets the
   model continue from where it was.

Restoring the process is not restoring the agent: the model reconstructs its
position from the saved context, artifacts and task state. That is why the
transcript is model-editable but the checkpoints are not.
