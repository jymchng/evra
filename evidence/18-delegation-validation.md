# Delegation validation — commit 5098f89

**Result: delegation FAILS with a deadlock. The child agent and child task are
created correctly, but the child run never starts and the parent hangs until its
runtime budget expires.**

## Setup

- Binary: built from worktree branch `worktree-agent-2b63eb5e` at commit
  `5098f89` (feat(server): subagent delegation with scoped child agents).
  `go build -o /tmp/evra-delego ./cmd/evra` — clean build, no source changes.
- Server: `/tmp/evra-delego server` on `:8098`, env
  `EVRA_DATA_DIR=/tmp/evra-delego-data EVRA_PROVIDER=openai
  EVRA_BASE_URL=http://localhost:4000/v1 EVRA_MODEL=gpt-6-luna EVRA_API_KEY=x
  EVRA_EXECUTOR=local`. `/healthz` returned `{"status":"ok"}`.
- Provider: OpenAI-compatible mock (litellm → claude-code-proxy). It supports
  tool calls: a direct probe with the `task` tool schema returns a valid
  `task` tool_call, so the model behaves.
- Parent agent: `delegator-demo`, model `gpt-6-luna`, provider `openai`,
  runtime `freehand`, mode `autonomous`, max_budget 3, max_runtime 900,
  sandbox local. Task submitted with the delegation instruction.

## What happened (first run, 900s budget)

Parent task `tsk_mxietmtp9e63c6eb96fc4900`:

1. `task.started`, `turn.start` — normal.
2. Turn 1: model issued a `task` tool call with
   `{"agent_id":"helper","input":"Reply with exactly: CHILD AGENT ANSWER: 42"}`
   — exactly as instructed. `tool.start` recorded at 03:04:11. The tool wiring
   and the mock both work.
3. The delegator spawned child agent `helper`
   (`agt_mxietqzg194b852cbc667c9b`) and child task
   `tsk_mxietqzgbaa9770e900f06f2` with `parent_task_id` set correctly.
4. Then everything froze. The child task stayed RUNNING with only a
   `task.accepted` event (no `task.started`, no model call, nothing). The
   parent stayed RUNNING inside the tool call. No error, no completion —
   both tasks hung indefinitely.

## What happened (second run, 240s budget — same behaviour)

Parent `tsk_mxif8hdw726875c1b2fb9fba` / child `tsk_mxif8kee3127f59b1fcf874d`:
same freeze. Child task only ever has `task.accepted`. Parent only reaches
`turn.start` + `tool.start` and never advances.

## Root cause: deadlock on the shared engine's runSerial mutex

Goroutine dump (SIGQUIT on the server, 04:20:11, ~4 min into the hang) —
saved as `server-goroutine-dump.log` — shows exactly two blocked goroutines:

1. **Parent run** (goroutine 24) is inside `EngineImpl.Run` holding
   `e.runSerial` (locked at `internal/runtime/loop.go:165`), sitting in
   `delegator.Delegate` → `select` waiting on the child's `done` channel
   (`internal/server/delegator.go:76`), after `taskTool` called it
   (`internal/runtime/tools_task.go:191`).
2. **Child run** (goroutine 8, spawned by `delegator.Delegate` at
   `delegator.go:75`) is blocked in `EngineImpl.Run` at the same
   `runSerial.Lock()` (`loop.go:165`) — `sync.Mutex.lockSlow`,
   `semacquire1`. The lock is held by the parent, which is waiting for the
   child. Deadlock.

`runtime/loop.go` comment at line 62 states: "One engine executes one run at a
time; callers that need parallelism create one engine per session." The
executor builds **one** `EngineImpl` per server (`internal/server/executor.go:37`),
so parent and child share it, and the delegator runs the child synchronously
inside the parent's `Run`.

## Child agent creation (verified working)

`evidence/16-delegation-child-agent.json` — GET /v1/agents shows:
- `helper2` (`agt_mxif8kee6d62837dec3ff83d`), description
  "Subagent spawned by delegator-demo…", labels `{"delegated":"true",
  "parent":"agt_mxif87o425b3e287e21e88cc"}`.
- Budgets correctly halved vs the parent: max_runtime 240 → **120**,
  max_budget 3 → **1.5**, max_tokens 0 → **200000** (parent had 0 → floor),
  max_turns 0 → **20** (floor). Matches `childExecution` in
  `internal/server/delegator.go:137`.
