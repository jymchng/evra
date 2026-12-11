# Live comparison: Claude Code and EVRA in tmux

Setup: one tmux window, `compare`, 200x45, split into pane 0 `claude-code`
(100 columns) and pane 1 `evra` (99 columns), pane titles on. Both used the
same model (gpt-6-luna through localhost:4000). Both got the equivalent
request: two background agents, "Survey files" and "Read a.txt".

Captures:
* `screenshots/compare-01-claude-running.txt` / `compare-01-evra-running.txt`: agents at work
* `screenshots/compare-02-*-done.txt`: completion
* `screenshots/compare-03-side-by-side.txt`: final state, pasted column by column

## Running state (excerpt)

```
Claude Code                                              | EVRA
● Agent(Survey files)                                    | ● Agent(Survey files)
  ⎿  Backgrounded agent (↓ to manage · ctrl+o to expand) |   ⎿  Backgrounded agent (↓ to manage · ctrl+o to view)
⏵⏵ auto mode on … · esc to interrupt · ← 1 agent · ↓ to manage
                                                         | ⏵⏵ auto mode on … · esc to interrupt · ctx 0% · ← 4 agents · ↓ to manage
● main                                                   | ● main
◯ general-purpose  Survey files                      3s  | ◯ surveyor  Bash(sleep 15; ls)                    13s
```

## Scenario results

| # | Scenario | Claude Code | EVRA | Verdict |
| --- | --- | --- | --- | --- |
| 1 | Spawn one agent | spawn line + panel row | same | ✅ |
| 2 | Spawn two | two rows | two rows (compare-01) | ✅ |
| 3 | Spawn four / five | four rows (cc-15) | five rows (evra-10) | ✅ |
| 4 | Simultaneous spawn | one message, staggered starts | same; the elapsed times show the stagger | ✅ |
| 5 | Inspect a running agent | ↓↓ enter → view (cc-08) | same (evra-03) | ✅ |
| 6 | Switch agents | panel select + enter | same | ✅ |
| 7 | Send an instruction | resumes the agent (cc-11) | resumes the session; `was resumed by the user` (evra-05/06/07) | ✅ |
| 8 | Interrupt / stop | x / esc / ctrl+x ctrl+k (hints) | x stopped w2 → `was stopped` notice (evra-11) | ✅ |
| 9 | Wait for completion | `✻ Waiting for N background agents` | parent waits through the model's own tool use | ➖ no explicit waiting line |
| 10 | Inspect completed output | `/tasks` → view (cc-14) | `/tasks` → view, or panel enter on a held selection (evra-04, evra-08) | ✅ |
| 11 | Trigger an error | reported inside the agent's answer | same for outcome errors; real task failures get a red row and notice | ✅ (EVRA richer) |
| 12 | Resize | label truncates, metrics stay | same (evra-12) | ✅ |
| 13 | Narrow (70x30) | footer `…` | footer `…` | ✅ |
| 14 | Long descriptions | `…` in the panel | `…` (unit test across 160/100/70/40 columns) | ✅ |
| 15 | Large counts | not observed above 4 | window of 6 + `… +N more` (unit test with 20) | ✅ |
| 16 | Nested agents | `(+N)` (documented) | `(+N)` from the recursive walk (unit-level) | ➖ not run live |
| 17 | Teams | experimental, not enabled | not implemented | ❌ |

## Remaining discrepancies

1. **Badge semantics.** Claude Code's `← 1 agent` counts daemon sessions.
   EVRA counts *other* top-level sessions at work or awaiting input, so in
   the run above it read `← 4 agents`, because the model had relaunched both
   agents as waited children while the first pair still ran. It reads
   `← for agents` when idle.
2. **Out-of-order `⎿ Done`.** EVRA's transcript is append-only, so a waited
   child's `⎿  Done` lands below any notices that arrived meanwhile.
   Claude Code updates the tool block in place.
3. **Waiting line.** Claude Code prints `✻ Waiting for N background agents to
   finish`. EVRA's runtime has no "wait for background children" primitive
   (the model decides), so there is nothing truthful to print.
4. **Agent identity.** Claude Code shows the agent *type* (`general-purpose`).
   EVRA shows the child agent's *name* (`surveyor`), the identity it has.
5. **Workspace context.** EVRA children run in their own session workspace
   (a PRD isolation rule), so a child could not see the parent's `a.txt`.
   Claude Code subagents share the working directory.
6. **Hub.** EVRA's hub does not background the current session (EVRA's main
   session is already server-side) and lacks rename, pin, find, switch views
   and alt+1.
7. **Colours.** EVRA uses its accent (205) where Claude Code uses blue (94).
   This is deliberate, to keep EVRA's identity.

## Rendering quality and responsiveness

Both are flicker-free under tmux. EVRA's panel updates on a 1.2s poll plus
immediate `subagent.*` stream events. Elapsed time ticks with the spinner.
Fetches are serialized (`loading` guard), so a slow server cannot pile up
requests.
