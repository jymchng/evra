package main

import (
	"flag"
	"io"
	"os"

	"github.com/jymchng/onlybash/internal/core"
	"github.com/jymchng/onlybash/internal/tui"
)

func init() { subcommands["chat"] = runChat }

// runChat implements `onlybash chat`: it starts the Claude-Code-styled terminal
// client against the configured OnlyBash server.
func runChat(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("onlybash chat", flag.ContinueOnError)
	var cf commonFlags
	addCommon(fs, &cf)
	agent := fs.String("agent", "", "agent id (an ephemeral agent is created when empty)")
	model := fs.String("model", "", "model identifier")
	provider := fs.String("provider", "", "model provider")
	mode := fs.String("mode", string(core.ModeAutonomous), "initial autonomy mode: guided|adaptive|autonomous")
	workspace := fs.String("workspace", "", "workspace path shown in the header")

	code, ok, rest := parseFlags(fs, args, stderr)
	if !ok {
		return code
	}
	if len(rest) > 0 {
		return usageError(stderr, "chat: unexpected arguments: %v", rest)
	}
	autonomy, err := core.ParseAutonomyMode(*mode)
	if err != nil {
		return usageError(stderr, "chat: %v", err)
	}

	ctx, cancel := signalContext()
	defer cancel()
	c := newAPIClient(cf)

	agentID, err := ensureAgent(ctx, c, *agent, *model, *provider, string(autonomy))
	if err != nil {
		return fail(stderr, err)
	}
	effectiveModel := *model
	if effectiveModel == "" {
		effectiveModel = defaultModel()
	}
	ws := *workspace
	if ws == "" {
		ws, _ = os.Getwd()
	}

	opts := tui.Options{
		Client:    c,
		AgentID:   agentID,
		Model:     effectiveModel,
		Mode:      autonomy,
		Workspace: ws,
		Version:   version,
		Plain:     cf.json, // --json forces the plain renderer for scripting
		Out:       stdout,
	}
	// The TUI draws to the terminal directly; stdout is the logical sink for
	// the plain fallback.
	if f, ok := stdout.(*os.File); ok {
		opts.Out = f
	}
	if err := tui.Run(ctx, opts); err != nil {
		return fail(stderr, err)
	}
	return exitOK
}
