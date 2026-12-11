# Configuration, providers, sign-in and the daemon

OnlyBash keeps everything that belongs to a user in **`~/.onlybash`**
(`$ONLYBASH_HOME` overrides it):

| Path | What |
| --- | --- |
| `settings.json` | User settings (written by `onlybash config set`). |
| `auth.json` | Stored credentials: API keys and the ChatGPT session (mode 0600). |
| `daemon.lock` | The running per-user daemon: pid, version, URL, start time, who started it. |
| `daemon/control.key` | Bearer token for the daemon (0600). |
| `daemon.log` | The daemon's log (`onlybash logs`). |
| `sessions/` | Session workspaces (the default `dataDir`). |

The design follows Claude Code's `~/.claude` (settings hierarchy, `env`,
`apiKeyHelper`, managed settings, a lock-file-discovered background daemon).

## Settings files

Settings are layered like Claude Code's. From **highest** precedence to lowest:

1. **Environment variables** (`ONLYBASH_*`, see below).
2. **Managed settings**, set by an administrator:
   `/etc/onlybash/managed-settings.json` (Linux),
   `/Library/Application Support/OnlyBash/managed-settings.json` (macOS),
   `C:\ProgramData\OnlyBash\managed-settings.json` (Windows);
   `ONLYBASH_MANAGED_SETTINGS` overrides the path.
3. `./.onlybash/settings.local.json`: personal project settings (do not commit).
4. `./.onlybash/settings.json`: shared project settings (commit it).
5. `~/.onlybash/settings.json`: user settings.
6. **Built-in provider definitions**:
   [`internal/config/defaults/providers.json`](../internal/config/defaults/providers.json),
   embedded in the binary.

Scalars in a higher layer replace lower ones; maps (`env`, `providers`,
`headers`) merge key by key, so a project file can override one provider field
without restating the rest. Unknown keys are rejected with the file's name, so
typos do not pass silently.

```jsonc
{
  "provider": "anthropic",            // the active provider (a key of "providers" or an alias)
  "model": "claude-sonnet-5-5",       // default model for new agents
  "mode": "autonomous",               // TUI start mode: guided | adaptive | autonomous
  "env": {                            // exported to OnlyBash and every command its agents run
    "HTTPS_PROXY": "http://proxy:3128"
  },
  "providers": { /* see below */ },
  "server": "",                       // use this API instead of the per-user daemon
  "apiToken": "",                     // bearer token for "server"
  "daemonIdleMinutes": 60,            // daemon exits after this long unused (-1 = never)
  "maxOutputTokens": 128000,          // cap on each model reply
  "promptCaching": true,              // send prompt-caching hints to providers
  "promptCacheTTL": "5m",             // 5m | 1h, where the provider lets the caller choose
  "autoCompact": true,                // summarise the conversation when it gets large
  "autoCompactTokens": 400000,        // context size that triggers it
  "skillOverrides": { "pdf": "off" },
  "webTools": true,
  "projectWorkspace": true,           // agents work in the folder you started from
  "subagentWorktrees": true,          // each subagent gets its own git worktree                   // web_fetch and web_search (see docs/web-tools.md)  // name-only | user-invocable-only | off (see /skills)
  "mcpServers": {                     // MCP servers (see docs/skills-and-mcp.md)
    "files": { "command": "npx", "args": ["-y", "@modelcontextprotocol/server-filesystem", "."] }
  },
  "enabledMcpjsonServers": ["db"],    // approve project (.mcp.json) servers by name
  "enableAllProjectMcpServers": false,
  "dataDir": "~/.onlybash",
  "executor": "local",                // local | docker | none
  "sandboxImage": "python:3.12-slim",
  "sandboxNetwork": false,
  "transport": "memory",              // memory | nats
  "natsUrl": "nats://127.0.0.1:4222",
  "dbUrl": "",                        // PostgreSQL DSN; empty = in memory
  "apiAddr": ":8080",                 // for `onlybash server`
  "logLevel": "info",
  "logFormat": "json"
}
```

As in Claude Code, `env` never overrides a variable already set in the real
environment.

### Editing from the command line

```sh
onlybash config                      # effective configuration and its sources
onlybash config providers            # every provider, its API, and what it still needs
onlybash config set model gpt-5
onlybash config set env.HTTPS_PROXY http://proxy:3128
onlybash config set providers.openai.discoverModels false
onlybash config unset model
onlybash config path
```

`config set` writes the user file with mode 0600. A value that parses as a
JSON literal (`true`, `5`, `["a","b"]`, `{...}`) is stored as JSON; anything
else is stored as a string.

## Providers are settings

Every provider, built-in or yours, is an entry under `"providers"`. The
built-ins are ordinary entries in the embedded defaults file, so you override
or extend them the same way you define a new one:

