# Subagent lifecycle verified end to end (2026-12-11)

Live run against the local model proxy.

## 1. The agent spawns a subagent

```
POST /v1/agents/{boss}/tasks
{"input": "Delegate: call the task tool with agent_id \"worker\" and input
  \"Reply with exactly: CHILD OK\". Then report its answer."}
→ task tsk_mxil4qu5df64a4d972172ab0
```

Parent result: **`CHILD OK`** — the child's answer reached the parent as its
tool result.

## 2. The child is real and correctly scoped

```json
GET /v1/tasks/{parent}/subagents
{"subagents":[{
  "task_id": "tsk_mxil4t7wb794eff1d4669f45",
  "agent_id": "agt_mxil4t7w37e679fbbc99c011",
  "session_id": "ses_mxil4t7w95a52d3abd1cc425",
  "parent_task_id": "tsk_mxil4qu5df64a4d972172ab0",
  "state": "COMPLETED",
  "input": "Reply with exactly: CHILD OK",
  "result": "CHILD OK",
  "execution": {"mode":"autonomous","max_runtime":150,"max_budget":0.5,
                "max_tokens":200000,"max_turns":20}
}]}
```

The child has **halved budgets** (150s vs the parent's 300s, $0.50 vs $1.00),
its own session and agent id, and a `parent_task_id` back-pointer.

## 3. What the TUI shows

Delegation renders as a normal tool call with its result:

```
● Task(worker)
  ⎿  Subagent worker completed
```

and `/subagents` lists the current task's children (falling back to the most
recent task between turns).

## Endpoints

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/v1/tasks/{task_id}/subagents` | Child tasks with `parent_task_id` = the given task |

## 4. Parallel spawning

One parent turn asked for three subagents at once:

```
POST /v1/agents/{fan}/tasks {"input": "Spawn three subagents in parallel by
  calling the task tool three times in one turn: a1 count to 5, a2 name three
  colors, a3 say hi. Then summarize."}
→ 3 children, all COMPLETED, total elapsed 31s
```

```
children: 3
  COMPLETED | count to 5        | 1, 2, 3, 4, 5
  COMPLETED | name three colors | Red, blue, green.
  COMPLETED | say hi            | Hi!
```

Each child ran in its own engine and session (the executor builds one engine
per run, so `EngineImpl.runSerial` cannot serialize siblings).
