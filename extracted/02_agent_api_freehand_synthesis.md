# Autonomous Agent API: Combining Agent Interoperability with the Freehand Harness

## 1. The central idea

Build an **Agent API** that exposes autonomous agents as programmable
services, while using the **Freehand philosophy** to give each agent
substantial freedom over how it executes tasks.

The two concepts address complementary problems:

-   **Agent API:** How agents are created, accessed, discovered,
    connected, and coordinated.
-   **Freehand harness:** How an individual agent reasons, executes,
    manages resources, and controls its working environment.

The guiding principle is:

> Standardize how agents communicate, but do not unnecessarily
> standardize how they think or execute.

A useful working name for the resulting platform is **Autonomous Agent
Infrastructure (AAI)**.

## 2. What each concept contributes

  ---------------------------------------------------------------------------------
  Dimension         Agent API         Freehand harness    Combined system
  ----------------- ----------------- ------------------- -------------------------
  Identity          Agent identity    Not central         Programmable agent
                    and discovery                         identity

  Intelligence      Connects to       Model-directed      Model controls task
                    models            strategy            execution

  Tools             Exposes external  General-purpose     Dynamically selected
                    capabilities      execution           capabilities

  Execution         Task submission   Self-directed       Autonomous runtime
                    and orchestration execution           

  Memory            State and         Self-managed        Agent-controlled working
                    conversation      context             memory
                    management                            

  Collaboration     Agent-to-agent    Independent task    Autonomous delegation
                    communication     solving             

  Security          API               Environment-level   Infrastructure-enforced
                    authentication    restrictions        security
                    and permissions                       

  Observability     API monitoring    Resource meter      Unified cost and
                                                          execution monitoring
  ---------------------------------------------------------------------------------

The API is the external management and communication layer. The runtime
is the autonomous execution layer.

## 3. Three-layer architecture

### Layer 1: Agent API

The external interface for developers, applications, businesses, and
other agents. It handles:

-   Agent registration and discovery.
-   Task creation and submission.
-   Execution status and result retrieval.
-   Permissions.
-   Delegation.
-   Progress and event streaming.

It defines the contract between the outside world and an agent, not the
agent's internal workflow.

### Layer 2: Freehand runtime

Each agent receives:

1.  A model.
2.  A minimal system prompt.
3.  A general-purpose execution environment.
4.  Approved external capabilities.
5.  Editable working context.
6.  A resource meter.

The model decides which steps to take, which tools to use, whether to
write scripts, how to manage context, when to delegate, and when the
task is complete.

### Layer 3: Infrastructure

The infrastructure enforces:

-   Sandboxed execution.
-   Filesystem and network permissions.
-   Scoped credentials.
-   CPU and memory limits.
-   Token and monetary budgets.
-   Audit logging.
-   Task persistence and recovery.

**The agent controls its execution strategy; the infrastructure controls
its security boundaries.**

## 4. Example end-to-end task

A user asks: "Research the AI agent market, identify the major
competitors, compare their products, and prepare a market research
report."

A possible lifecycle:

1.  Agent API receives the task.
2.  Registry identifies an appropriate agent.
3.  Freehand runtime initializes the session.
4.  Model develops its own research strategy.
5.  Execution environment performs searches, analysis, and data
    processing.
6.  Runtime manages context and resources.
7.  A2A may be used to delegate subtasks.
8.  Agent integrates and validates findings.
9.  Agent API returns the report.

The model is not forced to follow a fixed Search → Summarize → Compare →
Write workflow.

## 5. Proposed API groups

### A. Agent management

``` http
POST   /v1/agents
GET    /v1/agents
GET    /v1/agents/{agent_id}
PATCH  /v1/agents/{agent_id}
DELETE /v1/agents/{agent_id}
```

Example agent definition:

``` json
{
  "name": "research-agent",
  "description": "Autonomous research agent",
  "model": "frontier-model",
  "runtime": "freehand",
  "capabilities": [
    "web_search",
    "code_execution",
    "document_analysis"
  ],
  "execution": {
    "mode": "autonomous",
    "max_runtime": 3600,
    "max_budget": 5.00
  }
}
```

This defines identity and boundaries, not a problem-solving workflow.

### B. Task execution

``` http
POST   /v1/agents/{agent_id}/tasks
GET    /v1/tasks/{task_id}
GET    /v1/tasks/{task_id}/events
GET    /v1/tasks/{task_id}/result
POST   /v1/tasks/{task_id}/cancel
POST   /v1/tasks/{task_id}/resume
```

Support asynchronous tasks, persistent identifiers, progress events,
cancellation, and recovery.

Possible states:

