# Software Architecture for Intra-Machine and Cross-Machine Agent Session Communication

## 1. Architectural objective

For an Agent API combined with a Freehand harness, use a distributed,
message-driven architecture with two communication domains:

1.  **Intra-machine:** Communication between sessions on the same
    physical or virtual machine.
2.  **Cross-machine:** Communication between sessions on different
    machines, containers, servers, or cloud environments.

The foundational principle:

> An agent session should be an independent execution unit, not a
> process that depends on another session being alive.

A useful working name is **Distributed Agent Session Fabric (DASF)**.

## 2. Overall architecture

The architecture has three communication domains:

  -----------------------------------------------------------------------
  Domain                  Communication           Purpose
  ----------------------- ----------------------- -----------------------
  Session domain          Agents on one machine   Low-latency local
                                                  communication

  Machine domain          Agents across machines  Distributed execution

  Global domain           Agents across clusters  Interoperability
                          or organizations        
  -----------------------------------------------------------------------

Separate the system into:

### Control plane

-   Agent registration.
-   Session discovery.
-   Machine discovery.
-   Scheduling.
-   Authentication and permissions.
-   Health monitoring.
-   Resource allocation.

### Data plane

-   Messages.
-   Task delegation.
-   Execution events.
-   Intermediate results.
-   Artifacts.
-   Streaming responses.

Agent communication should not require the central management service to
be available for every message.

## 3. Intra-machine communication

Suppose one machine runs multiple independent agent sessions.

### A. Unix Domain Sockets

A strong option for lightweight local communication on Linux.

Advantages:

-   Low latency and overhead.
-   Operating-system permissions.
-   Bidirectional communication.
-   Suitable for processes and containers sharing a socket.

Example local socket layout:

``` text
/run/agent-fabric/
    session-a.sock
    session-b.sock
    session-c.sock
    router.sock
```

A local router can provide session discovery and message routing.

### B. Shared memory

Useful for very high-throughput data exchange, such as image processing,
audio/video, and large intermediate datasets.

Instead of transmitting a large payload, an agent can write it to shared
memory and send another agent a reference.

Shared memory adds synchronization, lifecycle, and access-control
complexity. Do not use it for ordinary messages.

### C. Local message broker

Useful for asynchronous communication when a destination session is busy
or temporarily unavailable.

Options:

  Technology      Application
  --------------- ------------------------------------------------------
  NATS            Lightweight messaging and event-driven communication
  Redis Streams   Simple queues and event streams
  ZeroMQ          High-performance process messaging
  RabbitMQ        Reliable task queues and routing

**Recommendation:** Use Unix Domain Sockets for direct local
communication and NATS for asynchronous messaging. For an MVP, local
NATS alone may be simpler.

## 4. Cross-machine communication

For distributed agents, use complementary technologies.

### A. gRPC

Use for direct, strongly typed service communication:

-   Session registration.
-   Health checks.
-   Runtime management.
-   Streaming execution events.
-   Direct session-to-session RPC.
-   Administrative operations.

gRPC offers HTTP/2 transport, Protocol Buffers, typed interfaces, and
bidirectional streaming.

### B. NATS with JetStream

Use as the distributed messaging backbone.

JetStream adds durable messages, consumers, replay, acknowledgements,
and retention policies.

Example subjects:

``` text
agent.session.created
agent.session.status
agent.task.submit
agent.task.progress
agent.task.completed
agent.task.failed
agent.delegation.request
agent.delegation.response
agent.artifact.created
```

Use identity-scoped inbox subjects and authorization rules rather than
trusting subject names as security boundaries.

### C. A2A

Use A2A at the interoperability boundary for independently developed
agents, such as agents built with different model providers or runtimes.

Do not force every internal message through A2A. Use it where
cross-agent interoperability is required; use internal messaging for
runtime-specific communication.

## 5. Agent versus session

Keep these concepts separate.

-   **Agent:** Logical identity, configuration, and capability
    definition.
-   **Session:** A particular running or resumable execution instance.

One agent can have several sessions:

``` text
Agent: Research Agent
|
+---- Session 001 (Machine A)
|
+---- Session 002 (Machine B)
|
+---- Session 003 (Machine C)
```

Each session should have:

-   Unique session ID.
-   Agent ID.
-   Machine ID.
-   Runtime ID.
-   Model configuration.
-   Working directory.
-   Memory reference.
-   Resource budget.
-   Execution status.
-   Communication endpoint.

Example:

