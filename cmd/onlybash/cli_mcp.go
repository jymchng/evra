package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/jymchng/onlybash/internal/config"
	"github.com/jymchng/onlybash/internal/mcp"
	"github.com/jymchng/onlybash/internal/skills"
)

func init() {
	subcommands["mcp"] = runMCP
	subcommands["skills"] = runSkills
}

const mcpUsage = `Usage (as Claude Code's "claude mcp"):
  onlybash mcp list                          Servers, their scope and health (connects to each)
  onlybash mcp get NAME                      One server's configuration and tools
  onlybash mcp add [flags] NAME COMMAND [ARGS...]   Add a stdio server
  onlybash mcp add [flags] -t http NAME URL         Add a Streamable HTTP server
  onlybash mcp add-json [-s SCOPE] NAME JSON        Add a server from its JSON entry
  onlybash mcp remove [-s SCOPE] NAME        Remove a server
  onlybash mcp approve NAME                  Approve a project (.mcp.json) server for this project
  onlybash mcp deny NAME                     Refuse a project server

Flags for add (before NAME; everything after NAME belongs to the server):
  -s, --scope local|project|user   local (default): ./.onlybash/settings.local.json, just you, this project
                                   project: ./.mcp.json, shared with the team (and with Claude Code)
                                   user: ~/.onlybash/settings.json, you, every project
  -t, --transport stdio|http       default stdio, or http when the target is a URL
  -e, --env KEY=VALUE              environment for a stdio server (repeatable)
  -H, --header "Name: value"       header for an http server (repeatable)

Values may use ${VAR} and ${VAR:-default}; they are expanded when the server starts.
Project servers start only after "onlybash mcp approve NAME" (or enableAllProjectMcpServers).

Examples:
  onlybash mcp add files npx -y @modelcontextprotocol/server-filesystem .
  onlybash mcp add -s user -t http github https://api.githubcopilot.com/mcp/ -H "Authorization: Bearer ${GITHUB_TOKEN}"
  onlybash mcp add -s project -e API_KEY='${API_KEY}' db uvx my-db-server`

// runMCP implements `onlybash mcp`.
func runMCP(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		args = []string{"list"}
	}
	wd, _ := os.Getwd()
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Fprintln(stdout, mcpUsage)
		return exitOK
	case "list", "ls":
		return mcpList(wd, stdout, stderr)
	case "get":
		if len(args) != 2 {
			fmt.Fprintln(stderr, "usage: onlybash mcp get NAME")
			return exitUsage
		}
		return mcpGet(wd, args[1], stdout, stderr)
	case "add":
		return mcpAdd(wd, args[1:], false, stdout, stderr)
	case "add-json":
		return mcpAdd(wd, args[1:], true, stdout, stderr)
	case "remove", "rm":
		return mcpRemove(wd, args[1:], stdout, stderr)
	case "approve", "deny":
		if len(args) != 2 {
			fmt.Fprintf(stderr, "usage: onlybash mcp %s NAME\n", args[0])
			return exitUsage
		}
		if err := config.ApproveProjectMCP(wd, args[1], args[0] == "approve"); err != nil {
			fmt.Fprintln(stderr, "onlybash mcp:", err)
			return exitError
		}
		verb := map[string]string{"approve": "Approved", "deny": "Refused"}[args[0]]
		fmt.Fprintf(stdout, "%s project MCP server %q for %s\n", verb, args[1], wd)
		return exitOK
	}
	fmt.Fprintf(stderr, "onlybash mcp: unknown command %q\n\n%s\n", args[0], mcpUsage)
	return exitUsage
}

func mcpStatuses(wd string) ([]mcp.Status, error) {
	entries, err := config.MCPEntries(wd)
	if err != nil {
		return nil, err
	}
	m := &mcp.Manager{ClientVersion: version}
	defer m.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	_, st := m.Tools(ctx, entries, wd)
	return st, nil
}

func mcpList(wd string, stdout, stderr io.Writer) int {
	st, err := mcpStatuses(wd)
	if err != nil {
		fmt.Fprintln(stderr, "onlybash mcp:", err)
		return exitError
	}
	if len(st) == 0 {
		fmt.Fprintln(stdout, "No MCP servers configured. Add one with: onlybash mcp add NAME COMMAND [ARGS...]")
		return exitOK
	}
	tw := tabwriter.NewWriter(stdout, 0, 2, 2, ' ', 0)
	for _, s := range st {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", s.Name, s.Scope, s.Target, describeState(s))
	}
	_ = tw.Flush()
	return exitOK
}

