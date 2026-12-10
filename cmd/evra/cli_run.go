package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/jymchng/evra/internal/client"
	"github.com/jymchng/evra/internal/core"
)

func init() {
	subcommands["run"] = runRunCommand
}

// runRunCommand submits one task and waits for the result. When --server is
// unreachable and a provider API key is configured, it falls back to an
// in-process server so `evra run "..."` works with zero setup.
func runRunCommand(args []string, stdout, stderr io.Writer) int {
	g, rest := parseGlobal(args)
	fs := flagSet("run", stderr)
	agentRef := fs.String("agent", "", "agent id or name (default: create/use one named 'default')")
	model := fs.String("model", envOr("EVRA_MODEL", "claude-sonnet-5-5"), "model identifier")
	timeout := fs.Duration("timeout", 30*time.Minute, "overall timeout")
	local := fs.Bool("local", false, "run against an in-process server instead of a remote one")
	if err := fs.Parse(rest); err != nil {
		return 2
	}
	input := strings.Join(fs.Args(), " ")
	if input == "" {
		fmt.Fprintln(stderr, `usage: evra run "your task"`)
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()

	if *local {
		return runLocal(ctx, *model, input, stdout, stderr)
	}

	c := g.newClient()
	agentID, err := ensureAgent(ctx, c, *agentRef, *model)
	if err != nil {
		return fail(stderr, err)
	}
	ref, err := c.SubmitTask(ctx, agentID, client.TaskSubmit{Input: input}, "")
	if err != nil {
		return fail(stderr, err)
	}
	if g.json {
		writeJSONLine(stdout, ref)
	}
	return watchTask(ctx, g, c, ref.TaskID, stdout, stderr, *timeout)
}

// ensureAgent resolves an agent reference, creating a default agent when none
// is specified and the named agent does not exist.
func ensureAgent(ctx context.Context, c *client.Client, ref, model string) (string, error) {
	if ref != "" {
		return resolveAgent(ctx, c, ref)
	}
	agents, err := c.ListAgents(ctx, map[string]string{"name": "default"})
	if err != nil {
		return "", err
	}
	if len(agents) > 0 {
		return agents[0].ID, nil
	}
	execution := core.DefaultExecutionConfig()
	agent, err := c.CreateAgent(ctx, client.AgentCreate{
		Name:      "default",
		Model:     model,
		Runtime:   core.RuntimeFreehand,
		Execution: execution,
		Sandbox:   core.SandboxConfig{Executor: "local"},
	})
	if err != nil {
		return "", err
	}
	return agent.ID, nil
}
