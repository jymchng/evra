# OnlyBash progress: the Claude Code feature set

The target: a coding harness with few tools, Claude Code's slash commands,
permission modes and prompts. ✅ done · 🚧 in progress · ⏳ queued.
Requirement ids refer to [REQUIREMENTS.md](REQUIREMENTS.md).

Work order: ~~SendMessage~~ → ~~permission modes~~ → /background, /rename,
/export → memory → system prompt, prompts, tool and parameter
descriptions.

## Tools

| Tool | Status | Notes |
|---|---|---|
| Skills | ✅ | `skill` tool, `/skills` panel (P2, T16) |
| MCPs | ✅ | external MCP tools, `/mcp` panel (P11) |
| Bash (backgrounded and run now) | ✅ | `run_in_background`, ctrl+b, BashOutput, KillShell, footer count (T18) |
| Subagent / Agent | ✅ | `task`; parallel calls, `run_in_background`, task notifications, git worktrees (P17, P18) |
| AskUserQuestion | ✅ | `ask_user_question` with Claude Code's dialog (P10) |
| ExitPlanMode | ✅ | `exit_plan_mode`: in plan mode the agent presents its plan for approval (P21) |
| SendMessage | ✅ | `send_message`: own subagents, the parent, other sessions on this machine; busy recipients get it before their next step, idle ones start a turn; remote sessions later (P12) |
| WebSearch | ✅ | Brave (`BRAVE_API_KEY`) → Bing → DuckDuckGo; see `docs/web-tools.md` |
| WebFetch | ✅ | HTML to text, 15-minute cache, prompt answered by the agent's model |

## Slash commands

| Command | Status |
|---|---|
| /autocompact | ✅ |
| /compact | ✅ |
| /model | ✅ |
| /status | ✅ |
| /clear | ✅ |
| /exit | ✅ |
| /skills | ✅ |
| /mcp | ✅ |
| /usage | ✅ |
| /goal | ✅ |
| /background | ⏳ same as ← (T24) |
| /rename | ⏳ renames the session (T24) |
| /export | ⏳ conversation as .txt (T24) |

## Permission modes (shift+tab cycles) — P14

| Mode | Status |
|---|---|
| auto mode on | ✅ risky actions refused with a reason |
| bypass permissions on | ✅ only with `--dangerously-skip-permissions` |
| manual mode on | ✅ permission prompt before edits, commands that change things, web, MCP |
| accept edits on | ✅ edits and mkdir/touch/cp/mv run; other commands ask |
| plan mode on | ✅ read-only; `exit_plan_mode` asks to approve the plan |

The modes are enforced by the runtime (P21), not only shown in the footer;
subagents inherit the parent's mode. Evidence: `evidence/64-*`, `65-*`.

## Prompts and context

| Item | Status | Notes |
|---|---|---|
| System prompt | ⏳ | P16; modelled on Claude Code's structure, in original wording |
| Prompts | ⏳ | P16 |
| Tool descriptions | 🚧 | new tools (web, task, bash background) written Claude Code style; the rest P16 |
| Tool parameter descriptions | 🚧 | as above |
| Compaction | ✅ | `/compact` |
| Autocompaction | ✅ | `/autocompact`, threshold in settings |
| Memory | ⏳ | P20: ONLYBASH.md / CLAUDE.md / AGENTS.md loaded into the prompt, `/memory`, auto memory |

## Also done in this stretch

- Agents work in the folder the TUI was started in (they used to work in an
  empty session folder) (P19).
- Subagents each get a git worktree; unchanged ones are removed (P18).

## Known issues

- Bing results follow the server's location; set `BRAVE_API_KEY` for good
  search results.
- The model sometimes backgrounds subagents it was told to wait for, then
  spawns another agent to fetch their results; to be fixed with the prompt
  work (P16).
