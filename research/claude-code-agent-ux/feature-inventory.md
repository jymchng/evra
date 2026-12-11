# Claude Code agent feature inventory

Legend: **O** = observed in the running TUI (capture cited). **D** = documented
only (code.claude.com/docs/en/sub-agents, /agent-teams, /how-claude-code-works,
read 2026-12-11). **D!** = documented as experimental or behind a flag.

## A. Discovery and creation

| Feature | Status | Notes |
| --- | --- | --- |
| Built-in `general-purpose` | O | Panel and `/tasks` show the type name `general-purpose` (cc-01, cc-20) |
| Built-in `Explore`, `Plan`, `claude`, `statusline-setup`, `claude-code-guide`, `web-fetch` | D | Explore and Plan exclude Edit/Write; Explore takes a thoroughness level |
| Custom agents: `.claude/agents/` (project) and `~/.claude/agents/` (user), recursive, hot-reloaded | D | Priority: managed > `--agents` > project > user > plugin |
| `/agents` | O | Current versions print a pointer to the two directories and the docs; the old wizard is gone (cc-21) |
| Automatic delegation by `description` | O | The model chose the `Agent` tool from a natural-language request |
| `@"name (agent)"` mention, `claude --agent` | D | |

## B. Configuration (frontmatter)

`name`, `description` (required); `tools`, `disallowedTools`, `model`
(`inherit` or alias), `effort`, `permissionMode`, `maxTurns`, `skills`
(preloaded content), `mcpServers`, `hooks`, `memory` (user/project/local),
`background`, `isolation: worktree`, `color`, `omitClaudeMd`,
`initialPrompt`, `autoCompactWindow`, `experimental.cacheTtl` (D!). All **D**.
None of them appears in the TUI apart from the agent type name and the model
shown in `/tasks` ("done · gpt-6-luna", cc-13).

## C. Spawning and delegation

| Feature | Status | Evidence |
| --- | --- | --- |
| Spawn line `● Agent(<description>)` | O | cc-01, cc-15 |
| Background by default: `⎿  Backgrounded agent (↓ to manage · ctrl+o to expand)` | O | cc-01 |
| Parallel spawns in one message, 2 and 4 agents | O | cc-01, cc-15 |
| Parent stays interactive; waits with `✻ Waiting for N background agents to finish` | O | cc-01 |
| Result return: `› Message from @general-purpose (ctrl+o to expand)` | O | cc-04 |
| Completion notice `● Agent "<desc>" finished · 13s` (green ●) | O | cc-04, cc-17 |
| Failure surfaced in the agent's own report, not as a red state | O | the blocked command in beta (cc-04) and the missing zzz.txt (cc-18) |
| Nested agents: `(+N)` descendant count on a row | D | |
| Fork (`/fork`, `/subtask`) inherits the conversation | D | |

## D. Lifecycle and management

| Feature | Status | Evidence |
| --- | --- | --- |
| Agent panel under the footer: `● main`, `◯ <type>  <desc|activity>  <elapsed> · ↓ <tokens> tokens` | O | cc-01, cc-15 |
| Row label switches to the current activity ("Reading ccstudy directory") | O | cc-17 |
| ↓ focus, ↑/↓ select, enter view, x stop, esc back | O | cc-06, cc-07, cc-08, cc-09 |
| Agent view replaces the transcript; `› From main`; titled rule; `Message @general-purpose…` | O | cc-08 |
| Sending a message resumes the agent: `● Agent "…" was resumed by the user` | O | cc-11 |
| `ctrl+x ctrl+k to stop all agents` | O (hint) | cc-08; the chord was not pressed |
| Completed rows leave the panel immediately; the panel hides when only main remains | O | cc-03, cc-04 |
| Failed or stopped rows linger 30s; `x` clears them | D | |
| `/tasks` sheet: Background, Running/Completed groups, "Earlier in this session (N)" | O | cc-13, cc-19, cc-20 |

## E. Foreground and background

Background is the default (O). Ctrl+B backgrounds a foreground agent (D).
Background permission prompts surface in the main session and name the agent
(D, not triggered).

## F. Context and memory

Fresh context per agent; no parent history; a fork inherits it (D).
Per-agent `memory` directories (D). Resumed agents keep their history (O: the
resumed agent continued its earlier work).

## G. Tools and permissions

`tools`/`disallowedTools` (D). In auto/bypass/acceptEdits main modes, a
subagent inherits the mode and ignores `permissionMode` (D). The auto-mode
classifier blocked `sleep 25 && cat b.txt`, and the agent reported it (O).

## H. Skills and hooks

Preloaded skills, per-agent hooks, `TeammateIdle`/`TaskCreated`/`TaskCompleted`
hooks (D). No TUI surface observed.

## I. Agent Teams (D!)

Flag `CLAUDE_CODE_EXPERIMENTAL_AGENT_TEAMS=1`. Lead plus teammates (each a full
session), a shared task list with claiming and dependencies, a mailbox,
in-process or tmux/iTerm2 split-pane display, panel keys ↑/↓/enter/esc/x,
Ctrl+T for the task list, idle rows collapsing ("2 idle agents"). **Not
observed.**

## J. Agents hub (← for agents)

| Feature | Status | Evidence |
| --- | --- | --- |
| Footer `← for agents` (no other sessions) or `← N agent(s)` | O | cc-22 versus cc-01 |
| ← on an empty prompt backgrounds the session: `∷ Backgrounding after the current tool finishes… · → to stay here` | O | cc-11 |
| Full-screen hub: header `New sessions: <model> · <effort> · <cwd>`, `N awaiting input` | O | cc-22 |
| Groups **Needs input / Working / Completed**, each with a dim explanation when empty | O | cc-22 |
| Current session row `❯ ✻ current session  <dir>  <age>` | O | cc-22 |
| Prompt `describe a task for a new session` | O | cc-22 |
| Footer `auto mode · enter to return · space to reply · ctrl+x to remove · ? for shortcuts` | O | cc-22 |
| `?` sheet: ctrl+r rename, ctrl+s switch views, ctrl+t pin, ctrl+f find, ctrl+j newline, alt+1 open, alt+↑/↓ jump groups, @ mention, ctrl+x stop, esc quit | O | cc-23 |
