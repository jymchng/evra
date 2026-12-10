# Paper Summary: Freehand --- The Bitter Lesson Comes to Agent Harnesses

**arXiv:** [2612.02442v1](https://arxiv.org/html/2612.02442v1)

## Central thesis

As AI models become more capable, the best way to build AI agents may be
to give them fewer instructions, fewer specialized tools, and more
control over their own execution.

The paper argues that engineering scaffolding that helps weaker models
can actively limit stronger ones. The authors describe this as a
transition from **crutch to cage**.

## 1. Why agent harnesses matter

An AI agent consists of more than a language model. An agent harness
typically manages:

-   System instructions and behavioral rules.
-   Available tools and how the model can use them.
-   Execution timeouts.
-   Conversation history and context management.
-   Memory and summarization.
-   Interaction with external environments.

The paper questions three common forms of intervention:

  -----------------------------------------------------------------------
  Dimension               Conventional harness    Question raised
  ----------------------- ----------------------- -----------------------
  Strategy                Prescribes workflows    Should the model choose
                                                  its own strategy?

  Execution               Supplies specialized    Should the model decide
                          tools and fixed         how to execute
                          timeouts                commands?

  Memory                  Automatically           Should the model decide
                          summarizes or truncates what information to
                          context                 retain?
  -----------------------------------------------------------------------

A fixed rule can improve average behavior but become harmful when a
capable model could make a better decision using information gathered
during execution.

For example, a fixed short command timeout can force an agent to poll
repeatedly for a computation that needs several minutes. A more capable
agent could choose a longer timeout itself.

## 2. The Freehand approach

The paper introduces **Freehand**, a deliberately minimalist agent
harness built around three ideas.

### Strategy autonomy

Freehand uses a short system prompt that explains the environment,
tools, context management, and resource information. It does not
prescribe a detailed workflow for planning, searching, coding, or
validating.

### Execution autonomy

Instead of exposing many specialized tools, Freehand provides a
general-purpose Bash execution interface. The model can read and modify
files, execute programs, write scripts, automate interfaces, and compose
its own utilities.

The key idea is not merely fewer tools; it is allowing the model to
choose its own level of abstraction.

### Memory autonomy

Freehand exposes conversation history as an editable file
(`transcript.json`). The model can inspect, summarize, prune, and
preserve its context. It can also save intermediate results externally.

A resource meter reports context size, cumulative token consumption,
cost, and elapsed time. Memory management is available when useful, not
forced on every task.

## 3. Experimental evaluation

The paper reports evaluations across five benchmarks:

-   Terminal-Bench 4.
-   Terminal-Bench Science.
-   Agents' Last Exam.
-   OSWorld 2.1.
-   AutomationBench.

It compares Freehand with several established harnesses, including
Codex, Claude Code, Gemini CLI, OpenCode, Pi, DeepSeek Harness, and
mini-swe-agent.

The paper reports the following aggregate figures across ten settings
involving two frontier models:

  Metric                      Freehand   First-party harnesses
  ------------------------- ---------- -----------------------
  Average benchmark score        63.2%                   58.4%
  Average cost per task         \$3.23                  \$6.70
  Average runtime             31.7 min                33.0 min

The headline claims are a 5.1 percentage-point performance improvement
and a 49% reduction in average task cost. The paper also reports
input-token reductions of 44--91% across its settings.

These are the paper's reported results, not independently verified
conclusions.

## 4. Why the authors think it works

The paper identifies three mechanisms:

1.  **Less procedural overhead:** The model does not need to spend
    tokens satisfying prescribed workflows that may not fit the task.
2.  **More efficient tool usage:** A general execution interface can
    replace repeated calls to specialized tools. The model can write
    scripts to batch work.
3.  **Better memory management:** The model can preserve useful
    information and remove bulky intermediate outputs, reducing context
    costs on long tasks.

The paper reports that replacing self-managed context with automatic
compaction left accuracy statistically similar in some experiments but
increased costs on longer benchmarks.

## 5. Capability-dependent scaffolding

One of the paper's most consequential claims is that the preferred
amount of scaffolding depends on model capability.

The reported pattern is:

-   Weaker models often benefit from explicit instructions and
    structured tools.
-   Stronger models can benefit from greater freedom to choose
    strategies and manage execution.

The authors describe this as a transition from **crutch to cage**. They
do not argue that every model should immediately receive a minimal
harness.

## 6. Qualitative examples

The paper describes cases where a capable model can:

-   Batch GUI interactions in scripts rather than making many individual
    tool calls.
-   Choose a longer timeout for a long-running computation.
-   Avoid unintended refusals caused by over-prescriptive system
    instructions.

These examples illustrate how a harness can accidentally constrain
useful behavior.

## 7. Critical assessment

### Strengths

-   Challenges the assumption that more tools and orchestration always
    improve agents.
-   Uses ablation experiments to investigate which harness components
    matter.
-   Evaluates across coding, science, research, GUI, and automation
    tasks.

### Limitations and open questions

-   The experiments cover a limited selection of models and benchmarks.
-   Benchmark performance does not establish production reliability.
-   Unrestricted shell access creates security risks; autonomy must be
    bounded by sandboxing, scoped credentials, and infrastructure-level
    controls.
-   The capability threshold at which scaffolding becomes
    counterproductive is not established universally.
-   Independent replication is important before treating the results as
    settled consensus.

## 8. Broader implications

The paper suggests four shifts:

1.  **Harness as environment, not orchestrator:** Provide capabilities
    and feedback while letting the model choose its strategy.
2.  **General capabilities over excessive specialization:** A capable
    model may construct task-specific tools when needed.
3.  **Memory management as an agent capability:** The model can decide
    what to retain, summarize, or externalize.
4.  **Separate autonomy from security:** The model can control task
    execution while infrastructure enforces permissions and safety
    boundaries.

## 9. Overall interpretation

The paper applies the spirit of Richard Sutton's *Bitter Lesson* to
agent architecture. Rather than encoding ever more human-designed
workflows into the harness, provide general-purpose capabilities and let
capable models discover effective strategies.

Three propositions summarize the argument:

-   Intelligence should determine strategy.
-   General-purpose execution can replace unnecessary specialized
    interfaces.
-   The model should manage its working memory when appropriate.

**Bottom line:** The paper does not establish that the best agent has no
harness. It argues that the best harness may provide powerful
capabilities, observability, and hard security boundaries while avoiding
unnecessary decisions on the model's behalf.
