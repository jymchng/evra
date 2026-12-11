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
go install github.com/jymchng/onlybash/cmd/onlybash@latest
```

or:

```sh
git clone https://github.com/jymchng/onlybash && cd onlybash && make build
```

Requires Go 1.26+.

## Quick start

```sh
# Start the API server (in-memory store + fabric by default).
export ANTHROPIC_API_KEY=sk-...
onlybash server

# In another shell — define an agent, submit a task, stream its progress.
onlybash agent create --name research-agent --model claude-sonnet-5-5 --mode autonomous
onlybash task submit --agent research-agent "Explain the CAP theorem with a worked example"
onlybash task watch tsk_...
```

Or run a single task without the server:

```sh
onlybash run --model claude-sonnet-5-5 "Summarise README.md in three bullets"
```

Interactive terminal client (Claude-Code-style TUI):

```sh
onlybash chat --agent research-agent
```

## Configuration

Everything is environment-driven; see [.env.example](.env.example). Notable
settings:

| Variable | Default | Notes |
| --- | --- | --- |
| `ONLYBASH_PROVIDER` | `anthropic` | `anthropic`, `openai`, `fake`. |
| `ONLYBASH_MODEL` | `claude-sonnet-5-5` | Passed through to the provider. |
| `ONLYBASH_BASE_URL` | — | Point at any OpenAI-compatible endpoint (vLLM, proxies). |
| `ONLYBASH_TRANSPORT` | `memory` | `nats` enables JetStream-backed fabric. |
| `ONLYBASH_DB_URL` | — | PostgreSQL DSN; omit for in-memory. |
| `ONLYBASH_EXECUTOR` | `local` | `docker` for container isolation. |
| `ONLYBASH_API_TOKEN` | — | Enables bearer auth on `/v1`. |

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
cmd/onlybash          CLI: server, run, chat, agent, task, session
internal/api      HTTP Agent API, SSE, auth, error model
internal/core     Domain model and AMP envelope
internal/fabric   Session registry + transports + routing
internal/runtime  Freehand loop, tools, workspace, meter
internal/sandbox  Local and Docker executors
internal/store    Memory + PostgreSQL persistence
internal/tui      Claude-Code-style terminal client
internal/model    Provider abstraction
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
