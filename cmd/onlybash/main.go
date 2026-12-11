// Command onlybash is the single binary for the OnlyBash autonomous agent
// infrastructure: API server, one-shot runner, interactive client and
// management commands.
package main

import (
	"fmt"
	"os"
)

// Build metadata, injected via -ldflags.
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	os.Exit(runCLI(os.Args[1:], os.Stdout, os.Stderr))
}

// serverMain runs the HTTP server and returns a process exit code. It is
// assigned to the CLI dispatcher so the API server does not need to depend on
// the CLI package.
func serverMain(args []string) int {
	if err := runServer(args); err != nil {
		fmt.Fprintln(os.Stderr, "onlybash server:", err)
		return 1
	}
	return 0
}

func buildInfo() string {
	return fmt.Sprintf("onlybash %s (commit %s, built %s)", version, commit, date)
}
