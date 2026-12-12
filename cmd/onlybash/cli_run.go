package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/jymchng/onlybash/internal/client"
	"github.com/jymchng/onlybash/internal/core"
)

func init() { subcommands["run"] = runRun }

// runRun implements `onlybash run`: submit one task, stream it to completion and
// print the final result. It talks to an OnlyBash server over the HTTP API.
func runRun(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("onlybash run", flag.ContinueOnError)
	var cf commonFlags
	addCommon(fs, &cf)
	agent := fs.String("agent", "", "agent id (an ephemeral agent is created when empty)")
	model := fs.String("model", "", "model identifier")
	provider := fs.String("provider", "", "model provider")
	mode := fs.String("mode", string(core.ModeAutonomous), "autonomy mode: guided|adaptive|autonomous")
	idem := fs.String("idempotency-key", "", "idempotency key for safe replay")

	code, ok, rest := parseFlags(fs, args, stderr)
	if !ok {
		return code
	}
	prompt := joinPrompt(rest)
	if prompt == "" {
		return usageError(stderr, "run: a prompt is required")
	}
	autonomy, err := core.ParseAutonomyMode(*mode)
	if err != nil {
		return usageError(stderr, "run: %v", err)
	}

	ctx, cancel := signalContext()
	defer cancel()
	c := newAPIClient(cf)

	agentID, err := ensureAgent(ctx, c, *agent, *model, *provider, string(autonomy))
	if err != nil {
		return fail(stderr, err)
	}
	if *model == "" {
		*model = defaultModel()
	}

	submission := client.TaskSubmit{Input: prompt, Execution: &core.ExecutionConfig{Mode: autonomy}}
	if cf.server == "" {
		if wd, err := os.Getwd(); err == nil {
			submission.Metadata = map[string]string{"project_dir": wd}
		}
	}
	ref, err := c.SubmitTask(ctx, agentID, submission, *idem)
	if err != nil {
		return fail(stderr, err)
	}

	stream, err := c.StreamEvents(ctx, ref.TaskID)
	if err != nil {
		return fail(stderr, err)
	}
	defer stream.Close()

	var tools int
	for {
		ev, serr, done := streamNext(stream)
		if done {
			if serr != nil {
				return fail(stderr, serr)
			}
			return runFinish(ctx, c, ref.TaskID, stdout, stderr, cf.json)
		}
		switch ev.Type {
		case "tool.start":
			tools++
			tool, _ := ev.Data["tool"].(string)
			cmd, _ := ev.Data["command"].(string)
			fmt.Fprintf(stderr, "⏺ %-8s %s\n", tool, truncateRunes(cmd, 100))
		case "model.delta":
			// Streaming deltas are shown as they arrive only on a TTY;
			// piped output receives the final result once.
			if text, ok := ev.Data["text"].(string); ok && newStyle(stdout).enabled {
				fmt.Fprint(stdout, text)
			}
		case "task.failed":
			msg, _ := ev.Data["error"].(string)
			fmt.Fprintf(stderr, "onlybash: task failed: %s\n", msg)
			return exitError
		case "task.cancelled":
			fmt.Fprintln(stderr, "■ cancelled")
			return exitOK
		}
	}
}

// runFinish prints the final result of a one-shot run.
func runFinish(ctx context.Context, c *client.Client, taskID string, stdout, stderr io.Writer, asJSON bool) int {
	res, err := c.Result(ctx, taskID)
	if err != nil {
		return fail(stderr, err)
	}
	if asJSON {
		_ = emitJSON(stdout, res)
		return exitOK
	}
	if newStyle(stdout).enabled && res.Output != "" {
		fmt.Fprintln(stdout)
	}
	if res.Output != "" {
		fmt.Fprintln(stdout, res.Output)
	}
	return exitOK
}
