# Final report: Claude Code agent UX in EVRA

## 1. Claude Code functionality inventory

See [feature-inventory.md](feature-inventory.md). 40+ items, each tagged
observed or documented. Teams were not observed (experimental flag).

## 2. tmux research evidence

`screenshots/`: 23 Claude Code captures (`cc-01` … `cc-23`, with ANSI
variants), 15 EVRA captures (`evra-01` … `evra-14`, two for `evra-03`) and 7 side-by-side
captures (`compare-*`). The method and environment are in
[README.md](README.md).

## 3. Feature-parity matrix

[architecture-comparison.md](architecture-comparison.md#feature-parity-matrix).

## 4. UX specification

[visual-specification.md](visual-specification.md),
[interaction-map.md](interaction-map.md), [state-machine.md](state-machine.md).

## 5. Architecture changes

* `internal/runtime`: `DelegationOptions` (`WithDelegationOptions` /
  `DelegationOptionsFrom`); the `task` tool gains `description`; summaries
  are `Backgrounded agent (…)` / `Done`.
* `internal/server/delegator.go`: child task metadata
  (`description`, `background`, `delegated`); `subagent.started` /
  `subagent.finished` on the parent.
* `internal/tui`: `agents_state.go` (model, poll, merge, notices),
  `agents_panel.go` (panel, keys, mouse), `agents_view.go` (in-place view),
  `agents_tasks.go` (`/tasks`), `agents_hub.go` (hub). In `render.go`:
  `footerState`, titled rule, rune-safe truncation, prompt wrapping.
  `View` now delegates to `layout()`, which returns click spans.

## 6. Implementation status

| Status | Features |
| --- | --- |
| **Fully implemented** | spawn line; live panel (activity, elapsed, tokens, `●`/`◯`); panel keyboard and mouse; in-place agent view; follow-ups (resume); stop (x, esc, ctrl+x ctrl+k, hub ctrl+x); completion/failure/stop/resume notices; `/tasks`; agents hub (grouped, new-session prompt, shortcut sheet); footer badge and hints; narrow and large-count layouts; `subagent.*` events; `description` |
| **Partially implemented** | nested agents (`(+N)` and `/tasks` indentation; not run live); hub (no rename/pin/find/views); `ctrl+o` views the latest agent instead of expanding output |
| **UI-only** | none. Every value comes from the API |
| **Backend unsupported** | Ctrl+B (detach a waited child); a parent "waiting for N agents" status; an approve/deny prompt for agents (approvals exist in the API, not yet in the TUI); per-agent skills/hooks/memory |
| **Not implemented** | Agent Teams, split-pane presentation (by design), agent definition files |

## 7. Keyboard shortcuts

[keyboard-shortcuts.md](keyboard-shortcuts.md). EVRA's help (`?`) and
`docs/tui.md` list them.

## 8. Tests

New tests (all passing locally, targeted runs):

* `internal/tui/agents_test.go`, 28 tests: panel visibility, live rows,
  width fitting at 160/100/70/40, 20-agent windowing, keyboard navigation,
  view and return, esc semantics, dismiss, the notice rules (background /
  idle / foreground / stopped, no duplicates), stale-snapshot safety, local
  resume survival, stream events, activity absorption, `/tasks` groups and
  expansion, the empty state, mouse spans and clicks, hub grouping, current
  session, typing, shortcuts, a single space, ← only on an empty prompt, badge
  count, the stop-all chord, resize anchoring at 160x45/80x24/60x18, sticky
  selection, resumed timing, rune-safe truncation.
* `internal/server/delegator_test.go`:
  `TestDelegatorAnnouncesLifecycleOnParent`, `TestDelegatorAnnouncesFailure`.
* `internal/runtime/loop_test.go`: `TestDelegationOptionsReachDelegator`.

Local runs: `go build ./... && go vet ./...` clean; `go test -race` passed for
every package except `internal/sandbox`'s
`TestDockerExecSkipsWhenUnavailable`. That test is environmental: the docker
CLI exists but this user cannot reach the daemon. It predates this change and
the sandbox package was not touched. At the user's request, the full suite
runs in CI on `main`, not on the local machine.

Manual tmux tests: E1-E5 above, against a live server, with five agents,
follow-ups, stop, resize to 70x30, `/tasks`, the hub, and a new session
started from the hub.

## 9. Before and after

* Before: `evidence/34-subagent-footer-and-overlay.txt` (static `◉ agt_…`
  rows, modal overlay) and `evidence/35-formal-title-case.txt`.
* After: `screenshots/evra-01` … `evra-14`, `compare-*`.

## 10. Known limitations

* Activity and tokens refresh on a 1.2s poll. Spawn and finish are immediate
  through the stream only while the parent's stream is open.
* The badge counts top-level sessions known to this server.
* Hub sessions are derived from `GET /v1/tasks`, which returns all tasks.
  That is fine for a local server but should be paginated or filtered
  server-side (a `parent=""` filter) at scale.
* A child runs in its own workspace (by design), unlike Claude Code.

## 11. Remaining feature gaps

Agent Teams; a TUI approval prompt for agents awaiting approval; Ctrl+B
detach; hub rename/pin/find/views; an in-place `⎿` update for waited children;
agent-definition files.
