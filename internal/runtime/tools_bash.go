package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jymchng/onlybash/internal/model"
	"github.com/jymchng/onlybash/internal/sandbox"
)

// bashArgs is the documented argument object for the bash tool.
type bashArgs struct {
	Command        string `json:"command"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty"`
	Background     bool   `json:"background,omitempty"`
}

func (e *EngineImpl) bashTool(cfg *Config, ws *Workspace) tool {
	def := defaultTimeout(cfg)
	return tool{
		schema: model.ToolSchema{
			Name:        "bash",
			Description: "Run a shell command in the session workspace and return its exit code, stdout, stderr and duration.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"command": stringSchema("Shell command line, executed with /bin/sh -c."),
					"timeout_seconds": map[string]any{
						"type":        "integer",
						"description": fmt.Sprintf("Optional wall-clock limit for this command. Defaults to %s.", formatSeconds(def)),
					},
					"background": map[string]any{
						"type":        "boolean",
						"description": "Detach the command and return immediately with a process id instead of waiting for output.",
					},
				},
				"required": []string{"command"},
			},
		},
		exec: func(ctx context.Context, raw json.RawMessage) toolResult {
			var args bashArgs
			if err := decodeArgs(raw, &args); err != nil {
				return errorResult("%v", err)
			}
			if args.Command == "" {
				return errorResult("command is required")
			}
			if cfg.Executor == nil {
				return errorResult("no shell executor is configured for this run")
			}
			timeout := def
			if args.TimeoutSeconds < 0 {
				return errorResult("timeout_seconds must not be negative")
			}
			if args.TimeoutSeconds > 0 {
				timeout = time.Duration(args.TimeoutSeconds) * time.Second
			}
			networkAllowed := cfg.Agent == nil || cfg.Agent.Sandbox.Network
			if requiresApproval(e.approvalPolicy(cfg), commandSensitive(args.Command, networkAllowed, ws.Workspace)) {
				if err := e.gate(ctx, cfg, "bash", args.Command); err != nil {
					return errorResult("action denied: %v. You may choose a different approach.", err)
				}
			}
			req := sandbox.ExecRequest{
				Command:    args.Command,
				Dir:        ws.Workspace,
				Timeout:    timeout,
				MaxOutput:  int64(e.toolOutputBudget(cfg) * 4),
				Background: args.Background,
			}
			res, err := cfg.Executor.Exec(ctx, req)
			if err != nil {
				if errors.Is(err, sandbox.ErrDenied) {
					return errorResult("command denied by sandbox: %v", err)
				}
				if ctx.Err() != nil {
					return errorResult("command interrupted: %v", ctx.Err())
				}
				return errorResult("command could not be run: %v", err)
			}
			if res == nil {
				res = &sandbox.ExecResult{}
			}
			return bashResult(res, e.toolOutputBudget(cfg))
		},
	}
}

func bashResult(res *sandbox.ExecResult, maxOut int) toolResult {
	stdout, outOmitted := truncateOutput(res.Stdout, maxOut, "stdout")
	stderr, errOmitted := truncateOutput(res.Stderr, maxOut, "stderr")
	data := map[string]any{
		"exit_code":        res.ExitCode,
		"stdout":           stdout,
		"stderr":           stderr,
		"duration_ms":      res.Duration.Milliseconds(),
		"timed_out":        res.TimedOut,
		"output_truncated": outOmitted > 0 || errOmitted > 0 || res.Truncated,
	}
	if outOmitted > 0 {
		data["stdout_bytes_omitted"] = outOmitted
	}
	if errOmitted > 0 {
		data["stderr_bytes_omitted"] = errOmitted
	}
	if res.PID > 0 {
		data["pid"] = res.PID
		data["background"] = true
	}
	r := toolResult{Data: data}
	if res.TimedOut {
		return toolResult{Data: data, IsError: true}
	}
	return r
}

// approvalPolicy returns the effective policy: the task's execution config
// first, then the agent's, then "sensitive".
func (e *EngineImpl) approvalPolicy(cfg *Config) string {
	if p := cfg.Execution.ApprovalPolicy; p != "" {
		return p
	}
	if cfg.Agent != nil && cfg.Agent.Execution.ApprovalPolicy != "" {
		return cfg.Agent.Execution.ApprovalPolicy
	}
	if cfg.Task != nil && cfg.Task.Execution.ApprovalPolicy != "" {
		return cfg.Task.Execution.ApprovalPolicy
	}
	return "sensitive"
}
