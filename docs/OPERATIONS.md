# Operations

## Running

```sh
onlybash server --addr :8080          # API + runtime host
onlybash server --addr :8080 &        # background
```

Configuration is environment-only (see [.env.example](../.env.example)). The
server logs structured JSON to stderr by default; set `ONLYBASH_LOG_FORMAT=text` for
human-readable logs and `ONLYBASH_LOG_LEVEL=debug` when diagnosing.

## Health

`GET /healthz` returns:

```json
{"status":"ok","version":"v0.3.0","components":{"store":"ok","fabric":"ok"}}
```

`status` becomes `degraded` when the store ping fails. Wire this into your
orchestrator's liveness probe. `GET /v1/runtime/info` reports the provider,
runtime and transport actually in use.

## What to watch

| Signal | Where | Meaning |
| --- | --- | --- |
| Task state distribution | `GET /v1/tasks?state=FAILED` | Rising failures usually mean provider errors or budget exhaustion. |
| Event volume | store events / SSE clients | A task spamming `tool.start` may be looping; budgets will stop it. |
| Session count | `GET /v1/sessions?alive=true` | Leaked sessions indicate crashed runtimes or missed heartbeats. |
| Approvals pending | `GET /v1/approvals?state=pending` | Stalled approvals block `WAITING_FOR_APPROVAL` tasks. |
| Spend | `GET /v1/sessions/{id}` `.resources.used_cost` | The meter is authoritative; budgets are enforced against it. |

## Common failure modes

**Task stuck in `RUNNING`.** The runtime process died (server restart, OOM).
Resume it: `POST /v1/tasks/{id}/resume`. The transcript and workspace are under
`$ONLYBASH_DATA_DIR/sessions/<session_id>/`.

**Task fails with `budget exceeded`.** Check `max_budget`, `max_tokens`,
`max_runtime` and `max_turns` in the agent definition. Long benchmark-style
tasks commonly need a larger `max_runtime`.

**`no route to destination`.** The target session's lease expired or it never
registered. Check `GET /v1/fabric/sessions` and the target machine's heartbeat.

**SSE stream ends immediately.** The task was already terminal when the stream
opened; fetch `/result` instead.

**Docker executor errors at startup.** The server cannot reach the Docker
daemon. Either mount the socket, grant the server user access, or switch to
`ONLYBASH_EXECUTOR=local`.

## Backup and restore

Everything durable lives in the store and `$ONLYBASH_DATA_DIR`:

* `agents`, `tasks`, `sessions`, `events`, `artifacts`, `checkpoints`,
  `approvals` — PostgreSQL when `ONLYBASH_DB_URL` is set, in-memory otherwise (lost
  on restart).
* `$ONLYBASH_DATA_DIR/sessions/<id>/{workspace,memory,artifact}` — transcripts and
  file artifacts.

Back up both together. A restore is consistent only if the database snapshot and
the data directory come from the same point in time.

## Cleanup

Closed sessions leave their workspace on disk for inspection. Reclaim space with
a periodic job that removes `$ONLYBASH_DATA_DIR/sessions/<id>` for sessions that are
`stopped` and older than your retention window.