``` text
CREATED → ACCEPTED → RUNNING
                       |
                       +→ WAITING_FOR_APPROVAL
                       |
                       +→ WAITING_FOR_AGENT
                       |
                       +→ RECOVERING
                       |
                       +→ COMPLETED / FAILED / CANCELLED
```

### C. Capability API

Expose a small set of general-purpose capabilities:

-   Shell execution.
-   Filesystem access.
-   Restricted network access.
-   Browser interaction.
-   MCP tool discovery and invocation.
-   Agent discovery.
-   Artifact storage.

Capability discovery must not imply unrestricted access. Authorization
remains mandatory.

### D. Memory API

Distinguish:

  Memory type         Purpose
  ------------------- --------------------------------------------
  Working memory      Current task context and reasoning history
  Persistent memory   Information retained across tasks
  External memory     Files, databases, documents, artifacts

The agent may inspect, summarize, prune, preserve, and retrieve working
information. Infrastructure checkpoints must be maintained independently
so that editing a transcript cannot destroy essential operational state.

### E. Agent delegation

Use A2A where appropriate so agents can discover other agents, delegate
tasks, monitor execution, and receive results without knowing another
agent's internal model or runtime.

### F. Governance API

Enforce sandboxing, restricted network access, workspace-only
filesystems, scoped credentials, runtime and token limits, cost budgets,
and approvals for sensitive actions.

## 6. The defining innovation: Self-directed execution

Traditional architecture:

``` text
Developer defines workflow
          ↓
Agent follows workflow
          ↓
Framework executes tools
          ↓
Framework manages context
```

Proposed architecture:

``` text
Developer defines task and constraints
          ↓
Agent receives capabilities
          ↓
Agent develops strategy
          ↓
Agent executes independently
          ↓
Agent manages working memory
          ↓
Agent evaluates progress
          ↓
Agent completes or delegates
```

The developer defines the desired outcome and permitted boundaries
rather than the precise sequence of operations.

## 7. Three autonomy modes

  -----------------------------------------------------------------------
  Mode                    Characteristics         Suitable for
  ----------------------- ----------------------- -----------------------
  Guided                  Predefined tools,       Smaller models and
                          instructions, workflows predictable tasks

  Adaptive                Model chooses workflows General-purpose agents
                          and tools within        
                          constraints             

  Autonomous              Model controls          Capable models and
                          execution, memory, and  complex tasks
                          delegation              
  -----------------------------------------------------------------------

The same external Agent API can support all three modes. Runtime
selection can depend on model capability, task complexity, risk, and
available resources.

## 8. Suggested technology stack

  Component             Candidate technology
  --------------------- ----------------------------------
  API gateway           FastAPI
  Agent runtime         Custom Freehand-inspired runtime
  Model integration     OpenAI, Anthropic, Gemini APIs
  Execution isolation   Docker or equivalent sandbox
  Tool integration      MCP
  Agent communication   A2A
  Persistent state      PostgreSQL
  Working memory        Filesystem / JSON
  Artifact storage      S3-compatible storage
  Event streaming       NATS or Redis Streams
  Observability         OpenTelemetry
  Deployment            Kubernetes, when needed

These are implementation options, not mandatory dependencies. Keep the
initial runtime small.

## 9. Research and engineering opportunities

1.  **Capability-adaptive Agent API:** Adjust scaffolding and
    abstraction according to model capability.
2.  **Self-managed runtime:** Let agents control timeouts, background
    processes, context, and checkpoints within limits.
3.  **Universal Agent API:** Explore a common programming interface over
    model APIs, MCP, and A2A.
4.  **Agent delegation API:** Standardize discovery, delegation,
    intermediate results, and verification.
5.  **Secure autonomous execution:** Maximize task freedom while
    enforcing security at the infrastructure level.

## 10. Evaluation

Compare three architectures:

  -----------------------------------------------------------------------
  Architecture                        Design philosophy
  ----------------------------------- -----------------------------------
  Traditional Agent API               Predefined tools and workflows

  Protocol-based Agent API            MCP and A2A interoperability

  Autonomous Agent API                General-purpose execution and
                                      model-directed orchestration
  -----------------------------------------------------------------------

Measure task completion, cost, latency, tool-call efficiency, recovery,
delegation efficiency, security, and performance across model capability
levels.

## 11. Proposed research thesis

**"From Agent Orchestration to Agent Autonomy: A Capability-Adaptive API
and Runtime Architecture for Distributed AI Agents."**

Core hypothesis:

> Future agent infrastructure should standardize agent identity,
> communication, execution boundaries, and interoperability while
> minimizing constraints on internal reasoning, tool selection, memory
> management, and task execution.

The opportunity is larger than another multi-agent framework: it is
infrastructure for an ecosystem of autonomous, interoperable agents.
