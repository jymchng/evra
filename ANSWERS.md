# Answers

Every question the project owner asks, with the answer given. Newest last.
Rule: see `AGENTS.md` ("Record every question and answer in `ANSWERS.md`").

## 2026-12-12 — "you mean localhost:4000 didnt answer previously."

Yes. Earlier the gateway at `localhost:4000` returned HTTP 429 (rate
limited), so the P27 live check could not run. On 2026-12-12 a hello-world
request through it succeeded, so P27 was marked done and the live
subagent-waiting check was run through it (`evidence/100`).

## 2026-12-12 — "does each onlybash session manages its own socket?"

No. One daemon per user (per `ONLYBASH_HOME`) listens on a random loopback
TCP port; its URL is in `~/.onlybash/daemon.lock` and requests carry the
bearer token in `~/.onlybash/control.key`. Every session is a record inside
that daemon, and all TUIs and CLI commands talk to it over HTTP/SSE.
Different `ONLYBASH_HOME` values get separate daemons. With the in-memory
store the session list is lost when the daemon restarts unless a persistent
store is configured.

## 2026-12-12 — "which means if there are many onlybash sessions then there will be a choked point?"

Partly. The daemon has no global cap on concurrent tasks, and each session's
turns run as separate goroutines, so the daemon itself is rarely the
bottleneck. The real limits are the model provider's rate limits (the 429s
from `localhost:4000`), the machine's CPU and RAM (shells, subagents, MCP
servers), and the single process: if the daemon dies, every session's
running turn stops. A configurable concurrent-task limit with a queue was
offered as a follow-up; it has not been requested.

## 2026-12-12 — "what slash commands, tools do onlybash has now"

Slash commands (dev after `/keybindings`): `/help`, `/model`, `/effort`,
`/compact`, `/autocompact`, `/context`, `/usage` (`/cost`), `/goal`,
`/status`, `/config`, `/permissions` (`/allowed-tools`), `/add-dir`, `/mcp`,
`/memory`, `/skills`, `/init`, `/clear`, `/rename`, `/export`, `/copy [n]`,
`/btw`, `/recap`, `/diff`, `/rewind` (`/checkpoint`, `/undo`), `/resume`
(`/continue`), `/branch` (`/fork`), `/background` (`/bg`), `/theme`,
`/statusline`, `/keybindings`, `/exit` (`/quit`); user-invocable skills appear
in the same menu.

Tools: `bash`, `shell_output`, `kill_shell`, `read`, `write`, `edit`,
`transcript`, `auto_memory`, `task`, `send_message`, `ask_user_question` and
`exit_plan_mode` (only when someone is watching), `skill`, `web_search`,
`web_fetch`, `finish` (guided mode), `structured_output` (`--json-schema`
only), and `mcp__<server>__<tool>` for connected MCP servers.

Source: `internal/tui/slash.go`, `docs/reference.md` ("Slash commands",
"Tools"). Being added next: `/plan`, `/color`, `/doctor`, `/reload-skills`,
`/tasks`.

## 2026-12-12 — "Why typing a task in agents hub then entering the newly created session shows this" (✗ Failed: with no reason)

Two bugs. The hub started (and replied to) sessions with only the autonomy
mode and permission mode, dropping the rest of the conversation's execution
settings (model, effort, budgets) that a normal prompt sends, so the task
could run with the daemon's defaults and fail where a normal prompt works.
And the hub's session record did not carry the task's error, so the opened
view printed "✗ Failed:" with nothing after it. Both are fixed on dev
(`internal/tui/agents_hub.go`, `TestHubFailedSessionShowsReason`); a failure
now shows its reason. The exact error from your run could not be read
(the daemon runs as root), so if it still fails after updating, the message
will now say why.

## 2026-12-12 — "how can one run onlybash with localhost:4000"

The gateway at `localhost:4000` speaks the Anthropic Messages API and serves
`gpt-6-luna`. Two ways, both verified with OnlyBash 0.8.60:

1. Per shell, with environment variables (what every live test used):
   `ANTHROPIC_BASE_URL=http://localhost:4000 ANTHROPIC_MODEL=gpt-6-luna
   ANTHROPIC_AUTH_TOKEN=dummy ONLYBASH_PROVIDER=anthropic onlybash` (the
   gateway accepts any token). The daemon reads the environment when it
   starts, so run `onlybash restart` (with the same variables) if one is
   already running with other settings.
2. Saved in `~/.onlybash/settings.json`:
   `onlybash config set providers.local.api anthropic`,
   `… providers.local.baseUrl http://localhost:4000`,
   `… providers.local.apiKey dummy`, `… providers.local.discoverModels true`,
   `… provider local`, `… model gpt-6-luna`, then `onlybash restart`.

Found while checking: `"auth": "none"` (documented for keyless local
servers) does not work with `"api": "anthropic"`. The daemon logs
"anthropic: api key is required", and tasks fail with only "no model
provider configured". Use a placeholder key until that is fixed.