```jsonc
{
  "provider": "gw",
  "model": "gpt-6-luna",
  "providers": {
    "gw": {
      "title": "Team gateway",
      "api": "openai",                          // openai | anthropic | codex
      "baseUrl": "http://localhost:4000/v1",
      "apiKeyEnv": "GATEWAY_KEY",               // or "apiKey", "apiKeyHelper", `onlybash auth login gw`
      "headers": { "X-Team": "platform" },
      "discoverModels": true                    // list models from {baseUrl}/models
    },
    "openrouter": { "model": "anthropic/claude-sonnet-5-5" },   // override one built-in field
    "xai": { "disabled": true }                                  // remove a built-in
  }
}
```

| Field | Meaning |
| --- | --- |
| `title` | Display name. |
| `api` | Wire protocol: `openai` (Chat Completions: OpenAI and every compatible server), `anthropic` (Messages), `codex` (ChatGPT subscription). |
| `baseUrl` | API root. OpenAI-style roots include the version (`https://host/v1`, `…/v1beta/openai`) and are used verbatim; Anthropic-style roots do not (`https://api.anthropic.com`). |
| `auth` | `apiKey` (default), `optional`, `none`, or `chatgpt-oauth`. |
| `apiKey` | The key itself. Prefer one of the next three. |
| `apiKeyEnv` | Variable(s) holding the key: a string or a list. |
| `apiKeyHelper` | A shell command that prints the key (cached 5 min), as in Claude Code, e.g. `"op read op://vault/openai/key"`. |
| `authHeader` | Send the key raw in this header instead of `Authorization: Bearer` / `x-api-key` (Azure uses `api-key`). |
| `headers` | Extra request headers. |
| `model` | The provider's default model. |
| `models` | Models `/model` offers when discovery is off or fails. |
| `discoverModels` | Fetch the model list from `{baseUrl}/models` (Codex: the account's catalogue). |
| `aliases` | Other names that select the provider. |
| `local` | A server on this machine; `/model` shows "not running" when it does not answer. |
| `hidden` / `disabled` | Leave out of listings / remove entirely. |

A key is found in this order: `ONLYBASH_API_KEY` (active provider only),
`apiKey`, `apiKeyHelper`, `apiKeyEnv`, then `auth.json`.

Built-in providers: Anthropic, OpenAI, ChatGPT subscription, OpenCode Zen,
Command Code, Google Gemini, xAI, Mistral, DeepSeek, Groq, OpenRouter,
Together, Fireworks, Cerebras, Moonshot, Azure OpenAI, Ollama, LM Studio,
vLLM, llama.cpp, and a generic `openai-compatible`.

### `/model`

`/model` in the TUI lists every provider with its models underneath: providers
that are ready first, each one's live model list (when `discoverModels` is on)
or its `models`. Providers that still need a key or a sign-in are collapsed to
one line saying what they need. Type to filter, Enter to switch. Switching
changes this session's agent (`PATCH /v1/agents/{id}` with `provider` and
`model`); the daemon builds and caches one client per provider.

## Signing in and keys: `onlybash auth`

```sh
onlybash auth                              # what is configured, from where (keys masked)
onlybash auth login chatgpt                # ChatGPT subscription via OAuth
onlybash auth login chatgpt --device-auth  # always use a device code
onlybash auth login openrouter             # store an API key (prompted without echo)
onlybash auth login openrouter --key sk-…  # or pass it / pipe it on stdin
onlybash auth logout openrouter
```

**ChatGPT sign-in** works as the Codex CLI's does. It uses OpenAI's Codex
client and these endpoints:

- **Browser:** on a desktop session, OnlyBash opens `auth.openai.com`, which
  redirects back to `http://localhost:1455/auth/callback` (authorization code
  with PKCE).
- **Device code:** on a headless or SSH machine, or with `--device-auth`, it
  prints a code to enter at `https://auth.openai.com/codex/device` from any
  device.

Requests then go to `chatgpt.com/backend-api/codex/responses` with
`store:false`. The access token refreshes itself; a dead refresh token asks you
to sign in again. Which models you can use depends on your ChatGPT plan;
`/model` lists the account's catalogue.

## The per-user daemon

`onlybash` (the TUI) and every API command (`agent`, `task`, `session`, …)
talk to **one daemon per user**, as Claude Code's do:

- The first client to need it starts `onlybash server --daemon`. A start lock
  makes sure that two clients starting together spawn only one.
- The daemon listens on a random loopback port. It records `pid`, `version`,
  `url`, `startedAt`, `origin` and `spawnedBy` in `~/.onlybash/daemon.lock`;
  clients find it there.
- Every request must carry the control key from `~/.onlybash/daemon/control.key`
  (0600). An agent runs shell commands as you, so other local users must not
  be able to drive it.
- It exits after `daemonIdleMinutes` (default 60) with no client request and
  no running task. An open TUI polls, so it keeps the daemon alive.

```sh
onlybash status     # pid, version, URL, uptime, who started it
onlybash restart    # pick up a new binary, settings or credentials
onlybash stop
onlybash logs
```

Settings and keys are read when the daemon starts, so run `onlybash restart`
after changing them. A ChatGPT session and `auth.json` keys are re-read on use.
With the default in-memory store, sessions do not survive a restart; set
`dbUrl` to keep them.

To use a server elsewhere instead, set `"server"` (or `--server`,
`ONLYBASH_SERVER`) and `"apiToken"`.

