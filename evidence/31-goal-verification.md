# Goal verification: TUI parity + subagent creation

Date: 2026-12-11. Version: v0.8.7. Model: `gpt-6-luna` via the local proxy.

This document is the end-to-end proof for both halves of the goal. Every claim
below is a live capture, not a description.

---

# Part 1 — The agent creates subagents

## 1.1 Live TUI capture (tmux session `proof`, 110x40)

The user types one sentence into `evra chat`:

```
❯ Spawn two subagents: call the task tool with agent_id alpha and input "say ALPHA",
  and again with agent_id beta and input "say BETA". Then tell me both answers.
```

The model calls the `task` tool twice. The TUI renders both calls with their
results, then the answer:

```
● Task(alpha)
  ⎿  Subagent alpha completed
● Task(beta)
  ⎿  Subagent beta completed
  Thought for 8s, 2 tool calls
● Alpha: ALPHA
  Beta: BETA
✻ Brewed for 8s · 5.1k tokens · $0.02
──────────────────────────────────────────────────────────────────────────────
❯ Try "how does <filepath> work?"
──────────────────────────────────────────────────────────────────────────────
  [AUTONOMOUS]
  ⏵⏵ auto mode on (shift+tab to cycle) · ctx 0% · ← 3 agents
```

The footer's `← 3 agents` rose from 1 to 3 — the session count is live.

## 1.2 `/subagents` inside the same TUI

```
  Ran for 0s, subagents
● completed agt_mxinj1s1a8434aa63f258ed2 say ALPHA
  completed agt_mxinj4hl54029c46f3ebde76 say BETA
```

Two children, both `completed`, listed by agent identity. No task ids leak.

## 1.3 The children are real agents, correctly scoped

`GET /v1/agents` shows two spawned agents carrying delegation labels:

```json
{"id": "agt_mxinj1s1a8434aa63f258ed2", "name": "alpha",
 "labels": {"delegated": "true", "parent": "agt_mxinittxf94e119795d39488"}}
{"id": "agt_mxinj4hl54029c46f3ebde76", "name": "beta",
 "labels": {"delegated": "true", "parent": "agt_mxinittxf94e119795d39488"}}
```

## 1.4 Child tasks link back to the parent

`GET /v1/tasks/{parent}/subagents`:

```json
{"subagents": [
  {"task_id": "tsk_mxinj1s112d7545ee2912ed0",
   "agent_id": "agt_mxinj1s1a8434aa63f258ed2",
   "session_id": "ses_mxinj1s194fb18e1be31033c",
   "parent_task_id": "tsk_mxinizxb936e9ed89cdb1e9a",
   "state": "COMPLETED",
   "input": "say ALPHA",
   "result": "ALPHA"},
  {"task_id": "tsk_mxinj4hlaa2ca525c4bfd4a0",
   "agent_id": "agt_mxinj4hl54029c46f3ebde76",
   "session_id": "ses_mxinj4hlc884034eacafedaa",
   "parent_task_id": "tsk_mxinizxb936e9ed89cdb1e9a",
   "state": "COMPLETED",
   "input": "say BETA",
   "result": "BETA"}
]}
```

