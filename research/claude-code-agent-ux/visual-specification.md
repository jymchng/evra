# Visual specification

Derived from ANSI captures (`screenshots/*.ansi` and the `-e` captures quoted
in interaction-map.md). Claude Code colours are given as SGR codes. EVRA keeps
its own palette (accent 205, dim 241) and reproduces the *hierarchy*, not
Claude's exact hues.

## 1. Layout (bottom-anchored)

```
<transcript …>                                    ← main, or the viewed agent
✻ Waiting for 2 background agents to finish        ← spinner/status at col 0
──────────────────────────────── <agent title> ─   ← upper rule; title only while viewing
❯ Message @general-purpose…                         ← prompt (placeholder changes)
──────────────────────────────────────────────────
  ⏵⏵ auto mode on (shift+tab to cycle) · … · ← 1 agent · ↓ to manage   ← status OR hint
  ● main                                            ← panel (only with live agents or a viewed agent)
  ◯ general-purpose  Count and list files      12s · ↓ 15.4k tokens
```

EVRA keeps its mode-chip line (`[AUTONOMOUS]`) above the status line, which
is part of its own identity. The panel sits directly under the status line
with no blank line between them, as in the reference.

## 2. Spacing and alignment

* Rows use a two-cell gutter that becomes `❯ ` when selected.
* Name and label are separated by two spaces. The metrics column is
  right-aligned to `width-1`.
* Truncation order: the label truncates first with `…`; the metrics column
  never moves (cc-16 at 70 columns). The status line is ellipsised when
  too long.
* `/tasks` labels pad to a fixed column (about 52 cells in the reference),
  then dim meta.

## 3. Borders

Only horizontal rules: `─` around the prompt, and `▔` as the top edge of the
`/tasks` sheet and EVRA's hub sheet. No boxes and no vertical borders. The
viewed agent's title is embedded in the upper rule: `──── <title> ─`.

## 4. Colours (Claude Code SGR → EVRA)

| Element | Claude Code | EVRA |
| --- | --- | --- |
| Selected row and pointer | 94 bright blue, bold | accent 205, bold |
| Viewed row (`●`) | bold | bold |
| Other rows, hints, meta | 2;37 dim | dim 241 |
| Finished notice `●` | 92 green | green |
| Mode text `⏵⏵ auto mode on` | 93 yellow | dim (EVRA's existing footer) |
| Group headings (`Background`, `Needs input`) | 1 bold | bold |
| Hub current-session `✻` | 38;5;220 | yellow |
| Hub selection | 38;5;153 | accent |
| Failed/stopped (EVRA only; unobserved in CC) | — | red / yellow rows |

## 5. Typography and wording

Lower-case hints, verbatim where observed: `↑/↓ to select`, `enter to view ·
x to stop`, `↑/↓ to select · ctrl+x ctrl+k to stop all agents`, `↓ to
manage`, `/tasks to see subagents`, `esc to stop`, `No tasks currently
running`, `Earlier in this session (N)`, `enter to show · esc to close`,
`describe a task for a new session`, `← for agents`. Headings are title case,
as in the reference ("Background", "Needs input").

## 6. Icons

`●` viewed/main, `◯` other agent, `❯` selection and prompt, `⎿` result
connector, `✔` done, `✻` current session or summary spinner, `›` origin
(`› From main`) and messages. EVRA adds `✗` failed and `■` stopped in
`/tasks`.

## 7. Status indicators

Elapsed time ticks every render. The token count (`↓ 15.4k tokens`) appears
only once known; a fresh row shows `0s` alone.

## 8. Hierarchy

`main` is always first. Nested agents show as a `(+N)` descendant count on
their top-level row (reference: documented), and EVRA indents them in
`/tasks` by depth.

## 9. Progress

The panel label shows the current activity (`Bash(sleep 8; wc -l a.txt)`,
from the child's latest `tool.start`). Inside the agent view, a spinner shows
`Working… (12s · ↓ 3.5k tokens)` with `⎿  <activity>`.

## 10. Animation

The spinner frames are reused from the main turn (`· ✢ ✳ ✶ ✻ ✽`). The panel
itself does not animate; it changes only on data.

## 11-12. Focus and selection

Focus is modal. With the panel focused, the status line is replaced by the
contextual hint and the selected row gets `❯`. Typing any other key returns
focus to the prompt and delivers the key. Selection follows the *task*, not
the row index, so an agent finishing under the cursor keeps its row until
focus leaves (an EVRA refinement against a race seen live).

## 13. Errors

* Claude Code: outcome errors live in the agent's own message; there is no
  red row.
* EVRA: a failed task gets a red row for 30s, a red notice with the error
  head, and `✗ Failed: <error>` in its view. API errors in the hub or view are
  shown inline in red.

## 14. Empty states

The panel is hidden when no agent is live and none is viewed. `/tasks` shows
`No tasks currently running`. Each empty hub group shows its explanation
line.

## 15. Resizing

Everything is laid out per frame from the current width. Body height =
terminal height − (menus + prompt box + footer + panel), so the prompt stays
anchored however many rows the panel has. The panel shows at most six agent
rows plus `… +N more · /tasks to see all`. Tests:
`TestResizeKeepsPromptAnchored`, `TestPanelRowFitsWidthWithLongDescription`,
`TestPanelScalesToManyAgents`.
