# EVRA TUI — visual language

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
| `Enter` | Submit input (when not empty). |
| `Shift+Tab` | Cycle autonomy mode guided → adaptive → autonomous. |
| `Ctrl+C` | Interrupt the running turn; press again to exit. |
| `Ctrl+D` | Exit when input is empty. |
| `Ctrl+L` | Clear the visible transcript (keeps server history). |
| `Esc` | Close an overlay (approval, help). |
| `↑` / `↓` | Scroll history. |
| `?` | Toggle shortcut help. |

Streaming output should append token deltas live under the `●` message, and the
spinner should animate between the status line and the cost summary.

## Non-goals

No writing to stdout when not a TTY, no animated colour gradients, no emoji in
status information. Quiet, dense, scannable.
