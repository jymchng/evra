package main

import (
	"flag"
	"fmt"
	"io"

	"github.com/jymchng/onlybash/internal/core"
)

func init() {
	subcommands["rm"] = runRm
}

// runRm is `onlybash rm <id|name>`, after Claude Code's `claude rm`: take a
// finished background session off the `onlybash agents` list. Its
// conversation is kept, so --resume still finds it. A session still working
// is refused: `onlybash stop` ends it first.
func runRm(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("onlybash rm <id|name>", flag.ContinueOnError)
	var cf commonFlags
	addCommon(fs, &cf)
	code, ok, rest := parseFlags(fs, args, stderr)
	if !ok {
		return code
	}
	if len(rest) != 1 {
		return usageError(stderr, "expected one session ID or name")
	}
	ctx, cancel := signalContext()
	defer cancel()
	c := newAPIClient(cf)
	session, err := resolveAttachment(ctx, c, rest[0])
	if err != nil {
		return fail(stderr, err)
	}
	tasks, err := c.ListTasks(ctx, map[string]string{"session_id": session.ID})
	if err != nil {
		return fail(stderr, err)
	}
	for _, t := range tasks {
		if t.SessionID == session.ID && !t.State.Terminal() && t.State != core.TaskCreated {
			return fail(stderr, fmt.Errorf("session %s is still working; stop it with onlybash stop %s, or wait for it to finish", session.ID, session.ID))
		}
	}
	if !session.Background {
		return fail(stderr, fmt.Errorf("session %s is not in the background list", session.ID))
	}
	if err := c.SetSessionBackground(ctx, session.ID, false, ""); err != nil {
		return fail(stderr, err)
	}
	if cf.json {
		if err := emitJSON(stdout, map[string]string{"session_id": session.ID}); err != nil {
			return fail(stderr, err)
		}
		return exitOK
	}
	fmt.Fprintf(stdout, "Removed %s from the list. Its conversation is kept: onlybash --resume %s\n", session.ID, session.ID)
	return exitOK
}
