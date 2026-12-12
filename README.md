# OnlyBash

Autonomous Agent Infrastructure in Go — an Agent API over a Freehand runtime,
wired together by a distributed session fabric.

> Standardise how agents communicate, but do not standardise how they think or
> execute.

OnlyBash implements three ideas from the agent-harness research papers in
[docs/](docs/):

* **The Agent API** — agents are programmable services with identity,
  discovery, tasks, events, artifacts and approvals (`POST /v1/agents`, …).
* **The Freehand runtime** — a deliberately minimal harness: a short system
  prompt, a general-purpose Bash tool, an editable `transcript.json`, and a
  resource meter. The model chooses its strategy; it is not handed a workflow.
* **The Distributed Agent Session Fabric (DASF)** — location-transparent,
  at-least-once messaging so a session on machine A can delegate to a session on
  machine B without either knowing where the other runs.

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/jymchng/onlybash/main/install.sh | sh
```

The [installer](install.sh) downloads the latest
[release](https://github.com/jymchng/onlybash/releases) for your OS and
architecture, verifies it against `checksums.txt`, and puts `onlybash` in
`~/.local/bin` (set `ONLYBASH_INSTALL_DIR` to change that, `ONLYBASH_VERSION`
to pin a tag). On Windows, download the `.zip` from the releases page. Later:

```sh
onlybash update
```

From source (Go 1.26+):

```sh
go install github.com/jymchng/onlybash/cmd/onlybash@latest
```

## Quick start

From a project directory, sign in once and open a conversation. An existing OnlyBash login works across sessions.

```sh
onlybash auth login chatgpt
onlybash "Explain how this project starts"
```

Bare `onlybash` opens an empty prompt. The per-user daemon starts on demand and keeps conversations available when you close the client. To choose another model, use `/model`. For API-key providers or a local gateway, see the [configuration guide](docs/config-guide.md) and the [questions answered](docs/guides/questions-answered.md).

| What you want to do | Command |
| --- | --- |
| Print the final answer in a script | `git diff --cached \| onlybash -p "Summarize this staged diff"` |
| Continue the latest conversation in this project | `onlybash --continue` |
| Start work in the background | `onlybash --bg -n "release review" "Review the staged diff"` |
| Attach to a session by name | `onlybash attach "release review"` |
| Pick a previous conversation | `onlybash --resume` |
| Open a session in the agents hub | `onlybash agents`, then select a row and press Enter or → |
| Inspect the daemon | `onlybash status` |

Inside a conversation, use `/goal <condition>` to work toward a checkable result. For example, `/goal the README explains how to run tests`. Open `/goal` to see its status or use `/goal clear` to end it. If the provider rate-limits a turn, the goal pauses. Send a message when the provider is available to retry. See the [terminal guide](docs/tui.md#working-with-a-goal).

Scripting the same daemon:

```sh
onlybash agent create --name research-agent --mode autonomous
onlybash task submit --agent research-agent "Explain the CAP theorem with a worked example"
onlybash task watch tsk_...
onlybash run "Summarise README.md in three bullets"
```

Running the API server yourself (for a team, with PostgreSQL or NATS):

```sh
onlybash server --addr :8080         # then: onlybash --server http://host:8080 ...
```

## Configuration

OnlyBash owns `~/.onlybash`. It holds `settings.json`, `auth.json`, the
daemon's lock, key and log, and session workspaces. Settings follow Claude
Code's model:

- **Layers:** user `~/.onlybash/settings.json`, project
  `./.onlybash/settings.json` and `settings.local.json`, and administrator
  `managed-settings.json`. `ONLYBASH_*` environment variables override every
  file.
- **Settings keys:** an `env` block, `apiKeyHelper`, and camelCase keys.
- **Providers are data:** each provider is an entry under `"providers"`. The
  built-ins ship as an [embedded defaults file](internal/config/defaults/providers.json),
  and you add or override providers the same way:

```json
{
  "provider": "gw",
  "model": "gpt-6-luna",
  "providers": {
    "gw": { "api": "openai", "baseUrl": "http://localhost:4000/v1", "apiKeyEnv": "GW_KEY", "discoverModels": true }
  }
}
```

See [docs/configuration.md](docs/configuration.md) for every key, the
provider fields, `onlybash auth` (ChatGPT OAuth and key management) and the
daemon.

## Skills and MCP servers

OnlyBash reads Claude Code's skill and MCP files, so an existing setup works
unchanged: `SKILL.md` skills in `~/.claude/skills`, `.claude/skills` (or
`~/.onlybash/skills`, `.onlybash/skills`), and MCP servers in a project's
`.mcp.json` or in `mcpServers` in your settings.

```sh
onlybash mcp add files npx -y @modelcontextprotocol/server-filesystem .
onlybash mcp add -s user -t http github https://api.githubcopilot.com/mcp/ -H "Authorization: Bearer \${GITHUB_TOKEN}"
onlybash mcp list          # scope and health of every server
onlybash mcp approve db    # a project (.mcp.json) server runs only once approved
onlybash skills            # skills available here
```

In the TUI, `/mcp` and `/skills` show the same, and `/<skill> [args]` runs a
skill. See [docs/skills-and-mcp.md](docs/skills-and-mcp.md).

The agent can also read the web: `web_fetch` (fetch a page and answer a
question about it) and `web_search` (Brave with `BRAVE_API_KEY`, else Bing,
else DuckDuckGo). See [docs/web-tools.md](docs/web-tools.md).

## What it looks like

```
$ onlybash agent create --name research-agent --model claude-sonnet-5-5 --mode autonomous
created agent agt_01J9F...  research-agent   mode=autonomous  max_budget=$5.00