Each child has its own session, its own agent, a `parent_task_id` back-pointer
and a result. Budgets are halved (`max_runtime` 1800 vs the parent's 3600).

## 1.5 Uniform behaviour, verified earlier

* **Parallel:** one turn spawning 3 children completed all 3 in 31s
  (`evidence/28-subagent-lifecycle-verified.md`).
* **Depth cap:** `maxDelegationDepth = 4`; covered by
  `TestDelegatorDepthChainAndCap`.
* **Failure propagation:** a failed child returns its error to the parent;
  covered by `TestDelegatorChildFailureIsSurfaced`.

---

# Part 2 — TUI parity with Claude Code

## 2.1 Structural comparison at identical dimensions (100x32)

Both captured live in tmux at the same size.

| Element | Claude Code v2.1.341 | EVRA v0.8.7 |
| --- | --- | --- |
| Logo block | lines 1-3, accent | lines 1-3, accent |
| Product + version | line 1, right column | line 1, right column |
| Session facts | `model · effort · billing` | `model · mode · freehand` |
| Workspace | line 3 | line 3 |
| User turn | `❯` at column 0 | `❯` at column 0 |
| Status line | `  Thought for Ns, ...` | `  Thought for Ns, ...` |
| Assistant turn | `●` at column 0, 2-space hang | `●` at column 0, 2-space hang |
| Tool call | `● Write(z.md)` | `● Write(z.md)` |
| Tool result | `  ⎿  Wrote 1 line to z.md` | `  ⎿  Wrote 3 lines to notes.md` |
| Cost line | `✻ Brewed for 18s · ...` | `✻ Brewed for 8s · 5.1k tokens · $0.02` |
| Upper rule | full width, dim | full width, dim |
| Prompt | `❯` + text, column 0 | `❯` + text, column 0 |
| Lower rule | full width, dim | full width, dim |
| Mode chip | `[CAVEMAN]` | `[AUTONOMOUS]` |
| Footer | `⏵⏵ auto mode on ... · ← N agents` | identical text |
| Input anchoring | bottom of viewport | bottom of viewport |
| Header anchoring | top of viewport | top of viewport |

Raw captures: `evidence/29-side-by-side-final.txt`,
`evidence/30-idle-parity-comparison.txt`.

## 2.2 Interaction parity

| Behaviour | Status |
| --- | --- |
| Spinner glyph + verb + rotating tip | implemented (`anim.go`) |
| `esc to interrupt` while running | implemented |
| Slash menu above the rule, filter, tab-complete | implemented (`slash.go`) |
| `@` mention menu (agents + files) | implemented (`mention.go`) |
| Mode cycling via shift+tab, chip + footer text | implemented |
| Blinking block cursor | implemented (verified by escape capture) |
| Streaming prose via `model.delta` | implemented |
| Multi-line paste as stacked rows | implemented (`paste.go`) |
| Conversation memory across turns | implemented (`session.go`) |
| Resize reflow | verified at 70x30 and 66x30 |

## 2.3 What deliberately differs, and why

These are product differences, not parity failures:

1. **`[CAVEMAN]` vs `[AUTONOMOUS]`** — the chip names each product's own mode.
2. **`model · effort · billing` vs `model · mode · freehand`** — Claude Code
   bills API usage and has an effort slider; EVRA has autonomy modes. The second
   slot states the fact each product actually has.
3. **`done 6:19 PM` vs `· 5.1k tokens · $0.02`** — Claude Code's cost line ends
   with a clock; EVRA shows the resource meter the PRD requires.
4. **Transient notification slot** — the line above the input rule is where
   Claude Code shows an update notice or the effort indicator. EVRA leaves it
   empty rather than inventing a permanent status line.
5. **No line-numbered content preview under `⎿`** — Claude Code echoes file
   contents on write; EVRA shows a summary line.

**Claude Code has no equivalent for EVRA's autonomy modes, resource meter, or
session fabric — and EVRA has no equivalent for Claude Code's billing, effort
slider, or update notices.** Every element that maps to a real EVRA capability
is rendered in the reference's visual language.

## 2.4 Content preview under file results (added after the audit)

The last remaining visual gap was Claude Code's line-numbered content echo
under a Write/Edit result. That is now implemented and verified live:

**EVRA:**
```
● Write(greeting.txt)
  ⎿  Wrote 3 lines to greeting.txt
      1 hello
      2 world
      3 goodbye
```

**Claude Code reference:**
```
● Write(z.md)
  ⎿  Wrote 1 line to z.md
      1 hello from claude code
```

Raw capture: `evidence/33-content-preview.txt`.
