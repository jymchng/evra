package main

import (
	"context"
	"fmt"
	"io"

	"github.com/jymchng/evra/internal/core"
)

func init() {
	subcommands["session"] = runSessionCommand
}

func runSessionCommand(args []string, stdout, stderr io.Writer) int {
	g, rest := parseGlobal(args)
	if len(rest) == 0 {
		fmt.Fprintln(stderr, "usage: evra session <create|list|get|close|transcript|checkpoints> [flags]")
		return 2
	}
	switch rest[0] {
	case "create":
		if len(rest) < 2 {
			fmt.Fprintln(stderr, "usage: evra session create <agent_id>")
			return 2
		}
		sess, err := g.newClient().CreateSession(context.Background(), rest[1])
		if err != nil {
			return fail(stderr, err)
		}
		if g.json {
			writeJSONLine(stdout, sess)
			return 0
		}
		fmt.Fprintf(stdout, "session %s  agent=%s  status=%s\n", sess.ID, sess.AgentID, sess.Status)
		return 0

	case "list", "ls":
		fs := flagSet("session list", stderr)
		agentID := fs.String("agent", "", "filter by agent")
		alive := fs.Bool("alive", false, "only live sessions")
		if err := fs.Parse(rest[1:]); err != nil {
			return 2
		}
		filter := map[string]string{}
		if *agentID != "" {
			filter["agent_id"] = *agentID
		}
		if *alive {
			filter["alive"] = "true"
		}
		sessions, err := g.newClient().ListSessions(context.Background(), filter)
		if err != nil {
			return fail(stderr, err)
		}
		if g.json {
			writeJSONLine(stdout, map[string]any{"sessions": sessions})
			return 0
		}
		if len(sessions) == 0 {
			fmt.Fprintln(stdout, "no sessions")
			return 0
		}
		printSessions(stdout, sessions)
		return 0

	case "get", "show":
		if len(rest) < 2 {
			fmt.Fprintln(stderr, "usage: evra session get <session_id>")
			return 2
		}
		sess, err := g.newClient().GetSession(context.Background(), rest[1])
		if err != nil {
			return fail(stderr, err)
		}
		if g.json {
			writeJSONLine(stdout, sess)
			return 0
		}
		printSessions(stdout, []*core.Session{sess})
		return 0

	case "close":
		if len(rest) < 2 {
			fmt.Fprintln(stderr, "usage: evra session close <session_id>")
			return 2
		}
		if err := g.newClient().CloseSession(context.Background(), rest[1]); err != nil {
			return fail(stderr, err)
		}
		fmt.Fprintf(stdout, "closed %s\n", rest[1])
		return 0

	case "transcript":
		if len(rest) < 2 {
			fmt.Fprintln(stderr, "usage: evra session transcript <session_id>")
			return 2
		}
		tr, err := g.newClient().Transcript(context.Background(), rest[1])
		if err != nil {
			return fail(stderr, err)
		}
		writeJSONLine(stdout, tr)
		return 0

	case "checkpoints":
		if len(rest) < 2 {
			fmt.Fprintln(stderr, "usage: evra session checkpoints <session_id>")
			return 2
		}
		cps, err := g.newClient().Checkpoints(context.Background(), rest[1])
		if err != nil {
			return fail(stderr, err)
		}
		if g.json {
			writeJSONLine(stdout, map[string]any{"checkpoints": cps})
			return 0
		}
		for _, cp := range cps {
			fmt.Fprintf(stdout, "%s  turn=%d  state=%s  at=%s\n",
				cp.ID, cp.Turn, cp.ExecutionState, cp.CreatedAt.Format("2006-01-02 15:04:05"))
		}
		return 0

	default:
		fmt.Fprintf(stderr, "evra session: unknown subcommand %q\n", rest[0])
		return 2
	}
}