``` json
{
  "agent_id": "research-agent",
  "session_id": "session-001",
  "machine_id": "machine-a",
  "runtime": "freehand",
  "status": "running",
  "endpoint": {
    "transport": "nats",
    "subject": "agent.session.session-001.inbox"
  },
  "resources": {
    "max_tokens": 100000,
    "max_runtime": 3600,
    "max_cost": 5.0
  }
}
```

Agent identity should not depend on its current machine address. This
enables restart and migration without changing logical identity.

## 6. Agent Message Protocol (AMP)

Create a common internal message envelope that works over UDS, NATS,
gRPC, or an A2A adapter.

Example:

``` json
{
  "protocol_version": "1.0",
  "message_id": "msg-123456",
  "correlation_id": "task-98765",
  "source": {
    "agent_id": "research-agent",
    "session_id": "session-001",
    "machine_id": "machine-a"
  },
  "destination": {
    "agent_id": "coding-agent",
    "session_id": "session-002",
    "machine_id": "machine-b"
  },
  "message_type": "task.delegation",
  "payload": {
    "task": "Analyze the collected research data",
    "artifact_refs": [
      "artifact://research/results.json"
    ]
  },
  "delivery": {
    "mode": "durable",
    "priority": "normal",
    "expires_at": "2026-12-10T16:00:00Z"
  },
  "timestamp": "2026-12-10T15:00:00Z"
}
```

Suggested message categories:

  Category     Example                      Purpose
  ------------ ---------------------------- -------------------------
  Lifecycle    `session.created`            Session management
  Task         `task.submit`                Task submission
  Delegation   `task.delegate`              Agent collaboration
  Response     `task.result`                Return results
  Events       `task.progress`              Execution updates
  Memory       `memory.updated`             Memory synchronization
  Artifacts    `artifact.created`           Share files and outputs
  Control      `session.pause`              Runtime control
  Health       `session.heartbeat`          Liveness monitoring
  Approval     `action.approval_required`   Human authorization

Use message references for large artifacts rather than embedding entire
documents or datasets.

## 7. Session discovery and routing

Implement a Session Registry with:

1.  Global registry.
2.  Machine-local registry.
3.  Distributed routing service.

Store:

  Field            Description
  ---------------- -------------------------------
  Agent ID         Logical identity
  Session ID       Execution instance
  Machine ID       Host location
  Endpoint         Communication address
  Capabilities     Supported operations
  Status           Running, idle, busy, offline
  Last heartbeat   Last successful health update
  Lease expiry     Registration expiry

Routing flow:

1.  Source agent creates a message.
2.  Local router checks its registry.
3.  If destination is local, route through local IPC.
4.  Otherwise, resolve the destination through the distributed registry.
5.  Route through the cross-machine fabric.
6.  Destination receives and acknowledges the message.

Use leases and heartbeats rather than permanent registrations. A crashed
machine's sessions must eventually be marked unavailable.

## 8. State, memory, and artifacts

Do not synchronize all agent memory continuously.

Distinguish:

  State                     Storage                      Synchronization
  ------------------------- ---------------------------- -----------------
  Working context           Local session storage        Selective
  Persistent agent memory   Database or memory service   On demand
  Task artifacts            Distributed object storage   By reference

For a large dataset, upload it to object storage and send an artifact
reference through the message fabric.

Example:

``` json
{
  "message_type": "artifact.available",
  "artifact": {
    "artifact_id": "dataset-001",
    "uri": "s3://agent-artifacts/dataset-001",
    "content_type": "application/json",
    "size_bytes": 209715200,
    "checksum": "sha256:..."
  }
}
```

**Memory is not the same as operational state.**

An editable transcript is working memory. Task status, permissions,
checkpoints, and artifact references are operational state.
Infrastructure must preserve operational state independently of the
model's editable context.

## 9. Failure recovery

Design for **at-least-once delivery with idempotent processing**, rather
than assuming exactly-once execution.

  Problem               Solution
  --------------------- ---------------------------------------
  Duplicate messages    Idempotency keys
  Machine crash         Durable message queue
  Session crash         Checkpoint and resume
  Network failure       Retry with exponential backoff
  Stale session         Heartbeat and lease expiry
  Lost task ownership   Lease-based task assignment
  Conflicting updates   Versioning and optimistic concurrency
  Incomplete task       Recovery journal

Example checkpoint:

``` json
{
  "session_id": "session-001",
  "task_id": "task-001",
  "checkpoint_id": "checkpoint-015",
  "transcript_ref": "storage://sessions/001/transcript.json",
  "workspace_ref": "storage://sessions/001/workspace.tar",
  "execution_state": "running",
  "last_completed_step": "data_collection",
  "created_at": "2026-12-10T15:30:00Z"
}
```