$ onlybash task submit --agent research-agent "Compare MCP and A2A"
task tsk_01J9G...  state=CREATED

$ onlybash task watch tsk_01J9G...
CREATED → ACCEPTED → RUNNING
● turn 1  model.delta streamed
⏺ bash    rg -l "MCP|A2A" docs/
● turn 2  ...
✓ COMPLETED  38.2s · 18.4k tokens · $0.06
```

## Repository layout

```
cmd/onlybash      CLI controllers: TUI, server, auth, config, status/restart/update, agent, task, session
internal/config   Layered settings.json + data-driven providers (defaults/providers.json)
internal/auth     Credential store (auth.json) and ChatGPT OAuth
internal/daemon   Per-user daemon: lock file, control key, on-demand start, idle exit
internal/update   Self-update from GitHub releases (checksum-verified)
internal/api      HTTP Agent API, SSE, auth, error model
internal/core     Domain model and AMP envelope
internal/fabric   Session registry + transports + routing
internal/runtime  Freehand loop, tools, workspace, meter
internal/sandbox  Local and Docker executors
internal/store    Memory + PostgreSQL persistence
internal/tui      Claude-Code-style terminal client
internal/model    Wire protocols: OpenAI-compatible, Anthropic, ChatGPT Codex
docs/             Architecture, API, protocol, TUI specs
```

## Design tenets

1. **Harness as environment, not orchestrator.** Capabilities and feedback, not
   prescribed steps.
2. **Autonomy bounded by infrastructure.** The model chooses what to do; the
   executor, budget and approvals decide what it *may* do.
3. **Memory is the model's; state is the infrastructure's.** Editing a
   transcript can never corrupt task state or recovery.
4. **At-least-once everywhere.** Idempotency keys and compare-and-swap, not
   hope.
5. **Location transparency.** Address an agent, not a socket.

Read [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for the full design, and
[AGENTS.md](AGENTS.md) / [CLAUDE.md](CLAUDE.md) for how to work in this repo.

## Development

```sh
make test     # unit + integration tests
make lint     # go vet + gofmt check
make build    # build ./bin/onlybash
make e2e      # end-to-end suite with a fake model provider
```

## License

Apache-2.0. See [LICENSE](LICENSE).

## Status

The PRD is implemented end to end and released:

* **v0.1.2** — [release](https://github.com/jymchng/onlybash/releases) with binaries
  for linux/darwin/windows on amd64 and arm64.
* All packages pass `go test -race ./...` and the e2e suite
  (`go test -race -tags e2e ./test/e2e/...`).
* CI on `main` verifies, derives the next semantic version from the commits,
  tags it and publishes through goreleaser in one workflow.

Verified against a live model: an autonomous agent created a file through the
sandboxed `bash` tool, verified it, and streamed its progress to the CLI:

```
$ onlybash task submit --agent research-agent --wait "Create hello.txt ..."
  ⏺ bash  printf 'hello from onlybash' > hello.txt && cat hello.txt
  Thought for 3s, 1 tool call

● Created `hello.txt` and verified it contains `hello from onlybash`.

✻ Brewed for 3s
```
