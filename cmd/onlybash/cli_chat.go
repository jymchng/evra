package main

import (
	"flag"
	"io"
	"os"

	"github.com/jymchng/onlybash/internal/config"
	"github.com/jymchng/onlybash/internal/core"
	"github.com/jymchng/onlybash/internal/tui"
)

func init() { subcommands["chat"] = runChat }

// runChat implements `onlybash chat`: it starts the Claude-Code-styled terminal
// client against the configured OnlyBash server.
func runChat(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("onlybash chat", flag.ContinueOnError)
	var cf commonFlags
	addCommon(fs, &cf)
	agent := fs.String("agent", "", "agent id (an ephemeral agent is created when empty)")
	model := fs.String("model", "", "model identifier")
	provider := fs.String("provider", "", "model provider")
	defMode := string(core.ModeAutonomous)
	if cfg := loadedConfig(); cfg != nil && cfg.Mode != "" {
		defMode = cfg.Mode
	}
	mode := fs.String("mode", defMode, "initial autonomy mode: guided|adaptive|autonomous")
	workspace := fs.String("workspace", "", "workspace path shown in the header")
	defPerm, noBypass := "auto", false
	if st, err := config.LoadSettings(); err == nil && st.Permissions != nil {
		// permissions.defaultMode and disableBypassPermissionsMode, as Claude Code.
		if m, ok := core.ParsePermissionMode(st.Permissions.DefaultMode); ok && m != "" {
			defPerm = string(m)
		}
		noBypass = st.Permissions.DisableBypassPermissionsMode == "disable"
	}
	permMode := fs.String("permission-mode", defPerm, "initial permission mode: auto|manual (or default)|acceptEdits|plan|dontAsk|bypassPermissions")
	skipPerms := fs.Bool("dangerously-skip-permissions", false, "start in bypass-permissions mode and allow it in the shift+tab cycle: nothing asks before running")

	code, ok, rest := parseFlags(fs, args, stderr)
	if !ok {
		return code
	}
	if len(rest) > 0 {
		return usageError(stderr, "chat: unexpected arguments: %v", rest)
	}
	autonomy, err := core.ParseAutonomyMode(*mode)
	if err != nil {
		return usageError(stderr, "chat: %v", err)
	}
	perm, valid := core.ParsePermissionMode(*permMode)
	if !valid {
		return usageError(stderr, "chat: --permission-mode must be auto, manual, acceptEdits, plan, dontAsk or bypassPermissions")
	}
	if *skipPerms {
		perm = core.PermBypass
	}
	if noBypass && perm == core.PermBypass {
		return usageError(stderr, "chat: bypassPermissions is disabled by the settings (permissions.disableBypassPermissionsMode)")
	}
	if noBypass {
		*skipPerms = false
	}

	ctx, cancel := signalContext()
	defer cancel()
	// Zero setup: with no server named, the TUI uses the per-user daemon
	// (started on demand), so every `onlybash` of this user shares it.
	if cf.server == "" {
		cfg, err := config.Load()
		if err != nil {
			return fail(stderr, err)
		}
		if !cfg.Configured(cfg.Provider) {
			return fail(stderr, errNoCredentials(cfg))
		}
	}
	c := newAPIClient(cf)

	agentID, err := ensureAgent(ctx, c, *agent, *model, *provider, string(autonomy))
	if err != nil {
		return fail(stderr, err)
	}
	effectiveModel := *model
	if effectiveModel == "" {
		effectiveModel = defaultModel()
	}
	effectiveProvider := firstNonEmptyStr(*provider, defaultProvider())
	// The server may have chosen the model (e.g. the first one a ChatGPT
	// plan offers); show what the agent actually runs.
	if ag, err := c.GetAgent(ctx, agentID); err == nil {
		effectiveModel = firstNonEmptyStr(ag.Model, effectiveModel)
		effectiveProvider = firstNonEmptyStr(ag.Provider, effectiveProvider)
	}
	ws := *workspace
	if ws == "" {
		ws, _ = os.Getwd()
	}

	opts := tui.Options{
		Client:       c,
		AgentID:      agentID,
		Model:        effectiveModel,
		Provider:     effectiveProvider,
		Mode:         autonomy,
		Workspace:    ws,
		RemoteServer: cf.server != "",
		// Bypass is offered only when asked for at launch, as Claude Code.
		Permission:  perm,
		AllowBypass: *skipPerms || perm == core.PermBypass,
		Version:     version,
		Plain:       cf.json, // --json forces the plain renderer for scripting
		Out:         stdout,
	}
	// The TUI draws to the terminal directly; stdout is the logical sink for
	// the plain fallback.
	if f, ok := stdout.(*os.File); ok {
		opts.Out = f
	}
	if err := tui.Run(ctx, opts); err != nil {
		return fail(stderr, err)
	}
	return exitOK
}
