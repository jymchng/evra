# How closely does the EVRA TUI match Claude Code?

Honest assessment. EVRA's terminal client was built against a captured
Claude Code v2.1.339 session (see `docs/tui.md`, which records the reference
verbatim), so the structural language matches by construction; what differs is
where the two products differ in purpose.

## Matches closely

| Element | Claude Code | EVRA |
| --- | --- | --- |
| Logo block | `▐▛███▛█` / `▝▜██████▀` / `▝▝ ▝▝` | same glyphs, same 3-line block |
| Header facts | `model · effort · billing` | `model · mode · freehand` |
| Workspace line | absolute path | absolute path |
| Prompt marker | `❯` | `❯` |
| Assistant marker | `●` | `●` |
| Tool marker | `⏺` | `⏺` |
| Status line | `Thought for 15s, listed 1 directory` | `Thought for 21s, 5 tool calls` |
| Cost line | `✻ Brewed for 18s · done 6:19 PM` | `✻ Brewed for 21s` |
| Verb rotation | Playful (`Brewed`, `Pondered`, `Noodled`, …) | Same verb list |
| Input frame | Two full-width `─` rules | Two full-width `─` rules |
| Footer | `⏵⏵ auto mode on (shift+tab to cycle)` | Identical text |
| Mode chip | `[CAVEMAN]` | `[AUTONOMOUS]` |
| Keys | shift+tab cycle, ctrl+c, ctrl+l, ↑/↓ | Same |

## Real differences

1. **The streaming `task watch` view is plainer than the TUI.** The screenshot
   above came from `evra task submit --wait`, which renders the same *summary*
   language (⏺ / ● / Thought / ✻) but not the framed input box or header — those
   belong to `evra chat` (the full Bubble Tea TUI). This is a deliberate split:
   piped output must stay line-oriented.

2. **No token or cost in the cost line during `task submit --wait`.** The TUI
   shows `✻ Brewed for 21s · 12.4k tokens · $0.04`; the CLI summary shows only
   elapsed time, because it does not fetch the resource snapshot. Easy to add.

3. **No effort slider, model picker, or `← 3 agents` badge.** Claude Code's
   footer is a live control surface; EVRA's is informational.

4. **No syntax-highlighted diffs or file-change previews.** Claude Code renders
   edit diffs inline; EVRA shows `⏺ write main.py` without the content.

5. **Assistant prose is wrapped at a fixed width** rather than the detected
   terminal width in the CLI path.

## Bottom line

At a glance, yes — it reads as Claude Code. The logo, markers, status line, cost
line and footer are deliberately copied, and the captured output above is
visually near-identical in structure. The gaps are all in the *interactive* TUI
surfaces (diff rendering, live control footer, token/cost granularity) rather
than in the core visual grammar.
