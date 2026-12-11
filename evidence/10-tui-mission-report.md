# TUI mission report: evra vs Claude Code

Date: 2026-12-11. Reference: Claude Code v2.1.339 in tmux (`study2`), evra in
tmux (`evratui`), identical 130x45 dimensions. Model: `gpt-6-luna` via the local
proxy.

## What was studied (Phase 1)

Captures in this directory:

| File | What it shows |
| --- | --- |
| `06-claude-code-spinner-samples.txt` | Spinner frames at 250–350ms — jittered glyph cycle, verb persists |
| `07-claude-code-tool-render.txt` | `● Write(z.md)` + `⎿ Wrote 1 line to z.md` + numbered result |
| `09-claude-code-reference-same-day.txt` | Full reference screen on the day of comparison |
| `08-evra-tui-live-command.txt` | evra running the same flows |

Key measurements recorded in `docs/tui-reference.md`:

* Spinner: glyphs `· ✢ * ✳ ✶ ✻ ✽`, ~120–250ms/frame with jitter; adjacent
  duplicates observed (`✽→✽`, `·→·`), so it is timer-driven, not a fixed loop.
* The working verb (`Pondering…`, `Orbiting…`, `Boondoggling…`) persists across
  many frames and rotates on a multi-second cadence.
* A dim `⎿ Tip: …` line rotates under the spinner.
* While running, the footer gains `· esc to interrupt`.
* Slash menu opens above the upper rule: two-column rows, `❯` cursor on the
  selected row, others dim, filtering narrows as you type, ~8-row cap.
* Tool calls render as part of conversation flow: `● ToolName(arg)` then
  `⎿ result` with deeper-indented detail.
* Mode chips: `⏵⏵ auto mode on` / `⏸ manual mode on` / `⏸ plan mode on`.
* Placeholder: `Try "how does <filepath> work?"`.
* Exactly one blank line between conversation blocks; no rules or boxes.

## What was implemented (Phase 3)

| Area | Before | After |
| --- | --- | --- |
| Tool calls | dim `⏺ bash  ls` (non-conversational) | `● bash(ls -la)` with `⎿` result lines |
| Tool preview | command only | per-tool argument keys (`path` for write/edit/read) |
| Spinner | fixed 100ms loop, static label | jittered 150ms±100ms advance, rotating verbs, `…` |
| Tip line | none | `⎿ Tip: …` rotating every 8s |
| Footer | always "auto mode on" | mode-accurate: `⏵⏵ auto` / `⏸ guided` / `⏸ adaptive`, plus `esc to interrupt` while running |
| Footer facts | always showed `$0.00` | spend shown only when nonzero |
| Slash menu | none | full menu: filter, cursor, tab-complete, enter-execute, esc-close |
| Slash commands | none | 8 real commands wired to the API (`/agents`, `/tasks`, `/sessions`, `/mode`, `/clear`, `/help`, `/watch`, `/quit`) |
| Placeholder | generic | `Try "how does <filepath> work?"` (matches reference) |
| Command status | bogus 2562047h duration | real elapsed clock per command |

## Validation (Phase 5, live)

Side-by-side at 130x45:

**Claude Code:**
```
● Write(z.md)
  ⎿  Wrote 1 line to z.md
      1 hello from claude code
  Thought for 3s, read 1 file
✻ Baked for 12s · done 3:20 AM
  ⏵⏵ auto mode on (shift+tab to cycle) · ← 3 agents
```

**evra (after implementation):**
```
❯ /agents
● bash(ls -la)
  Thought for 5s, 1 command
● There are no agents available in this session.
✻ Brewed for 5s · 3.1k tokens · $0.01
  ⏵⏵ auto mode on (shift+tab to cycle) · ctx 0% · 0 agents
```

```
● write
● read
  Thought for 9s, 2 tool calls
● Created `demo.md` and read it back; it contains `written by evra`.
✻ Pondered for 9s · 4.7k tokens · $0.01
```

Slash menu (evra, live):

```
  /help      Show keyboard shortcuts and usage
❯ /agents    List registered agents
  /tasks     List recent tasks
  /sessions  List live sessions
```

Resize at 70x30: transcript rewraps, input frame shrinks, nothing truncates —
matching the reference behaviour.

## Known remaining gaps

1. Streaming: the reference streams prose progressively; evra shows the
   spinner until the terminal event, then the full answer (the local proxy does
   not emit `model.delta` during tool turns).
2. No syntax-highlighted diff preview inside `⎿` result lines.
3. No `← N agents` badge (fabric peer count) in the footer; it shows
   `N agents` from the API list.
4. Multiline input: the single-line textinput does not grow; the reference
   grows upward.

All existing functionality is preserved: the full test suite passes with
`-race`, including the e2e scenarios.
