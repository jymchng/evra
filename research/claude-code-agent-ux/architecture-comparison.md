# Architecture comparison and parity matrix

## EVRA map (Phase 0)

* **Language and framework:** Go 1.27, Bubble Tea (Elm-style
  `Update`/`View`), Lip Gloss styling, Bubbles `textinput`.
* **Rendering:** `internal/tui/render.go` (pure render helpers) plus `View()`
  in `app.go`. Alternate screen, mouse cell motion.
* **Input and state:** a single `model` value. Keys are routed in
  `Update`. Async work runs as `tea.Cmd` closures returning messages.
* **Agent execution:** `internal/server` executor → `internal/runtime`
  engine. Delegation goes through the `task` tool → `runtime.Delegator` →
  `server/delegator.go`, which creates a child agent and task (linked by
  `parent_task_id`) in its own session, with halved budgets and a depth cap
  of 4.
* **Events:** the store-backed event log, served over SSE
  (`/v1/tasks/{id}/events/stream`) and by `GET /v1/tasks/{id}/events`.
* **Tests:** table and unit tests per package; TUI tests drive `Update` with
  synthetic messages and assert on `View()`.

## What changed (and why it fits)

| Layer | Change | Convention kept |
| --- | --- | --- |
| runtime | `DelegationOptions` on the context; `description` arg; `Backgrounded agent` / `Done` summaries | `Delegator` interface unchanged |
| server | `subagent.started` / `subagent.finished` on the parent; child `metadata.description` / `background` | Events go through `recordEvent`; state changes still only via `TaskState.TransitionTo` |
| tui | New `agents_state.go`, `agents_panel.go`, `agents_view.go`, `agents_tasks.go`, `agents_hub.go`; layout returns click spans | Same `model`/`Cmd` pattern; no new dependencies |

Split panes and tmux-driven teammates were **not** added. EVRA's agents are
API tasks, not processes on the operator's terminal, so an integrated panel
plus an in-place view fits its architecture and stays usable over SSH.

## Feature-parity matrix

| Feature | Claude Code behaviour | EVRA before | Gap | Priority | EVRA now |
| --- | --- | --- | --- | --- | --- |
| Spawn line | `● Agent(desc)` + `Backgrounded agent` | `● Task(agent_id)` + `Subagent X completed` | wording, no description | P0 | ✅ |
| Live agent panel | main + live rows, activity, time, tokens | static rows, loaded only at turn end | no live updates, no activity | P0 | ✅ (1.2s poll + events) |
| Panel keyboard model | ↓ focus, ↑/↓, enter, x, esc, hints | ↑/↓ hijacked history; ctrl+s/ctrl+o | different model | P0 | ✅ |
| Agent view in place | replaces transcript, titled rule, `Message @…` | modal overlay | different model | P0 | ✅ |
| Send to an agent | resumes the agent | none | missing | P1 | ✅ (follow-up task in the child session) |
| Stop an agent / all | x, esc, ctrl+x ctrl+k | none | missing | P0 | ✅ (`CancelTask`) |
| Completion notices | `● Agent "d" finished · Ns` | none | missing | P0 | ✅ (+ failed / stopped) |
| `/tasks` sheet | Running / Completed / Earlier | `/subagents` text list | missing | P1 | ✅ (`/subagents` kept) |
| Footer `← N agents` | singular, `← for agents`, `↓ to manage` | `← N agents` always plural | wording | P1 | ✅ |
| Agents hub | full-screen Needs input / Working / Completed, new-session prompt | overlay never rendered (bug) | broken | P1 | ✅ |
| Spawn/finish events | internal | none; poll only | backend | P0 | ✅ `subagent.*` |
| Many agents | compact rows (≥4 observed) | unbounded rows | scaling | P1 | ✅ window of 6 + `+N more` |
| Narrow terminals | label truncates, metrics stay | byte truncation, overflow | layout | P1 | ✅ |
| Nested agents | `(+N)` | not shown | hierarchy | P2 | ✅ `(+N)`; indented in `/tasks` |
| Message from agent (`ctrl+o to expand`) | separate message line | the parent's tool result | different | P2 | ➖ the result arrives as `⎿ Done` (not reproduced) |
| Ctrl+B to background a foreground agent | yes | — | backend: a running wait cannot be detached | P2 | ❌ backend unsupported |
| Agent definitions (`.claude/agents`, frontmatter) | files | agents are API objects (`/agents`, `@` mention) | model differs | P2 | ➖ EVRA's registry is its equivalent |
| Per-agent tools / permission modes / skills / hooks / memory UI | config only | sandbox and approval policy per agent | no TUI surface in either | P3 | ❌ not surfaced |
| Permission prompt naming the agent | main session prompt | approvals API, no TUI prompt | missing | P2 | ❌ the hub shows WAITING_FOR_APPROVAL as Needs input; there is no approve UI |
| Agent Teams | experimental | none | backend | P3 | ❌ not implemented |
| Split-pane presentation | tmux/iTerm2 (teams) | none | intentionally skipped | P3 | ❌ by design |