## Updating

```sh
onlybash update --check
onlybash update            # downloads the latest release, verifies checksums.txt, replaces the binary, restarts the daemon
```

or re-run the installer:

```sh
curl -fsSL https://raw.githubusercontent.com/jymchng/onlybash/main/install.sh | sh
```

## Context: output cap, prompt caching, compaction

All three are read before every run, so a change reaches a running daemon
without a restart.

**Output cap.** Each reply may use up to `maxOutputTokens` (default
`128000`; `ONLYBASH_MAX_OUTPUT_TOKENS` overrides it, as
`CLAUDE_CODE_MAX_OUTPUT_TOKENS` does in Claude Code). When a model's own
limit is lower, its error names that limit; the request is retried at it,
and later requests to that model use it from the start. Anthropic replies
are streamed, so a long reply is not cut off by a request timeout.

**Prompt caching.** The conversation id is the cache key, and each
provider gets the hints it understands:

| Provider | What is sent |
| --- | --- |
| Anthropic | `cache_control` on the system prompt, the last tool, and the two newest messages (4 breakpoints, as Claude Code does). |
| OpenRouter, OpenCode Zen, Command Code | `cache_control` on the system prompt and the two newest messages' text parts. |
| OpenAI, Azure | `prompt_cache_key`. |
| ChatGPT subscription | `prompt_cache_key`, as the Codex CLI does. |
| xAI | the `x-grok-conv-id` header. |
| Others (Gemini, DeepSeek, Groq, Mistral, local servers…) | nothing: they cache prompt prefixes automatically. |

A provider's `"promptCache"` (`auto` \| `cache_control` \| `key` \| `off`)
overrides that choice, e.g. for a custom gateway. `DISABLE_PROMPT_CACHING=1`
(Claude Code's variable) or `"promptCaching": false` turns caching off;
`promptCacheTTL: "1h"` (or `ONLYBASH_PROMPT_CACHE_TTL`) requests the longer
Anthropic cache. Cache reads and writes are reported in usage and priced
(writes at 1.25x input).

**Compaction.** `/compact [instructions]` summarises the conversation now;
`/autocompact [on|off|<tokens>]` toggles automatic compaction at
`autoCompactTokens` (`ONLYBASH_AUTOCOMPACT_TOKENS`, `off` disables). A
request a provider rejects as too long is compacted and retried either way.

## Skills and MCP servers

`mcpServers`, `enabledMcpjsonServers`, `disabledMcpjsonServers` and
`enableAllProjectMcpServers` use Claude Code's names and format. The approval
keys are ignored in a project's shared `.onlybash/settings.json`, so a
repository cannot approve its own servers. `onlybash mcp …` edits them for
you; `MCP_TIMEOUT` (ms) bounds a server's start-up. Skills need no settings:
see [skills-and-mcp.md](skills-and-mcp.md).

## Environment variables

These override every settings file:
`ONLYBASH_HOME`, `ONLYBASH_PROVIDER`, `ONLYBASH_MODEL`, `ONLYBASH_API_KEY`,
`ONLYBASH_BASE_URL` (a missing `/v1` is added), `ONLYBASH_SERVER`,
`ONLYBASH_API_TOKEN`, `ONLYBASH_MODE`, `ONLYBASH_API_ADDR`,
`ONLYBASH_DATA_DIR`, `ONLYBASH_EXECUTOR`, `ONLYBASH_SANDBOX_IMAGE`,
`ONLYBASH_SANDBOX_NETWORK`, `ONLYBASH_SANDBOX_CPUS`, `ONLYBASH_SANDBOX_MEMORY`,
`ONLYBASH_TRANSPORT`, `ONLYBASH_NATS_URL`, `ONLYBASH_DB_URL`,
`ONLYBASH_LEASE_TTL`, `ONLYBASH_LOG_LEVEL`, `ONLYBASH_LOG_FORMAT`,
`ONLYBASH_MANAGED_SETTINGS`, `ONLYBASH_MAX_OUTPUT_TOKENS`,
`ONLYBASH_AUTOCOMPACT_TOKENS`, `ONLYBASH_PROMPT_CACHE_TTL`,
`ONLYBASH_DISABLE_PROMPT_CACHING` (or `DISABLE_PROMPT_CACHING`).

## Code layout

Each feature is a module with a thin controller over a service that owns its
model:

| Module | Controller | Service and model |
| --- | --- | --- |
| Settings and providers | `cmd/onlybash/cli_config.go` | `internal/config` (`settings.go`, `providers.go`, `defaults/providers.json`) |
| Credentials and ChatGPT OAuth | `cmd/onlybash/cli_auth.go` | `internal/auth` |
| Daemon | `cmd/onlybash/cli_lifecycle.go`, `server.go --daemon` | `internal/daemon` |
| Self-update | `cmd/onlybash/cli_lifecycle.go` | `internal/update` |
| Model catalog | `internal/api/routes_models.go` | `internal/server/models.go` |
| Wire protocols | (none) | `internal/model` (`openai.go`, `anthropic.go`, `codex.go`) |
