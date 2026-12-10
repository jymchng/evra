package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/jymchng/evra/internal/client"
	"github.com/jymchng/evra/internal/core"
)

// globalFlags are common to every client subcommand.
type globalFlags struct {
	server string
	token  string
	json   bool
}

// parseGlobal extracts flags that may appear anywhere in args, returning the
// remaining arguments.
func parseGlobal(args []string) (globalFlags, []string) {
	g := globalFlags{
		server: envOr("EVRA_CLI_SERVER", "http://localhost:8080"),
		token:  os.Getenv("EVRA_API_TOKEN"),
	}
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--server" && i+1 < len(args):
			g.server = args[i+1]
			i++
		case strings.HasPrefix(a, "--server="):
			g.server = strings.TrimPrefix(a, "--server=")
		case a == "--token" && i+1 < len(args):
			g.token = args[i+1]
			i++
		case strings.HasPrefix(a, "--token="):
			g.token = strings.TrimPrefix(a, "--token=")
		case a == "--json":
			g.json = true
		default:
			rest = append(rest, a)
		}
	}
	return g, rest
}

// newClient builds a client from parsed flags.
func (g globalFlags) newClient() *client.Client {
	opts := []client.Option{}
	if g.token != "" {
		opts = append(opts, client.WithToken(g.token))
	}
	return client.New(g.server, opts...)
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// flagSet builds a flag set that writes usage to stderr.
func flagSet(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return fs
}

// fail prints an error and returns exit code 1.
func fail(stderr io.Writer, err error) int {
	fmt.Fprintln(stderr, "evra:", err)
	return 1
}

// printAgents renders an agent table.
func printAgents(out io.Writer, agents []*core.Agent) {
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tNAME\tMODEL\tMODE\tBUDGET\tVERSION")
	for _, a := range agents {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t$%.2f\t%d\n",
			shortID(a.ID), a.Name, a.Model, a.Execution.Mode, a.Execution.MaxBudgetUSD, a.Version)
	}
	_ = tw.Flush()
}

// printTasks renders a task table.
func printTasks(out io.Writer, tasks []*core.Task) {
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tAGENT\tSTATE\tCREATED\tINPUT")
	for _, t := range tasks {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n",
			shortID(t.ID), shortID(t.AgentID), t.State,
			t.CreatedAt.Format("15:04:05"), truncate(t.Input, 60))
	}
	_ = tw.Flush()
}

// printSessions renders a session table.
func printSessions(out io.Writer, sessions []*core.Session) {
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tAGENT\tSTATUS\tMACHINE\tCOST\tLEASE")
	for _, s := range sessions {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t$%.2f\t%s\n",
			shortID(s.ID), shortID(s.AgentID), s.Status, s.MachineID,
			s.Resources.UsedCost, timeUntil(s.LeaseExpiry))
	}
	_ = tw.Flush()
}

func shortID(id string) string {
	if len(id) <= 16 {
		return id
	}
	return id[:16] + "…"
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func timeUntil(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	d := time.Until(t)
	if d <= 0 {
		return "expired"
	}
	return d.Round(time.Second).String()
}

// modeFromFlag validates an autonomy mode flag.
func modeFromFlag(s string) (core.AutonomyMode, error) {
	if s == "" {
		return core.ModeAutonomous, nil
	}
	return core.ParseAutonomyMode(s)
}
