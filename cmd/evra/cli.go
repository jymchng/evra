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
