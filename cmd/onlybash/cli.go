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
		// Bare `onlybash` opens the TUI, starting a local server if needed.
		return subcommands["chat"](nil, stdout, stderr)
	}
	// Global flags may appear before the subcommand; move them after so each
	// subcommand's parser sees them.
	args = hoistGlobalFlags(args)
	for _, arg := range args {
		if arg == "--continue" || arg == "-c" || arg == "--resume" || arg == "-r" {
			if strings.HasPrefix(args[0], "-") {
				return runChat(args, stdout, stderr)
			}
			break
		}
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
			fmt.Fprintln(stderr, "onlybash server: not linked")
			return 1
		}
		return serverEntrypoint(rest)
	default:
		if h, ok := simpleHelp[cmd]; ok && wantsHelp(rest) {
			// These take no arguments; --help must not stop or restart
			// the daemon.
			fmt.Fprintf(stdout, "usage: onlybash %s\n\n%s\n", cmd, h)
			return 0
		}
		if fn, ok := subcommands[cmd]; ok {
			return fn(rest, stdout, stderr)
		}
		fmt.Fprintf(stderr, "onlybash: unknown command %q\n\n%s\n", cmd, usage())
		return 2
	}
}

// hoistGlobalFlags lets `onlybash --server URL agent create ...` work by moving
// global flags to just after the command words (at most two: command and
// subcommand), where each subcommand's flag parser expects them. Flags already
// in the right place are left untouched.
func hoistGlobalFlags(args []string) []string {
	var globals []string
	var positional []string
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
			positional = append(positional, a)
		}
	}
	if len(globals) == 0 || len(positional) == 0 {
		return args
	}
	// Command words are the leading non-flag tokens (at most two).
	words := 0
	for words < len(positional) && words < 2 && !strings.HasPrefix(positional[words], "-") {
		words++
	}
	out := make([]string, 0, len(args))
	out = append(out, positional[:words]...)
	out = append(out, globals...)
	out = append(out, positional[words:]...)
	return out
}

// subcommands is populated by the cli_*.go files.
var subcommands = map[string]func([]string, io.Writer, io.Writer) int{}

func usage() string {
	var b strings.Builder
	b.WriteString(`onlybash — autonomous agent infrastructure

Usage:
  onlybash                      Start the TUI (runs a local server if none is reachable)
  onlybash --continue            Continue the latest conversation in this directory
  onlybash --resume [session]    Pick a conversation or resume its ID
  onlybash <command> [flags] [args]

Commands:
  server     Run the Agent API server
  run        Run a single task and print the result
  chat       Interactive terminal client
  agents     Open the agent hub or list sessions with --json
  agent      Manage agents (create, list, get, delete)
  task       Manage tasks (submit, get, list, watch, cancel, result)
  session    Manage sessions (create, list, get, close, transcript)
  auth       Sign in (ChatGPT OAuth) and manage API keys
  config     Show or change settings (~/.onlybash/settings.json) and list providers
  mcp        Add, list and approve MCP servers (as "claude mcp")
  skills     List the skills agents can use (SKILL.md, shared with Claude Code)
  status     Show the per-user daemon (pid, version, uptime)
  restart    Restart the daemon (picks up a new binary, settings or credentials)
  stop       Stop the daemon
  logs       Print the daemon log
  update     Install the latest release (--check to only look)
  version    Print build information
  help       Show this help

Global flags:
  --server URL   API base URL (default: the per-user daemon, started on demand)
  --token TOKEN  Bearer token for the API
  --json         Emit machine-readable JSON

Settings:
  ~/.onlybash/settings.json, then ./.onlybash/settings.json and
  ./.onlybash/settings.local.json; see "onlybash config help".

Environment (overrides settings):
  ONLYBASH_HOME, ONLYBASH_PROVIDER, ONLYBASH_MODEL, ONLYBASH_API_KEY,
  ONLYBASH_BASE_URL, ONLYBASH_SERVER, ONLYBASH_API_ADDR, ONLYBASH_DATA_DIR,
  ONLYBASH_TRANSPORT, ONLYBASH_DB_URL, ONLYBASH_EXECUTOR, ONLYBASH_API_TOKEN
`)
	return b.String()
}

// simpleHelp is the help of the commands that take no arguments.
var simpleHelp = map[string]string{
	"status":  "Show the per-user daemon: pid, version, url, uptime, log file.",
	"restart": "Restart the daemon so it picks up a new binary, settings or credentials.",
	"stop":    "Stop the daemon (it starts again with the next onlybash command).",
	"logs":    "Print the daemon log.",
}

func wantsHelp(args []string) bool {
	for _, a := range args {
		if a == "-h" || a == "--help" || a == "-help" || a == "help" {
			return true
		}
	}
	return false
}