Restoring a process is not the same as restoring an agent. The model may
need to reconstruct execution from saved context, artifacts, and task
state.

## 10. Security architecture

Each session should have its own identity and permissions.

Requirements:

### Session isolation

-   Separate filesystem workspaces.
-   Separate credentials.
-   Separate execution environments.

### Communication authorization

-   Authenticate and authorize messages.
-   Encrypt cross-machine transport.
-   Do not trust routing subjects as authorization.
-   Scope access to the destination and operation.

### Resource control

-   CPU and memory limits.
-   Token budgets.
-   Execution timeouts.
-   Network restrictions.

### Delegation security

A delegated agent should receive only the permissions and data required
for its task. It must not inherit credentials or privileges merely
because another agent delegated work to it.

## 11. Recommended technology stack

  -----------------------------------------------------------------------
  Component               Technology              Reason
  ----------------------- ----------------------- -----------------------
  Public Agent API        FastAPI                 Lightweight
                                                  asynchronous API

  Local IPC               Unix Domain Sockets     Efficient local
                                                  communication

  Local/cross-machine     NATS JetStream          Unified messaging and
  messaging                                       persistence

  Direct RPC              gRPC                    Typed service
                                                  communication

  Agent interoperability  A2A                     Cross-framework
                                                  communication

  Tool integration        MCP                     External capabilities

  Session registry        PostgreSQL              Durable metadata

  Distributed cache       Redis                   Short-lived
                                                  coordination

  Artifact storage        MinIO / S3              Large files and
                                                  datasets

  Runtime isolation       Docker / containerd     Session isolation

  Resource isolation      Linux cgroups           CPU and memory
                                                  enforcement

  Observability           OpenTelemetry           Distributed tracing

  Deployment              Kubernetes              Multi-machine
                                                  orchestration
  -----------------------------------------------------------------------

For an initial implementation, start with FastAPI, a Python Freehand
runtime, NATS JetStream, PostgreSQL, Docker, and S3-compatible object
storage. Add other components as concrete needs emerge.

## 12. Four communication patterns

  Pattern                  Example                                  Recommended transport
  ------------------------ ---------------------------------------- -----------------------
  Direct messaging         Agent A → Agent B                        UDS / gRPC
  Asynchronous messaging   Agent A queues a task                    NATS JetStream
  Broadcast / pub-sub      Agent announces completion               NATS
  Agent delegation         Research Agent → external Coding Agent   A2A

Expose these through a transport-independent SDK:

``` python
await fabric.send(
    source=session_a,
    destination=session_b,
    payload=message
)
```

The fabric resolves the destination and selects the appropriate
transport. Application code should not need to know where the
destination is physically running.

## 13. Location-transparent agent communication

A useful research direction is to make agent communication independent
of physical location.

For example:

``` python
await fabric.send(
    destination="financial-analysis-agent",
    task="Analyze this investment portfolio"
)
```

The destination could be:

-   A process on the same machine.
-   A container on another machine.
-   A virtual machine in another cloud.
-   A remote agent operated by another organization.

The communication fabric resolves the destination, authenticates the
parties, routes the task, and manages delivery.

This can be called **Location-Transparent Agent Communication**.

## 14. Final architecture

The complete system consists of four subsystems:

  -----------------------------------------------------------------------
  Subsystem                           Responsibility
  ----------------------------------- -----------------------------------
  Freehand Agent Runtime              Autonomous execution within each
                                      session

  Agent Session Fabric                Intra-machine and cross-machine
                                      communication

  Agent API                           External access, lifecycle, and
                                      task management

  Agent Infrastructure                Security, persistence, scheduling,
                                      and resource management
  -----------------------------------------------------------------------

### Core recommendation

Build the Agent Session Fabric first, with:

1.  NATS JetStream as the messaging backbone.
2.  A unified session registry.
3.  A transport-independent SDK.
4.  Durable task and message handling.
5.  Artifact references instead of large message payloads.
6.  Per-session identity and security.

Then integrate the Freehand runtime as the execution engine.

This provides a foundation that works on one machine and can expand to a
distributed cluster without fundamentally redesigning agent
communication.

## 15. Research question

**How can autonomous agent sessions communicate and collaborate across
heterogeneous execution environments while preserving local execution
autonomy, location transparency, fault tolerance, and security?**

This is the central research problem for a Distributed Autonomous Agent
Infrastructure.