// describeState is a status in words, as "claude mcp list" prints it.
func describeState(s mcp.Status) string {
	switch s.State {
	case mcp.StateConnected:
		if len(s.Tools) == 1 {
			return "✔ connected · 1 tool"
		}
		return fmt.Sprintf("✔ connected · %d tools", len(s.Tools))
	case mcp.StateNeedsApproval:
		return "needs approval (onlybash mcp approve " + s.Name + ")"
	case mcp.StateDisabled:
		return "disabled"
	}
	return "✘ failed: " + s.Error
}

func mcpGet(wd, name string, stdout, stderr io.Writer) int {
	entries, err := config.MCPEntries(wd)
	if err != nil {
		fmt.Fprintln(stderr, "onlybash mcp:", err)
		return exitError
	}
	st, _ := mcpStatuses(wd)
	for _, e := range entries {
		if e.Name != name {
			continue
		}
		cfg, _ := json.MarshalIndent(e.Config, "  ", "  ")
		fmt.Fprintf(stdout, "%s (%s scope)\n  %s\n", e.Name, e.Scope, cfg)
		for _, s := range st {
			if s.Name == name {
				fmt.Fprintf(stdout, "  Status: %s\n", describeState(s))
				for _, t := range s.Tools {
					fmt.Fprintf(stdout, "    %s\n", mcp.ToolName(name, t))
				}
			}
		}
		return exitOK
	}
	fmt.Fprintf(stderr, "onlybash mcp: no server named %q\n", name)
	return exitError
}

// mcpFlags parses the flags before NAME.
type mcpFlags struct {
	scope     mcp.Scope
	transport string
	env       map[string]string
	headers   map[string]string
}

func parseMCPFlags(args []string) (mcpFlags, []string, error) {
	f := mcpFlags{scope: mcp.ScopeLocal}
	i := 0
	next := func(flag string) (string, error) {
		if i+1 >= len(args) {
			return "", fmt.Errorf("%s needs a value", flag)
		}
		i++
		return args[i], nil
	}
	for ; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			i++
			break
		}
		if !strings.HasPrefix(a, "-") {
			break
		}
		flag, val, hasVal := strings.Cut(a, "=")
		get := func() (string, error) {
			if hasVal {
				return val, nil
			}
			return next(flag)
		}
		v, err := get()
		if err != nil {
			return f, nil, err
		}
		switch flag {
		case "-s", "--scope":
			f.scope = mcp.Scope(v)
		case "-t", "--transport":
			f.transport = v
		case "-e", "--env":
			k, val, ok := strings.Cut(v, "=")
			if !ok {
				return f, nil, fmt.Errorf("--env wants KEY=VALUE, got %q", v)
			}
			if f.env == nil {
				f.env = map[string]string{}
			}
			f.env[k] = val
		case "-H", "--header":
			k, val, ok := strings.Cut(v, ":")
			if !ok {
				return f, nil, fmt.Errorf("--header wants \"Name: value\", got %q", v)
			}
			if f.headers == nil {
				f.headers = map[string]string{}
			}
			f.headers[strings.TrimSpace(k)] = strings.TrimSpace(val)
		default:
			return f, nil, fmt.Errorf("unknown flag %s", flag)
		}
	}
	switch f.scope {
	case mcp.ScopeLocal, mcp.ScopeProject, mcp.ScopeUser:
	default:
		return f, nil, fmt.Errorf("unknown scope %q (want local, project or user)", f.scope)
	}
	return f, args[i:], nil
}

func mcpAdd(wd string, args []string, fromJSON bool, stdout, stderr io.Writer) int {
	f, rest, err := parseMCPFlags(args)
	if err != nil || len(rest) < 2 {
		if err != nil {
			fmt.Fprintln(stderr, "onlybash mcp:", err)
		}
		fmt.Fprintln(stderr, "\n"+mcpUsage)
		return exitUsage
	}
	name := rest[0]
	var cfg mcp.ServerConfig
	switch {
	case fromJSON:
		if err := json.Unmarshal([]byte(strings.Join(rest[1:], " ")), &cfg); err != nil {
			fmt.Fprintln(stderr, "onlybash mcp: invalid JSON:", err)
			return exitUsage
		}
	case f.transport == "http" || f.transport == "sse" || (f.transport == "" && (strings.HasPrefix(rest[1], "http://") || strings.HasPrefix(rest[1], "https://"))):
		t := f.transport
		if t == "" {
			t = mcp.TypeHTTP
		}
		// Flags may follow the URL too, as in Claude Code's
		// "claude mcp add --transport http NAME URL --header …".
		if len(rest) > 2 {
			after, left, err := parseMCPFlags(rest[2:])
			if err != nil || len(left) > 0 {
				if err == nil {
					err = fmt.Errorf("unexpected argument %q after the URL", left[0])
				}
				fmt.Fprintln(stderr, "onlybash mcp:", err)
				return exitUsage
			}
			for k, v := range after.headers {
				if f.headers == nil {
					f.headers = map[string]string{}
				}
				f.headers[k] = v
			}
			if flagGiven(rest[2:], "-s", "--scope") {
				f.scope = after.scope
			}
		}
		cfg = mcp.ServerConfig{Type: t, URL: rest[1], Headers: f.headers}
	default:
		cfg = mcp.ServerConfig{Command: rest[1], Args: rest[2:], Env: f.env}
		if f.transport != "" && f.transport != mcp.TypeStdio {
			fmt.Fprintf(stderr, "onlybash mcp: unknown transport %q\n", f.transport)
			return exitUsage
		}
	}
	if err := config.SetMCPServer(f.scope, wd, name, &cfg); err != nil {
		fmt.Fprintln(stderr, "onlybash mcp:", err)
		return exitError
	}
	fmt.Fprintf(stdout, "Added %s MCP server %q (%s scope)\n", cfg.Transport(), name, f.scope)
	if f.scope == mcp.ScopeProject {
		fmt.Fprintf(stdout, "Wrote ./%s. Approve it to use it here: onlybash mcp approve %s\n", mcp.ProjectFile, name)
	}
	return exitOK
}

