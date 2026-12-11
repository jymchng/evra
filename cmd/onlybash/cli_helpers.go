package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/jymchng/onlybash/internal/client"
	"github.com/jymchng/onlybash/internal/core"
)

// Exit codes returned by runCLI and every subcommand.
const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2
)

// commonFlags are the flags shared by every API-backed subcommand.
type commonFlags struct {
	server string
	token  string
	json   bool
}

// addCommon registers --server, --token and --json on fs. Defaults come from
// the environment so the global flags may also be set once per shell.
func addCommon(fs *flag.FlagSet, cf *commonFlags) {
	fs.StringVar(&cf.server, "server", envOr("ONLYBASH_SERVER", "http://localhost:8080"), "API base URL")
	fs.StringVar(&cf.token, "token", os.Getenv("ONLYBASH_API_TOKEN"), "bearer token for the API")
	fs.BoolVar(&cf.json, "json", false, "emit machine-readable JSON")
}

// newAPIClient builds a typed client from the common flags.
func newAPIClient(cf commonFlags) *client.Client {
	opts := []client.Option{}
	if cf.token != "" {
		opts = append(opts, client.WithToken(cf.token))
	}
	return client.New(cf.server, opts...)
}

// signalContext returns a context cancelled on SIGINT/SIGTERM.
func signalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

// envOr returns the environment value for key, or def when unset.
func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// parseFlags parses fs, mapping parsing errors to exit codes. It returns the
// exit code, whether parsing succeeded, and the positional arguments.
func parseFlags(fs *flag.FlagSet, args []string, stderr io.Writer) (int, bool, []string) {
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintf(stderr, "usage: %s\n\n", fs.Name())
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK, false, nil
		}
		return exitUsage, false, nil
	}
	return exitOK, true, fs.Args()
}

// usageError prints a usage message and returns exitUsage.
func usageError(stderr io.Writer, format string, args ...any) int {
	fmt.Fprintf(stderr, "onlybash: "+format+"\n", args...)
	return exitUsage
}

// fail prints err and returns exitError. API errors already carry context.
func fail(stderr io.Writer, err error) int {
	fmt.Fprintln(stderr, "onlybash:", err)
	return exitError
}

// emitJSON writes v as indented JSON.
func emitJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// printTable writes an aligned table. It is column-aligned for terminals but
// remains plain text when piped.
func printTable(w io.Writer, headers []string, rows [][]string) {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, strings.Join(headers, "\t"))
	for _, row := range rows {
		fmt.Fprintln(tw, strings.Join(row, "\t"))
	}
	_ = tw.Flush()
}

// style controls minimal ANSI decoration for human-readable output.
type style struct {
	enabled bool
}

// newStyle enables colour only on a terminal and when NO_COLOR is unset.
func newStyle(w io.Writer) style {
	if os.Getenv("NO_COLOR") != "" {
		return style{}
	}
	f, ok := w.(*os.File)
	if !ok {
		return style{}
	}
	fi, err := f.Stat()
	if err != nil {
		return style{}
	}
	return style{enabled: fi.Mode()&os.ModeCharDevice != 0}
}

func (s style) dim(text string) string {
	if !s.enabled {
		return text
	}
	return "\x1b[2m" + text + "\x1b[0m"
}

func (s style) bold(text string) string {
	if !s.enabled {
		return text
	}
	return "\x1b[1m" + text + "\x1b[0m"
}

func (s style) accent(text string) string {
	if !s.enabled {
		return text
	}
	return "\x1b[38;5;205m" + text + "\x1b[0m"
}

// defaultModel resolves the model for ephemeral agents.
func defaultModel() string {
	return envOr("ONLYBASH_MODEL", "claude-sonnet-5-5")
}

// defaultProvider resolves the provider for ephemeral agents.
func defaultProvider() string {
	return envOr("ONLYBASH_PROVIDER", "anthropic")
}

// ensureAgent returns agentID, or creates an ephemeral agent when it is empty.
// It is used by `onlybash run` and `onlybash chat` so both work without prior setup.
func ensureAgent(ctx context.Context, c *client.Client, agentRef, model, provider, mode string) (string, error) {
	if agentRef != "" {
		return resolveAgent(ctx, c, agentRef)
	}
	if model == "" {
		model = defaultModel()
	}
	if provider == "" {
		provider = defaultProvider()
	}
	exec := coreDefaultExecution(mode)
	ag, err := c.CreateAgent(ctx, client.AgentCreate{
		Name:      "onlybash-cli",
		Model:     model,
		Provider:  provider,
		Runtime:   "freehand",
		Execution: exec,
	})
	if err != nil {
		return "", fmt.Errorf("create ephemeral agent: %w", err)
	}
	return ag.ID, nil
}

// resolveAgent accepts an agent id or a unique agent name and returns the id.
func resolveAgent(ctx context.Context, c *client.Client, ref string) (string, error) {
	if ag, err := c.GetAgent(ctx, ref); err == nil {
		return ag.ID, nil
	} else if !client.IsNotFound(err) {
		return "", err
	}
	agents, err := c.ListAgents(ctx, map[string]string{"name": ref})
	if err != nil {
		return "", err
	}
	switch len(agents) {
	case 0:
		return "", fmt.Errorf("agent %q not found", ref)
	case 1:
		return agents[0].ID, nil
	default:
		return "", fmt.Errorf("agent name %q is ambiguous (%d matches); use the id", ref, len(agents))
	}
}

// humanTokens formats a token count compactly ("950", "12.4k", "1.2M").
func humanTokens(n int64) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1_000:
		return fmt.Sprintf("%.1fk", float64(n)/1e3)
	default:
		return fmt.Sprintf("%d", n)
	}
}

// joinPrompt joins trailing positional arguments into one prompt string.
func joinPrompt(args []string) string {
	return strings.TrimSpace(strings.Join(args, " "))
}

// coreDefaultExecution builds an execution configuration for an ephemeral
// agent, applying the requested autonomy mode.
func coreDefaultExecution(mode string) core.ExecutionConfig {
	exec := core.DefaultExecutionConfig()
	if mode != "" {
		if m, err := core.ParseAutonomyMode(mode); err == nil {
			exec.Mode = m
		}
	}
	return exec
}

// formatTime renders a timestamp compactly, or "-" when zero.
func formatTime(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Local().Format("2006-01-02 15:04:05")
}

// sortedKeys returns map keys in sorted order for deterministic output.
func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// atoi parses a decimal flag value, returning 0 on error.
func atoi(s string) int64 {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// streamNext reads the next event from a live stream, preferring buffered
// events over the error channel (both close together at end of stream). It
// returns done=true when the stream has ended, with err set for a real error.
func streamNext(s *client.EventStream) (ev *core.Event, err error, done bool) {
	// Fast path: a buffered event wins over any simultaneous close.
	select {
	case e, ok := <-s.Events:
		if !ok {
			return nil, nil, true
		}
		return e, nil, false
	default:
	}
	select {
	case e, ok := <-s.Events:
		if !ok {
			return nil, nil, true
		}
		return e, nil, false
	case e, ok := <-s.Errs:
		if ok && e != nil {
			return nil, e, true
		}
		// Error channel closed; drain any event buffered behind it.
		select {
		case e, ok := <-s.Events:
			if ok {
				return e, nil, false
			}
		default:
		}
		return nil, nil, true
	}
}
