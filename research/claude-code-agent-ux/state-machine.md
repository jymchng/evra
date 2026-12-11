# Agent lifecycle states

## What Claude Code shows (observed)

Claude Code exposes very few states, which keeps the UI calm:

| Visible state | Where | Evidence |
| --- | --- | --- |
| *spawning* | `● Agent(desc)` without a `⎿` line yet, row at `0s` | cc-15 |
| *running* | panel row `◯`, elapsed ticking, tokens growing, label = current activity | cc-01, cc-17 |
| *viewed* | `●` instead of `◯` | cc-08 |
| *finished* | the row leaves the panel; `● Agent "…" finished · Ns` (green); `/tasks` "✔ … done" for about 30s, then "Earlier" | cc-04, cc-13, cc-20 |
| *resumed* | `● Agent "…" was resumed by the user`; the row is live again | cc-11 |
| *waiting (parent)* | `✻ Waiting for N background agents to finish` | cc-01 |

Documented but not observed: failed and stopped rows linger 30s (`x` clears
them); "needs input" (a permission prompt naming the agent); teammates' idle
state, collapsing to "N idle agents".

A bad *outcome* (blocked command, missing file) is **not** a failed state.
The agent finishes and reports it.

## EVRA's task states → visible states

EVRA's authoritative state machine lives in `internal/core`
(`TaskState.TransitionTo`). The TUI derives what it shows from it and never
invents states:

| `core.TaskState` | Panel | `/tasks` | Notice |
| --- | --- | --- | --- |
| `CREATED`, `ACCEPTED` | `◯ name  <description>  0s` | Running | none |
| `RUNNING`, `RECOVERING` | `◯ name  <activity>  12s · ↓ 15.4k tokens` | Running | none |
| `WAITING_FOR_APPROVAL`, `WAITING_FOR_AGENT` | row stays (live) | Running; the hub shows **Needs input** | none |
| `COMPLETED` | removed (kept while selected or viewed) | ✔ done (30s), then Earlier | `● Agent "d" finished · Ns` (green) |
| `FAILED` | red `Failed: <error>` for 30s | ✗ failed | `● Agent "d" failed · Ns · <error>` (red) |
| `CANCELLED` | yellow `Stopped · d` for 30s | ■ stopped | `● Agent "d" was stopped · Ns` (yellow) |
| resumed (follow-up task live) | live again; elapsed counts the follow-up | Running | `● Agent "d" was resumed by the user` (dim) |

## Transition sources

1. `subagent.started` / `subagent.finished` on the parent's SSE stream, for an
   immediate row and an immediate finish.
2. The poll loop (every 1.2s while anything is live, the hub is open, or an
   agent is viewed): `GET /v1/tasks/{root}/subagents`, walked recursively to
   depth 4; `GET /v1/tasks/{child}/events?after_seq=` for activity and
   tokens; `GET /v1/tasks/{resumed}` for follow-ups.
3. Operator actions: `CancelTask` (x, esc, ctrl+x ctrl+k, hub ctrl+x) and
   `SubmitTask` with the child's `session_id` (a follow-up).

## Notice rule

A transition to a terminal state is announced once (when an earlier snapshot
was live and this one is terminal) if **any** of these holds: the agent ran
in the background, main is idle, the operator stopped it, or it was resumed.
A foreground child finishing during a running main turn is already reported
by its `⎿  Done` line, so it gets no notice. This mirrors Claude Code, where
notices only appear for background agents.

## Concurrency safety

Snapshots are fetched off the UI goroutine from copies. A merge never
regresses an agent's event cursor (stale snapshots keep newer activity), and
a follow-up sent after a snapshot was requested survives that snapshot.
Overlapping fetches are suppressed (`loading`). Tests:
`TestMergeIgnoresStaleActivity`, `TestMergeKeepsLocalResume`,
`TestSelectionSticksWhenAgentFinishes`.