func mcpRemove(wd string, args []string, stdout, stderr io.Writer) int {
	f, rest, err := parseMCPFlags(args)
	if err != nil || len(rest) != 1 {
		fmt.Fprintln(stderr, "usage: onlybash mcp remove [-s local|project|user] NAME")
		return exitUsage
	}
	scopes := []mcp.Scope{f.scope}
	if !flagGiven(args, "-s", "--scope") {
		// As Claude Code: without -s, remove it from whichever scope has it.
		entries, err := config.MCPEntries(wd)
		if err != nil {
			fmt.Fprintln(stderr, "onlybash mcp:", err)
			return exitError
		}
		scopes = nil
		for _, e := range entries {
			if e.Name == rest[0] {
				scopes = []mcp.Scope{e.Scope}
			}
		}
		if scopes == nil {
			fmt.Fprintf(stderr, "onlybash mcp: no server named %q\n", rest[0])
			return exitError
		}
	}
	if err := config.SetMCPServer(scopes[0], wd, rest[0], nil); err != nil {
		fmt.Fprintln(stderr, "onlybash mcp:", err)
		return exitError
	}
	fmt.Fprintf(stdout, "Removed MCP server %q (%s scope)\n", rest[0], scopes[0])
	return exitOK
}

func flagGiven(args []string, names ...string) bool {
	for _, a := range args {
		for _, n := range names {
			if a == n || strings.HasPrefix(a, n+"=") {
				return true
			}
		}
	}
	return false
}

const skillsUsage = `Usage:
  onlybash skills          List the skills agents can use here
  onlybash skills path     Print the directories searched

A skill is a directory with a SKILL.md file:

  ---
  name: my-skill                 # lowercase, digits, hyphens
  description: What it does and when to use it.
  ---
  Instructions for the agent…

Put it in ~/.onlybash/skills/ (you, every project) or ./.onlybash/skills/
(this project). Claude Code's ~/.claude/skills/ and ./.claude/skills/ are read
too. Agents load a skill when they judge it relevant; type /<name> [args] in
the TUI to run one yourself.`

// runSkills implements `onlybash skills`.
func runSkills(args []string, stdout, stderr io.Writer) int {
	wd, _ := os.Getwd()
	home, _ := os.UserHomeDir()
	roots := skills.Roots(config.Home(), home, wd)
	if len(args) > 0 {
		switch args[0] {
		case "help", "-h", "--help":
			fmt.Fprintln(stdout, skillsUsage)
			return exitOK
		case "path", "paths":
			for _, r := range roots {
				fmt.Fprintf(stdout, "%s\t(%s)\n", r.Dir, r.Scope)
			}
			return exitOK
		case "list", "ls":
		default:
			fmt.Fprintf(stderr, "onlybash skills: unknown command %q\n\n%s\n", args[0], skillsUsage)
			return exitUsage
		}
	}
	found, problems := skills.Discover(roots)
	for _, p := range problems {
		fmt.Fprintln(stderr, "warning:", p)
	}
	if len(found) == 0 {
		fmt.Fprintln(stdout, "No skills found. See: onlybash skills help")
		return exitOK
	}
	tw := tabwriter.NewWriter(stdout, 0, 2, 2, ' ', 0)
	for _, s := range found {
		desc := strings.Join(strings.Fields(s.Description), " ")
		if r := []rune(desc); len(r) > 80 {
			desc = string(r[:79]) + "…"
		}
		fmt.Fprintf(tw, "/%s\t%s\t%s\n", s.Name, s.Scope, desc)
	}
	_ = tw.Flush()
	return exitOK
}
