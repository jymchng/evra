package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/jymchng/evra/internal/core"
	"github.com/jymchng/evra/internal/tui"
)

func init() {
	subcommands["chat"] = runChatCommand
}

func runChatCommand(args []string, stdout, stderr io.Writer) int {
	g, rest := parseGlobal(args)
	fs := flagSet("chat", stderr)
	agentRef := fs.String("agent", "", "agent id or name (required)")
	model := fs.String("model", "", "model to display in the header")
	mode := fs.String("mode", "autonomous", "autonomy mode: guided|adaptive|autonomous")
	plain := fs.Bool("plain", false, "plain text output (no TUI)")
	if err := fs.Parse(rest); err != nil {
		return 2
	}
	if *agentRef == "" {
		fmt.Fprintln(stderr, "evra chat: --agent is required")
		return 2
	}
	m, err := modeFromFlag(*mode)
	if err != nil {
		fmt.Fprintln(stderr, "evra chat:", err)
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	c := g.newClient()
	id, err := resolveAgent(ctx, c, *agentRef)
	if err != nil {
		return fail(stderr, err)
	}
	wd, _ := os.Getwd()

	return runTUI(ctx, tui.Options{
		Client:    c,
		AgentID:   id,
		Model:     *model,
		Mode:      m,
		Version:   version,
		Workspace: wd,
		Plain:     *plain,
		Out:       stdout,
	}, stderr)
}

// runTUI is separated so tests can substitute it.
var runTUI = func(ctx context.Context, opts tui.Options, stderr io.Writer) int {
	if err := tui.Run(ctx, opts); err != nil {
		fmt.Fprintln(stderr, "evra chat:", err)
		return 1
	}
	return 0
}

var _ = core.ModeAutonomous
