# Security policy

## Reporting a vulnerability

Email the maintainer privately (see the GitHub profile for `jymchng`) rather
than opening a public issue. Include reproduction steps and the affected
version. You will get an acknowledgement within 72 hours.

## Threat model

OnlyBash executes model-authored shell commands. The security boundary is the
**executor and the budget**, not the prompt:

* The default `local` executor confines commands to a per-session workspace
  directory and rejects path escapes.
* The `docker` executor adds container isolation, resource limits and network
  control. Use it for untrusted tasks.
* Network access inside the sandbox is disabled by default.
* Children created through delegation receive their own scoped agent
  configuration; they do not inherit the parent's credentials.
* Every task state change is recorded as an event for audit.

### Known limitations

* `ONLYBASH_EXECUTOR=local` is process-level isolation only. A determined command
  can reach anything the server user can reach. Do not run untrusted agents with
  the local executor.
* Bearer-token auth is the only built-in authentication. Put OnlyBash behind a real
  identity-aware proxy for multi-tenant deployments.
* Artifacts are references; the server does not provide access control on the
  underlying object store.
