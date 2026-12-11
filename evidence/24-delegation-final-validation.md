# Delegation validation: subagents work live

Date: 2026-12-11. Model: `gpt-6-luna` via the local proxy. Server: `evra`
(v0.2.1 + fixes, executor with per-run engines).

## The run

```
$ evra task submit --agent parent --wait \
    "Delegate a subtask using your task tool: call it with agent_id 'helper'
     and input 'Reply with exactly: CHILD SAYS 42'. Then report what the
     child replied."
task tsk_mxifis8f0c2404dcc7a5cf79  state=ACCEPTED
  ⏺ task  helper
  Thought for 11s, 1 tool call

● CHILD SAYS 42

✻ Brewed for 11s · 3.4k tokens · $0.01
```

## Verified facts

1. **A child agent was spawned at runtime** by the parent's `task` tool call:
   `helper` with labels `{"delegated":"true","parent":"agt_mxifij…"}`.
   Evidence: `21-live-delegation-agents.json`.

2. **A child task was created with parent linkage**: the second task in
   `22-live-delegation-tasks.json` carries `parent_task_id` equal to the
   parent's task id, and reached `COMPLETED`.

3. **The parent received the child's answer** as its tool result and reported
   it — "CHILD SAYS 42" — in 11 seconds.

## The deadlock this run proved fixed

An earlier validation (subagent, evidence on branch `worktree-agent-2b63eb5e`)
found the parent hanging and the child never executing. Root cause confirmed by
a SIGQUIT goroutine dump on that run:

- The executor held **one** shared `runtime.EngineImpl` per server.
- A parent run holds the engine's `runSerial` mutex for its whole lifetime
  (`internal/runtime/loop.go:165`).
- The child's `engine.Run` blocked on the same mutex → the parent's deadline
  expired → parent `FAILED`, child `CANCELLED`, never a single turn.

Fix (commit `cea1e05`): each `executeTracked` run builds its own engine. Run
state is per-run (`runState`), so engines are just small per-task allocations.
The delegation unit tests on branch `worktree-agent-6dc58887` now drive the
full parent loop successfully.

## Remaining notes

- Budgets halve per level with floors (60s / $0.5 / 200k tokens / 20 turns);
  depth cap 4; cancelled parents cancel children; children never inherit the
  parent's transcript or credentials.
- The memory store loses spawned child agents on restart — expected for
  `EVRA_TRANSPORT=memory` with no `EVRA_DB_URL`.

## Follow-up fix (2026-12-11, v0.6.0): conversation memory

A report from a live `evra chat` session showed the agent denying it had ever
spawned subagents. Root cause: every chat message was submitted as a **new
task**, which created a **new session**, a new workspace and an empty
`transcript.json`. The model never saw earlier turns — including its own
`task` tool calls — so both the conversation and the subagent history were
lost.

Fix: task submission accepts `session_id` (validated for existence and agent
ownership), the TUI captures the session from its first task and continues it,
and stopped sessions are reactivated on continuation. Verified live:

```
❯ Remember: my project is called Bluebird. Just say ok.
● OK.
❯ What is my project called? One word.
● Bluebird
```

Prompt caching was added in the same change: Anthropic requests mark the system
prompt and tool block with `cache_control: ephemeral`; pricing bills cached
input at `CacheReadPerMTok`; OpenAI-compatible usage is normalized so cached
tokens reported inside `prompt_tokens` are not charged twice.
