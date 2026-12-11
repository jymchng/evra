# EVRA TUI — visual language

The runtime behaviour documented here is validated against live captures of
Claude Code v2.1.339 in `docs/tui-reference.md` (spinner timing, tool-call
rendering, slash menu) and `evidence/06`–`10`.

The `evra chat` / `evra run` client deliberately mirrors the visual language of
Claude Code's terminal UI, because operators already have muscle memory for it.
Reference captured interactively from Claude Code v2.1.339 running against a
local model via tmux.

## Layout

```
 ▐▛███▛█   EVRA v0.1.0
▝▜██████▀  claude-sonnet-5-5 · autonomous · freehand
 ▝▝   ▝▝   /home/user/project

❯ explain what this repository does

  Thought for 4s, read 1 file

● This repository implements a Freehand agent runtime. The entry point is
  cmd/evra/main.go, which wires the API, fabric and runtime together...

✻ Brewed for 18s · 12.4k tokens · $0.04



────────────────────────────────────────────────────────────────
❯ 
────────────────────────────────────────────────────────────────
  [AUTONOMOUS]
  ⏵⏵ auto mode on (shift+tab to cycle) · ctx 34% · $0.04 · 2 agents
```

## Elements

**Header block.** ASCII logo in the accent colour, product name and version,
then one dim line of session facts (model, mode, runtime, workspace), then a
blank line. In shown once at the top of a session, never repeated.

**User prompt line.** `❯` in the accent colour followed by the submitted text.
The live input box reuses the same glyph.

**Status line above the answer.** Dim, indented two spaces: a verb in the past
tense, elapsed time, and a count of what was done — e.g.
`Thought for 4s, read 1 file`. This is the "what happened" summary.

**Assistant message.** A filled accent bullet `●` at column 0, message text
wrapped to the terminal width with a two-space hanging indent. Tool calls are
rendered inline as a dim line with a `⏺` glyph and the tool name.

**Turn cost line.** Dim summary after the message, with the leading glyph cycling
through a set of playful verbs (`Brewed`, `Pondered`, `Noodled`, `Brewing`,
`Marinating`, `Simmering`, `Cogitating`) followed by elapsed time, token usage
and spend. Keep it quiet: one line, low contrast.

**Input frame.** Two full-width `─` rules bracketing a single prompt line. The
upper rule separates history from input; the lower rule separates input from the
status footer.

**Footer.** Dim, one or two lines:
`⏵⏵ auto mode on (shift+tab to cycle)` plus live facts — context usage, spend,
connected agents. Bracketed mode chip `[AUTONOMOUS]` above it.

## Colour

| Role | Colour |
| --- | --- |
| Accent / brand / `●` / `❯` | bright magenta-pink (`#D77757`-adjacent warm is fine; pick one and keep it) |
| Body text | default foreground |
| Dim meta, timestamps, footer | down-muted grey |
| Success | green |
| Warning / approval | yellow |
| Error | red |
| Tool / thinking | cyan |

Use 256-colour-safe values and honour `NO_COLOR` and non-TTY output (plain text
fallback, no box drawing).

## Interaction

| Key | Action |
| --- | --- |
| `Enter` | Submit input, or run the selected slash command. |
| `Shift+Tab` | Cycle autonomy mode guided → adaptive → autonomous. |
| `Ctrl+C` | Interrupt the running turn; press again to exit. |
| `Ctrl+D` | Exit when input is empty. |
| `Ctrl+L` | Clear the visible transcript (keeps server history). |
| `Esc` | Close the slash menu or help overlay. |
| `↑` / `↓` | Scroll history; navigate the slash menu while it is open. |
| `Tab` | Complete the highlighted slash command. |
| `/` | Open the slash-command menu (filters as you type). |
| `@` | Open the mention menu: agents by name/id, workspace files by path. Enter completes. |
| `?` | Toggle shortcut help. |

## Slash commands

All commands call the real API; none are decorative:

| Command | Action |
| --- | --- |
| `/help` | Show keyboard shortcuts. |
| `/agents` | List registered agents. |
| `/sessions` | List live sessions. |
| `/watch` | Stream events for a task id. |
| `/mode` | Cycle the autonomy mode (same as shift+tab). |
| `/clear` | Clear the visible transcript and restore the header. |
| `/subagents` | List the subagents this session spawned (agent, state, brief). |
| `/quit` | Exit evra. |

## Working-state animation

Measured from the reference (see `docs/tui-reference.md` §9):

* Spinner glyphs `· ✢ ✳ ✶ ✻ ✽` advance every ~150ms with ±100ms jitter; the
  cycle is timer-driven, not a fixed loop.
* The working verb (`Pondering…`, `Brewing…`, `Orbiting…`, …) persists across
  frames and rotates every ~4s.
* A dim `⎿ Tip: …` line rotates under the spinner every ~8s.
* The footer gains `· esc to interrupt` while a turn runs.
* Tool calls render as `● ToolName(arg)` followed by `⎿ result` lines — the
  same accent bullet as assistant messages, because they are part of the
  conversation flow.

Streaming output should append token deltas live under the `●` message, and the
spinner should animate between the status line and the cost summary.

## Non-goals

No writing to stdout when not a TTY, no animated colour gradients, no emoji in
status information. Quiet, dense, scannable.

## Captured reference (verbatim, 120x36)

From Claude Code v2.1.339, local model via `localhost:4000`:

```
 ▐▛███▛█   Claude Code v2.1.339
▝▜██████▀  gpt-6-luna with xhigh effort · API Usage Billing
 ▝▝   ▝▝   /tmp/claude_study

❯ list the files here and explain what you see

  Thought for 15s, listed 1 directory

● Current directory is empty. . means here; .. means parent directory. No files or hidden files present.

✻ Brewed for 18s · done 6:19 PM

────────────────────────────────────────────────────────────────
❯ 
────────────────────────────────────────────────────────────────
  [CAVEMAN]
  ⏵⏵ auto mode on (shift+tab to cycle) · ← 3 agents
```

Mapping to EVRA:

| Claude Code | EVRA |
| --- | --- |
| `Claude Code v2.1.339` | `EVRA v0.1.0` |
| `gpt-6-luna with xhigh effort · API Usage Billing` | `<model> · <mode> · freehand` |
| `Thought for 15s, listed 1 directory` | `<verb> for <n>s, <n> tool calls` |
| `✻ Brewed for 18s · done 6:19 PM` | `✻ Brewed for 18s · 12.4k tokens · $0.04` |
| `[CAVEMAN]` | `[AUTONOMOUS]` |
| `← 3 agents` | `← 3 agents` (connected sessions from the fabric registry) |

Both `✻` and the verb rotate: use the spinner frames
`· ✢ ✳ ✶ ✻ ✽` while running, and settle on `✻` when finished.
