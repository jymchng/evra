package main

import (
	"fmt"
	"io"
	"strings"
)

// runCLI is the CLI dispatcher. It returns a process exit code:
// 0 success, 1 runtime error, 2 usage error.
func runCLI(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage())
		return 2
	}
	// Global flags may appear before the subcommand; move them after so each
	// subcommand's parser sees them.
	args = hoistGlobalFlags(args)
	cmd, rest := args[0], args[1:]

	switch cmd {
	case "help", "-h", "--help":
		fmt.Fprintln(stdout, usage())
		return 0
	case "version", "--version", "-v":
		fmt.Fprintln(stdout, buildInfo())
		return 0
	case "server":
		if serverEntrypoint == nil {
			fmt.Fprintln(stderr, "evra server: not linked")
			return 1
		}
		return serverEntrypoint(rest)
	default:
		if fn, ok := subcommands[cmd]; ok {
			return fn(rest, stdout, stderr)
		}
		fmt.Fprintf(stderr, "evra: unknown command %q\n\n%s\n", cmd, usage())
		return 2
	}
}

// hoistGlobalFlags moves --server/--token/--json (with their values) to the end
// of the argument list without disturbing the subcommand in position 0.
func hoistGlobalFlags(args []string) []string {
	var globals, rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--server" || a == "--token":
			globals = append(globals, a)
			if i+1 < len(args) {
				globals = append(globals, args[i+1])
				i++
			}
		case strings.HasPrefix(a, "--server=") || strings.HasPrefix(a, "--token=") || a == "--json":
			globals = append(globals, a)
		default:
			rest = append(rest, a)
		}
	}
	if len(rest) == 0 {
		return args
	}
	return append(rest, globals...)
}

// subcommands is populated by the cli_*.go files.
var subcommands = map[string]func([]string, io.Writer, io.Writer) int{}

func usage() string {
	var b strings.Builder
	b.WriteString(`evra — autonomous agent infrastructure

Usage:
  evra <command> [flags] [args]

Commands:
  server     Run the Agent API server
  run        Run a single task and print the result
  chat       Interactive terminal client
  agent      Manage agents (create, list, get, delete)
  task       Manage tasks (submit, get, list, watch, cancel, result)
  session    Manage sessions (create, list, get, close, transcript)
  version    Print build information
  help       Show this help

Global flags:
  --server URL   API base URL (default http://localhost:8080)
  --token TOKEN  Bearer token for the API
  --json         Emit machine-readable JSON

Environment:
  EVRA_API_ADDR, EVRA_PROVIDER, EVRA_MODEL, EVRA_API_KEY,
  EVRA_TRANSPORT, EVRA_DB_URL, EVRA_EXECUTOR, EVRA_API_TOKEN
`)
	return b.String()
}
