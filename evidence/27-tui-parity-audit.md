# TUI parity audit (2026-12-11, v0.6.1+)

Side-by-side against a captured Claude Code v2.1.339 session at 120x40.

## Fixed this pass

| Issue | Before | After |
| --- | --- | --- |
| Input position | directly under the header | bottom-anchored: header lines 1–3, input lines 34–36 of 40 |
| Tool call label | `● bash(ls -la)` lowercase | `● Bash(ls -la)` capitalised |
| Tool results | none shown | `⎿  Command completed`, `⎿  Wrote 3 lines to notes.md` |

Live capture (`26-evra-tool-rendering-final.txt`):

```
❯ Create a file named notes.md with three lines, then list the directory. Be brief.
● Write(notes.md)
  ⎿  Wrote 3 lines to notes.md
● Bash(ls -la)
  ⎿  Command completed
  Thought for 6s, 2 tool calls
● Created `notes.md` with three lines. Directory contents: `artifact/`, `memory/`, `notes.md`.
✻ Brewed for 6s · 5.2k tokens · $0.02
```

Reference (`07-claude-code-tool-render.txt`):

```
● Write(z.md)
  ⎿  Wrote 1 line to z.md
      1 hello from claude code
  Thought for 3s, read 1 file
```

## Still differing (known, documented)

- Claude Code shows a line-numbered content preview under `⎿` for file writes;
  evra shows the summary only.
- Claude Code's cost line ends with `· done <time>`; evra ends with tokens and
  spend.

Both are presentation-only and map to no missing evra capability.
