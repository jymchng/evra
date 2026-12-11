package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/jymchng/onlybash/internal/envvar"
	"github.com/jymchng/onlybash/internal/update"
)

func init() {
	subcommands["status"] = runStatus
	subcommands["restart"] = runRestart
	subcommands["stop"] = runStop
	subcommands["logs"] = runLogs
	subcommands["update"] = runUpdate
}

// runStatus is `onlybash status`: the per-user daemon's state.
func runStatus(args []string, stdout, stderr io.Writer) int {
	m := daemonManager()
	st := m.Status(context.Background())
	if st.Lock == nil {
		fmt.Fprintln(stdout, "daemon: not running (it starts with the next `onlybash`)")
		fmt.Fprintf(stdout, "binary: %s\n", buildInfo())
		return exitOK
	}
	state := "running"
	if !st.Running {
		state = "process alive but not answering"
	}
	l := st.Lock
	fmt.Fprintf(stdout, "daemon:  %s\npid:     %d\nversion: %s\nurl:     %s\nuptime:  %s\nstarted: by %s (pid %d) in %s\nlog:     %s\nbinary:  %s\n",
		state, l.PID, l.Version, l.URL, time.Since(l.StartedAt).Round(time.Second),
		l.SpawnedBy.Label, l.SpawnedBy.PID, l.SpawnedBy.Cwd, m.LogPath(), buildInfo())
	if l.Version != version {
		fmt.Fprintln(stdout, "\nThe daemon runs a different version; `onlybash restart` switches it to this binary.")
	}
	return exitOK
}

// runRestart is `onlybash restart`: stop the daemon and start a fresh one so
// it picks up a new binary, settings or credentials.
func runRestart(args []string, stdout, stderr io.Writer) int {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	l, err := daemonManager().Restart(ctx, "onlybash restart")
	if err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintf(stdout, "✓ daemon restarted (pid %d, %s, %s)\n", l.PID, l.Version, l.URL)
	return exitOK
}

// runStop is `onlybash stop`.
func runStop(args []string, stdout, stderr io.Writer) int {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	was, err := daemonManager().Stop(ctx)
	if err != nil {
		return fail(stderr, err)
	}
	if was {
		fmt.Fprintln(stdout, "✓ daemon stopped")
	} else {
		fmt.Fprintln(stdout, "daemon was not running")
	}
	return exitOK
}

// runLogs prints the daemon log's tail.
func runLogs(args []string, stdout, stderr io.Writer) int {
	b, err := os.ReadFile(daemonManager().LogPath())
	if err != nil {
		return fail(stderr, err)
	}
	const tail = 16 << 10
	if len(b) > tail {
		b = b[len(b)-tail:]
		if i := bytes.IndexByte(b, '\n'); i >= 0 {
			b = b[i+1:] // start at a whole line
		}
	}
	_, _ = stdout.Write(b)
	return exitOK
}

// runUpdate is `onlybash update`: install the latest release over this
// binary (checksum-verified), then restart the daemon if it was running.
func runUpdate(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("onlybash update", flag.ContinueOnError)
	fs.SetOutput(stderr)
	check := fs.Bool("check", false, "only report whether an update is available")
	force := fs.Bool("force", false, "reinstall even when already up to date")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if !*check && envvar.Truthy("DISABLE_UPDATES") {
		// Claude Code's variable: no installs, even by hand.
		return fail(stderr, errors.New("updates are turned off (DISABLE_UPDATES); `onlybash update --check` still reports"))
	}
	ctx, cancel := signalContext()
	defer cancel()
	rel, err := update.Latest(ctx)
	if err != nil {
		return fail(stderr, err)
	}
	newer := update.Newer(rel.Tag, version)
	if !newer && !*force {
		fmt.Fprintf(stdout, "onlybash %s is up to date (latest %s)\n", version, rel.Tag)
		return exitOK
	}
	if *check {
		fmt.Fprintf(stdout, "update available: %s → %s (run `onlybash update`)\n", version, rel.Tag)
		return exitOK
	}
	exe, err := os.Executable()
	if err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintf(stdout, "Downloading %s…\n", update.ArchiveName(rel.Tag))
	if err := update.Install(ctx, rel, exe); err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintf(stdout, "✓ updated %s → %s (%s)\n", version, rel.Tag, exe)
	m := daemonManager()
	m.Exe = exe
	if st := m.Status(ctx); st.Lock != nil {
		rctx, rcancel := context.WithTimeout(context.Background(), time.Minute)
		defer rcancel()
		if l, err := m.Restart(rctx, "onlybash update"); err != nil {
			fmt.Fprintf(stderr, "onlybash: restart the daemon with `onlybash restart`: %v\n", err)
		} else {
			fmt.Fprintf(stdout, "✓ daemon restarted on %s\n", l.Version)
		}
	}
	return exitOK
}
