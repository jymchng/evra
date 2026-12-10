# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Agent API: agents, sessions, tasks, events (with SSE streaming), artifacts,
  approvals and fabric discovery endpoints.
- Freehand runtime: minimal system prompt, general-purpose Bash tool, editable
  `transcript.json`, resource meter, checkpointing and cancellation.
- Model provider abstraction with Anthropic, OpenAI-compatible and scripted
  fake providers.
- Distributed Agent Session Fabric: AMP envelope, location-transparent routing,
  in-process and NATS JetStream transports, lease-based registry with heartbeats
  and sweeper.
- Persistence: in-memory store and PostgreSQL store behind one interface.
- Sandbox execution: local process and Docker executors with resource limits.
- CLI: `server`, `run`, `chat`, `agent`, `task`, `session` commands.
- Claude-Code-styled terminal client (`evra chat`, `evra run`).
- Documentation: architecture, API, protocol and TUI specifications.

### Documentation

- Architecture, protocol, API, TUI, implementation contract, branching/release,
  deployment, operations, lifecycle and extension guides.
- CI on `dev`/`main` plus tag-driven release workflow publishing cross-compiled
  binaries.
