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
	"github.com/jymchng/evra/internal/tui"
)

func init() {
	subcommands["task"] = runTaskCommand
}

func runTaskCommand(args []string, stdout, stderr io.Writer) int {
	g, rest := parseGlobal(args)
	if len(rest) == 0 {
		fmt.Fprintln(stderr, "usage: evra task <submit|list|get|watch|cancel|result> [flags]")
		return 2
	}
	switch rest[0] {
	case "submit":
		return taskSubmit(g, rest[1:], stdout, stderr)
	case "list", "ls":
		return taskList(g, rest[1:], stdout, stderr)
	case "get", "show":
		return taskGet(g, rest[1:], stdout, stderr)
	case "watch":
		return taskWatch(g, rest[1:], stdout, stderr)
	case "cancel":
		return taskCancel(g, rest[1:], stdout, stderr)
	case "result":
		return taskResult(g, rest[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "evra task: unknown subcommand %q\n", rest[0])
		return 2
	}
}

func taskSubmit(g globalFlags, args []string, stdout, stderr io.Writer) int {
	fs := flagSet("task submit", stderr)
	agentID := fs.String("agent", "", "agent id or name (required)")
	idemKey := fs.String("idempotency-key", "", "idempotency key for safe replay")
	wait := fs.Bool("wait", false, "wait for the task to finish and print the result")
	timeout := fs.Duration("timeout", 30*time.Minute, "how long to wait with --wait")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	input := strings.Join(fs.Args(), " ")
	if *agentID == "" || input == "" {
		fmt.Fprintln(stderr, "usage: evra task submit --agent <id> \"<input>\"")
		return 2
	}

	c := g.newClient()
	ctx := context.Background()
	resolved, err := resolveAgent(ctx, c, *agentID)
	if err != nil {
		return fail(stderr, err)
	}
	ref, err := c.SubmitTask(ctx, resolved, client.TaskSubmit{Input: input}, *idemKey)
	if err != nil {
		return fail(stderr, err)
	}
	if g.json {
		writeJSONLine(stdout, ref)
	} else {
		fmt.Fprintf(stdout, "task %s  state=%s\n", ref.TaskID, ref.State)
	}
	if !*wait {
		return 0
	}
	return watchTask(ctx, g, c, ref.TaskID, stdout, stderr, *timeout)
}

func taskList(g globalFlags, args []string, stdout, stderr io.Writer) int {
	fs := flagSet("task list", stderr)
	agentID := fs.String("agent", "", "filter by agent")
	state := fs.String("state", "", "filter by state")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	filter := map[string]string{}
	if *agentID != "" {
		filter["agent_id"] = *agentID
	}
	if *state != "" {
		filter["state"] = *state
	}
	tasks, err := g.newClient().ListTasks(context.Background(), filter)
	if err != nil {
		return fail(stderr, err)
	}
	if g.json {
		writeJSONLine(stdout, map[string]any{"tasks": tasks})
		return 0
	}
	if len(tasks) == 0 {
		fmt.Fprintln(stdout, "no tasks")
		return 0
	}
	printTasks(stdout, tasks)
	return 0
}

func taskGet(g globalFlags, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: evra task get <task_id>")
		return 2
	}
	task, err := g.newClient().GetTask(context.Background(), args[0])
	if err != nil {
		return fail(stderr, err)
	}
	if g.json {
		writeJSONLine(stdout, task)
		return 0
	}
	printTasks(stdout, []*core.Task{task})
	if task.Error != "" {
		fmt.Fprintf(stdout, "\nerror: %s\n", task.Error)
	}
	if task.Result != "" {
		fmt.Fprintf(stdout, "\n%s\n", task.Result)
	}
	return 0
}

func taskWatch(g globalFlags, args []string, stdout, stderr io.Writer) int {
	fs := flagSet("task watch", stderr)
	timeout := fs.Duration("timeout", 30*time.Minute, "how long to watch")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if len(fs.Args()) == 0 {
		fmt.Fprintln(stderr, "usage: evra task watch <task_id>")
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return watchTask(ctx, g, g.newClient(), fs.Args()[0], stdout, stderr, *timeout)
}

func taskCancel(g globalFlags, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: evra task cancel <task_id>")
		return 2
	}
	if err := g.newClient().CancelTask(context.Background(), args[0]); err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintf(stdout, "cancel requested for %s\n", args[0])
	return 0
}

func taskResult(g globalFlags, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: evra task result <task_id>")
		return 2
	}
	res, err := g.newClient().Result(context.Background(), args[0])
	if err != nil {
		return fail(stderr, err)
	}
	if g.json {
		writeJSONLine(stdout, res)
		return 0
	}
	fmt.Fprintln(stdout, res.Output)
	return 0
}

// watchTask streams events until the task finishes.
func watchTask(ctx context.Context, g globalFlags, c *client.Client, taskID string, stdout, stderr io.Writer, timeout time.Duration) int {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	stream, err := c.StreamEvents(ctx, taskID)
	if err != nil {
		return fail(stderr, err)
	}
	defer stream.Close()

	plain := true
	opts := tui.Options{Plain: plain, Out: stdout, Mode: core.ModeAutonomous}
	start := time.Now()
	var tools int

	for ev := range stream.Events {
		if g.json {
			writeJSONLine(stdout, ev)
			continue
		}
		switch ev.Type {
		case "tool.start":
			tools++
			tool, _ := ev.Data["tool"].(string)
			cmd, _ := ev.Data["command"].(string)
			if cmd != "" {
				fmt.Fprintf(stdout, "⏺ %s  %s\n", tool, truncate(cmd, 100))
			} else {
				fmt.Fprintf(stdout, "⏺ %s\n", tool)
			}
		case "task.completed":
			output, _ := ev.Data["output"].(string)
			tokens, _ := ev.Data["tokens"].(float64)
			cost, _ := ev.Data["cost_usd"].(float64)
			fmt.Fprint(stdout, tui.RenderStatus(opts, "Thought", time.Since(start), tools))
			if output != "" {
				fmt.Fprint(stdout, tui.RenderAssistant(opts, output, 100))
			}
			fmt.Fprint(stdout, tui.RenderCost(opts, tui.CostVerbs[0], time.Since(start), int64(tokens), cost))
			return 0
		case "task.failed":
			msg, _ := ev.Data["error"].(string)
			fmt.Fprintf(stderr, "✗ task failed: %s\n", msg)
			return 1
		case "task.cancelled":
			fmt.Fprintln(stdout, "■ task cancelled")
			return 0
		}
	}
	if err := streamError(stream); err != nil {
		return fail(stderr, err)
	}
	return 0
}

func streamError(s *client.EventStream) error {
	select {
	case err, ok := <-s.Errs:
		if ok {
			return err
		}
	default:
	}
	return nil
}

// resolveAgent accepts an agent ID or a unique name.
func resolveAgent(ctx context.Context, c *client.Client, ref string) (string, error) {
	if a, err := c.GetAgent(ctx, ref); err == nil {
		return a.ID, nil
	}
	agents, err := c.ListAgents(ctx, map[string]string{"name": ref})
	if err != nil {
		return "", err
	}
	switch len(agents) {
	case 0:
		return "", fmt.Errorf("agent %q not found", ref)
	case 1:
		return agents[0].ID, nil
	default:
		return "", fmt.Errorf("agent name %q is ambiguous (%d matches); use the id", ref, len(agents))
	}
}
