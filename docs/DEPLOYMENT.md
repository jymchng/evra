# Deployment

## Single binary

```sh
go build -o evra ./cmd/evra
EVRA_API_ADDR=:8080 EVRA_TRANSPORT=memory ./evra server
```

The server needs no external services in its default configuration: the
in-memory store and in-process fabric are enough for one machine.

## Container

```sh
docker build -f deploy/Dockerfile -t evra:dev .
docker run --rm -p 8080:8080 -v "$PWD/data:/data" \
  -e EVRA_API_KEY="$ANTHROPIC_API_KEY" evra:dev
```

The image is distroless and runs as an unprivileged user. Because the agent
executor shells out, use the `docker` executor only when the container itself has
access to a Docker socket (Docker-out-of-Docker); otherwise use the `local`
executor and constrain network access at the container level.

## Full stack with NATS and PostgreSQL

```sh
cd deploy && docker compose up --build
```

This starts NATS JetStream, PostgreSQL and EVRA wired together. Set
`EVRA_PROVIDER`, `EVRA_MODEL` and `EVRA_API_KEY` in the environment (or a `.env`
file next to the compose file).

## Scaling out

* Use `EVRA_TRANSPORT=nats` so sessions on different machines share one fabric.
* Use `EVRA_DB_URL` so the registry and tasks are durable across restarts.
* Give each machine a stable `EVRA_MACHINE_ID`.
* Point every node at the same NATS cluster and the same PostgreSQL database.
* Sessions heartbeat, so crashed machines drop out of the registry after one
  lease TTL.

## Hardening checklist

1. Set `EVRA_API_TOKEN` and terminate TLS in front of the server.
2. Use `EVRA_EXECUTOR=docker` for untrusted tasks; leave `EVRA_SANDBOX_NETWORK`
   off unless the task needs the network.
3. Set per-agent budgets (`max_runtime`, `max_budget`, `max_tokens`,
   `max_turns`).
4. Keep `EVRA_DATA_DIR` on a volume you back up; it holds transcripts and
   workspaces.
5. Ship logs to a collector: the server emits structured JSON.