- In the first run, `helper` got 900 → 450, 3 → 1.5, same floors.

## Child task creation (verified working)

`evidence/tasks-list-diag.json` — GET /v1/tasks shows
`tsk_mxif8kee3127f59b1fcf874d` with `parent_task_id =
tsk_mxif8hdw726875c1b2fb9fba`, agent_id = helper2's id, and the exact
delegated input. `evidence/child-task-diag.json` is the full task object.

## Events

`evidence/17-delegation-events.json` holds both event streams:

- **Parent** (`parent_events`): `task.started`, `turn.start`, `tool.start`
  (tool=task, arguments carry agent_id/input), then — only after the 240 s
  deadline — `tool.end` (is_error, 236 290 ms), `task.checkpoint`
  (budget_exceeded), `task.failed` ×2.
- **Child** (`child_events`): `task.accepted` with
  `{"parent_task_id":"tsk_mxif8hdw726875c1b2fb9fba","delegated":true}` —
  the required delegated marker is present — followed, only after the
  parent's deadline freed the engine, by `task.started` (turn 0),
  `task.checkpoint` (cancelled), `task.cancelled` ×2.

`task.accepted` for the parent: the first poll after submission already
returned RUNNING, so the ACCEPTED state window was missed on both runs.
The child's accepted event is captured.

## What is NOT verified

- Child's answer and the parent's final result mentioning
  "CHILD AGENT ANSWER: 42": never produced — the run deadlocks before any
  model turn for the child, and the parent never receives a tool result.
  The tool result the parent gets is the deadline error, not the child's
  answer.

## Failure mode (precise)

Synchronous delegation deadlocks: parent `EngineImpl.Run` holds `runSerial`
while `delegator.Delegate` waits for the child; the child's
`executeTracked` → `EngineImpl.Run` blocks on the same mutex held by its
parent. With the mocked provider the tool call itself succeeds, so the
deadlock is the *only* blocker.

Terminal outcome (observed on the 240s-budget run, evidence files 15/17/19):

- Parent: `tool.end` after 236 290 ms with `is_error: true`, then
  `task.failed` with `error: "budget exceeded: run deadline reached after
  turn 1"` → final state **FAILED**. The only "error" the parent sees is its
  own runtime deadline; delegation itself reports no dedicated error.
- Child: when the parent's deadline cancels the shared run context, the
  child finally acquires the freed `runSerial` lock, starts
  (`task.started` at 03:27:28, turn 0), checkpoints, and is immediately
  cancelled → final state **CANCELLED**, `error: "cancelled"`. It never
  executed a single model turn.
- The child task is created and persisted but never executes.
- The child agent is spawned and persisted, leaking a scoped agent per
  attempt.

So the two tasks end in different terminal states (FAILED vs CANCELLED)
despite the child never doing any work — a diagnostics smell in itself.

## Reproduction

1. Build commit 5098f89, run the server as above.
2. POST /v1/agents (mode autonomous, max_runtime 240 to shorten the hang).
3. POST /v1/agents/{id}/tasks with the delegation instruction.
4. GET /v1/tasks/{id} — parent stays RUNNING inside `tool.start` for its
   whole budget, then fails with "budget exceeded"; the child task exists
   with only `task.accepted` and ends CANCELLED without doing work.

## Evidence files

| File | Proves |
|---|---|
| `15-delegation-parent.json` | Parent task terminal state: FAILED, error "budget exceeded: run deadline reached after turn 1", no child answer in result |
| `16-delegation-child-agent.json` | Child agent spawned: `helper2`, labels delegated=true/parent, halved budgets (120 s / 1.5 USD / 200k tokens / 20 turns) |
| `17-delegation-events.json` | Both event streams: child's task.accepted carries delegated=true + parent_task_id; parent's tool.end is an error; child's task.started happens only after the deadline, at turn 0 |
| `19-delegation-child-task.json` | Child task object: parent_task_id linkage, exact delegated input, CANCELLED / "cancelled" |
| `20-delegation-task-list.json` | GET /v1/tasks listing both tasks with parent linkage |
| `server-goroutine-dump.log` | SIGQUIT dump of the first run: parent blocked in Delegate select holding runSerial, child blocked in Run on runSerial.Lock — the deadlock itself |
