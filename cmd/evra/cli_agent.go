package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/jymchng/evra/internal/client"
	"github.com/jymchng/evra/internal/core"
)

func init() {
	subcommands["agent"] = runAgentCommand
}

func runAgentCommand(args []string, stdout, stderr io.Writer) int {
	g, rest := parseGlobal(args)
	if len(rest) == 0 {
		fmt.Fprintln(stderr, "usage: evra agent <create|list|get|delete> [flags]")
		return 2
	}
	switch rest[0] {
	case "create":
		return agentCreate(g, rest[1:], stdout, stderr)
	case "list", "ls":
		return agentList(g, rest[1:], stdout, stderr)
	case "get", "show":
		return agentGet(g, rest[1:], stdout, stderr)
	case "delete", "rm":
		return agentDelete(g, rest[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "evra agent: unknown subcommand %q\n", rest[0])
		return 2
	}
}

func agentCreate(g globalFlags, args []string, stdout, stderr io.Writer) int {
	fs := flagSet("agent create", stderr)
	name := fs.String("name", "", "agent name (required)")
	description := fs.String("description", "", "human description")
	model := fs.String("model", envOr("EVRA_MODEL", "claude-sonnet-5-5"), "model identifier")
	provider := fs.String("provider", envOr("EVRA_PROVIDER", "anthropic"), "model provider")
	mode := fs.String("mode", "autonomous", "autonomy mode: guided|adaptive|autonomous")
	maxRuntime := fs.Int("max-runtime", 3600, "max runtime in seconds")
	maxBudget := fs.Float64("max-budget", 5.0, "max spend in USD")
	maxTurns := fs.Int("max-turns", 200, "max model turns")
	caps := fs.String("capabilities", "bash,delegation", "comma-separated capabilities")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *name == "" {
		fmt.Fprintln(stderr, "evra agent create: --name is required")
		return 2
	}
	m, err := modeFromFlag(*mode)
	if err != nil {
		fmt.Fprintln(stderr, "evra agent create:", err)
		return 2
	}

	execution := core.DefaultExecutionConfig()
	execution.Mode = m
	execution.MaxRuntimeSec = *maxRuntime
	execution.MaxBudgetUSD = *maxBudget
	execution.MaxTurns = *maxTurns

	agent, err := g.newClient().CreateAgent(context.Background(), client.AgentCreate{
		Name:         *name,
		Description:  *description,
		Model:        *model,
		Provider:     *provider,
		Runtime:      core.RuntimeFreehand,
		Capabilities: splitList(*caps),
		Execution:    execution,
		Sandbox:      core.SandboxConfig{Executor: "local"},
	})
	if err != nil {
		return fail(stderr, err)
	}
	if g.json {
		writeJSONLine(stdout, agent)
		return 0
	}
	fmt.Fprintf(stdout, "created agent %s  %s  mode=%s  max_budget=$%.2f\n",
		agent.ID, agent.Name, agent.Execution.Mode, agent.Execution.MaxBudgetUSD)
	return 0
}

func agentList(g globalFlags, args []string, stdout, stderr io.Writer) int {
	fs := flagSet("agent list", stderr)
	name := fs.String("name", "", "filter by exact name")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	filter := map[string]string{}
	if *name != "" {
		filter["name"] = *name
	}
	agents, err := g.newClient().ListAgents(context.Background(), filter)
	if err != nil {
		return fail(stderr, err)
	}
	if g.json {
		writeJSONLine(stdout, map[string]any{"agents": agents})
		return 0
	}
	if len(agents) == 0 {
		fmt.Fprintln(stdout, "no agents")
		return 0
	}
	printAgents(stdout, agents)
	return 0
}

func agentGet(g globalFlags, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: evra agent get <agent_id>")
		return 2
	}
	agent, err := g.newClient().GetAgent(context.Background(), args[0])
	if err != nil {
		return fail(stderr, err)
	}
	if g.json {
		writeJSONLine(stdout, agent)
		return 0
	}
	printAgents(stdout, []*core.Agent{agent})
	fmt.Fprintf(stdout, "\ndescription: %s\ncapabilities: %v\n",
		orDash(agent.Description), agent.Capabilities)
	return 0
}

func agentDelete(g globalFlags, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: evra agent delete <agent_id>")
		return 2
	}
	if err := g.newClient().DeleteAgent(context.Background(), args[0]); err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintf(stdout, "deleted %s\n", args[0])
	return 0
}

// task helpers shared by the run and task commands.

func writeJSONLine(out io.Writer, v any) {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func splitList(s string) []string {
	if s == "" {
		return nil
	}
	var out []string
	for _, part := range splitComma(s) {
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func splitComma(s string) []string {
	var out []string
	cur := ""
	for _, r := range s {
		if r == ',' {
			out = append(out, trimSpace(cur))
			cur = ""
			continue
		}
		cur += string(r)
	}
	out = append(out, trimSpace(cur))
	return out
}

func trimSpace(s string) string {
	start, end := 0, len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t') {
		end--
	}
	return s[start:end]
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// waitForTerminal polls a task until it reaches a terminal state or the
// deadline expires.
func waitForTerminal(ctx context.Context, c *client.Client, taskID string, deadline time.Duration, onUpdate func(*core.Task)) (*core.Task, error) {
	end := time.Now().Add(deadline)
	last := core.TaskState("")
	for {
		task, err := c.GetTask(ctx, taskID)
		if err != nil {
			return nil, err
		}
		if task.State != last {
			last = task.State
			if onUpdate != nil {
				onUpdate(task)
			}
		}
		if task.State.Terminal() {
			return task, nil
		}
		if time.Now().After(end) {
			return task, fmt.Errorf("timed out waiting for task %s (state %s)", taskID, task.State)
		}
		select {
		case <-ctx.Done():
			return task, ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
}
