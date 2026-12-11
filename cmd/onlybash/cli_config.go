package main

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/jymchng/onlybash/internal/config"
	"github.com/jymchng/onlybash/internal/envvar"
)

func init() { subcommands["config"] = runConfig }

const configUsage = `Usage:
  onlybash config                    Show the effective configuration and where it comes from
  onlybash config init [--print]     Write a starter ~/.onlybash/settings.json (only if there is none):
                                     good defaults and example custom providers using discoverModels
  onlybash config providers          List known providers and whether a key is available
  onlybash config env [--all]        Environment variables OnlyBash reads (Claude Code's included)
                                     and which are set; --all maps every Claude Code variable
  onlybash config path               Print the user settings file path
  onlybash config set KEY VALUE      Set a value in ~/.onlybash/settings.json
  onlybash config unset KEY          Remove a value

Keys (camelCase, as in Claude Code's settings.json):
  provider, model, mode, server, apiToken, apiAddr, dataDir, executor, sandboxImage,
  sandboxNetwork, transport, natsUrl, dbUrl, logLevel, logFormat, daemonIdleMinutes,
  autoCompact (autoCompactEnabled), autoCompactTokens, promptCaching, promptCacheTTL,
  maxOutputTokens, apiKeyHelper, availableModels (["prefix*", "id"]: what /model offers)
  permissions.allow|ask|deny     rules: Bash(npm run *), Read(./.env), Edit(src/**),
                                 WebFetch(domain:x.com), mcp__server__tool
  permissions.defaultMode        auto|default|acceptEdits|plan|dontAsk|bypassPermissions
  permissions.disableBypassPermissionsMode, permissions.disableAutoMode   "disable"
  modelPricing.MODEL             {"input":3,"output":15,"cacheRead":0.3,"cacheWrite":3.75}
                                 USD per million tokens (also providers.NAME.modelPricing)
  env.NAME                       environment variable for OnlyBash and its agents
  mcpServers.NAME                an MCP server entry (JSON); see "onlybash mcp help"
  enableAllProjectMcpServers, enabledMcpjsonServers, disabledMcpjsonServers
                                 approve project (.mcp.json) MCP servers
  providers.NAME.FIELD           define or override a provider. FIELD: title, api
                                 (openai|anthropic|codex), baseUrl, auth (apiKey|optional|
                                 none|chatgpt-oauth), apiKey, apiKeyEnv, apiKeyHelper,
                                 authHeader, headers.NAME, model, models, discoverModels,
                                 modelPricing, aliases, local, hidden, disabled
                                 discoverModels true: /model lists <baseUrl>/models.
                                 OnlyBash builds in no model names: with no "model" set,
                                 the first model /models returns is the default.
Every other Claude Code settings.json key is accepted and ignored (` + "`onlybash config`" + ` lists them).
VALUE is JSON when it parses as a JSON literal (true, 5, ["a","b"]), else a string.

Settings files (highest precedence first; environment variables beat them all):
  managed-settings.json (/etc/onlybash, /Library/Application Support/OnlyBash, C:\ProgramData\OnlyBash)
  ./.onlybash/settings.local.json   ./.onlybash/settings.json   ~/.onlybash/settings.json
  built-in provider definitions

Examples:
  onlybash config set provider openrouter
  onlybash config set env.HTTPS_PROXY http://proxy:3128
  onlybash config set providers.gw.api openai
  onlybash config set providers.gw.baseUrl http://localhost:4000/v1
  onlybash config set providers.gw.discoverModels true
  onlybash config set provider gw
  onlybash config set model MODEL-ID-FROM-/model
  onlybash config set permissions.deny '["Read(./.env)"]'`

// runConfig implements `onlybash config`.
func runConfig(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "show" {
		return configShow(stdout, stderr)
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Fprintln(stdout, configUsage)
		return exitOK
	case "path":
		fmt.Fprintln(stdout, config.SettingsPath())
		return exitOK
	case "providers":
		return configProviders(stdout, stderr)
	case "init":
		return configInit(args[1:], stdout, stderr)
	case "env":
		return configEnv(args[1:], stdout, stderr)
	case "set":
		if len(args) != 3 {
			return usageError(stderr, "config set KEY VALUE")
		}
		if err := config.SetSetting(args[1], args[2]); err != nil {
			return fail(stderr, err)
		}
		fmt.Fprintf(stdout, "set %s in %s\n", args[1], config.SettingsPath())
		return exitOK
	case "unset":
		if len(args) != 2 {
			return usageError(stderr, "config unset KEY")
		}
		if err := config.SetSetting(args[1], ""); err != nil {
			return fail(stderr, err)
		}
		fmt.Fprintf(stdout, "unset %s in %s\n", args[1], config.SettingsPath())
		return exitOK
	default:
		return usageError(stderr, "config: unknown subcommand %q\n\n%s", args[0], configUsage)
	}
}

func configShow(stdout, stderr io.Writer) int {
	cfg, err := config.Load()
	if err != nil {
		return fail(stderr, err)
	}
	r := cfg.Redacted()
	tw := tabwriter.NewWriter(stdout, 0, 2, 2, ' ', 0)
	row := func(k, v string) {
		if v == "" {
			v = "-"
		}
		fmt.Fprintf(tw, "%s\t%s\n", k, v)
	}
	files := "none (built-in defaults; `onlybash config init` writes a starter file)"
	if len(cfg.SettingsFiles) > 0 {
		files = strings.Join(cfg.SettingsFiles, ", ")
	}
	row("settings", files)
	row("provider", r.Provider+"  (api "+r.Wire+")")
	row("model", r.Model)
	row("baseUrl", r.BaseURL)
	key := "missing"
	switch {
	case cfg.APIKey != "":
		key = "set (from " + cfg.KeySource + ")"
	case cfg.Configured(cfg.Provider):
		key = "not required"
	}
	row("apiKey", key)
	row("server", firstNonEmptyStr(r.Server, "per-user daemon (onlybash status)"))
	row("mode", r.Mode)
	row("dataDir", r.DataDir)
	row("executor", r.Executor)
	row("sandboxNetwork", fmt.Sprint(r.SandboxNet))
	row("transport", r.Transport)
	row("log", r.LogLevel+" / "+r.LogFormat)
	if len(cfg.EnvApplied) > 0 {
		row("env (from settings)", strings.Join(cfg.EnvApplied, ", "))
	}
	_ = tw.Flush()
	ignored := config.IgnoredKeys()
	ignoredIn := make([]string, 0, len(ignored))
	for f := range ignored {
		ignoredIn = append(ignoredIn, f)
	}
	sort.Strings(ignoredIn)
	for _, f := range ignoredIn {
		fmt.Fprintf(stdout, "\nIgnored Claude Code keys in %s (OnlyBash has no such feature):\n  %s\n", f, strings.Join(ignored[f], ", "))
	}
	return exitOK
}

// configInit writes the starter settings file, never over an existing one.
func configInit(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && args[0] == "--print" {
		_, _ = stdout.Write(config.InitTemplate())
		return exitOK
	}
	if len(args) > 0 {
		return usageError(stderr, "config init [--print]")
	}
	path, err := config.InitSettings()
	if err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintf(stdout, "wrote %s\n\nNext:\n"+
		"  onlybash config providers       see which providers are ready\n"+
		"  $EDITOR %s\n"+
		"                                  add your own under \"providers\": fill in an example, delete its\n"+
		"                                  \"disabled\" line; discoverModels lists <baseUrl>/models in /model\n"+
		"  onlybash config set provider NAME\n", path, path)
	return exitOK
}

// configEnv lists the environment variables OnlyBash reads.
func configEnv(args []string, stdout, stderr io.Writer) int {
	all := len(args) == 1 && args[0] == "--all"
	if len(args) > 0 && !all {
		return usageError(stderr, "config env [--all]")
	}
	tw := tabwriter.NewWriter(stdout, 0, 2, 2, ' ', 0)
	if all {
		fmt.Fprintln(tw, "CLAUDE CODE\tONLYBASH")
		byCC := envvar.ByClaudeCode()
		for _, name := range envvar.ClaudeCodeNames() {
			if v, ok := byCC[name]; ok {
				fmt.Fprintf(tw, "%s\t%s\n", name, v.Name)
			} else {
				fmt.Fprintf(tw, "%s\t- (%s)\n", name, envvar.WhyNot(name))
			}
		}
		_ = tw.Flush()
		return exitOK
	}
	fmt.Fprintln(tw, "VARIABLE\tCLAUDE CODE\tSET\tMEANING")
	for _, v := range envvar.Vars {
		cc := v.ClaudeCode
		switch cc {
		case "":
			cc = "-"
		case v.Name:
			cc = "same"
		}
		set := ""
		if val, ok := os.LookupEnv(v.Name); ok {
			set = "yes"
			if secretVar(v.Name) || len(val) > 24 {
				set = "yes (hidden)"
			} else {
				set = val
			}
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", v.Name, cc, dash(set), v.Meaning)
	}
	_ = tw.Flush()
	fmt.Fprintln(stdout, "\nClaude Code's CLAUDE_CODE_X and CLAUDE_X are read as ONLYBASH_X; other names are the same.\n`onlybash config env --all` maps every Claude Code variable; docs/env-vars.md explains them.")
	return exitOK
}

func secretVar(name string) bool {
	for _, w := range []string{"KEY", "TOKEN", "SECRET", "PASSWORD", "URL", "HEADERS", "BODY"} {
		if strings.Contains(name, w) {
			return true
		}
	}
	return false
}

func configProviders(stdout, stderr io.Writer) int {
	cfg, err := config.Load()
	if err != nil {
		return fail(stderr, err)
	}
	tw := tabwriter.NewWriter(stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "\tPROVIDER\tAPI\tREADY\tDEFAULT MODEL\tTITLE")
	for _, name := range cfg.ProviderNames() {
		_, ps, _ := cfg.LookupProvider(name)
		mark := " "
		if cfg.Provider == name {
			mark = "*"
		}
		def := ps.Model
		if def == "" && ps.Discover() {
			def = "first of /models"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", mark, name, ps.API, readiness(cfg, name, ps), dash(def), ps.Title)
	}
	_ = tw.Flush()
	fmt.Fprintln(stdout, "\nREADY: yes = usable now; otherwise what is missing. Add or override providers under \"providers\" in settings.json\n(`onlybash config init` writes one with examples). /model lists each discovering provider's <baseUrl>/models.")
	return exitOK
}

func readiness(cfg *config.Config, name string, ps config.ProviderSettings) string {
	if cfg.Configured(name) {
		if ps.Local {
			return "local server"
		}
		return "yes"
	}
	switch {
	case strings.EqualFold(ps.Auth, "chatgpt-oauth"):
		return "onlybash auth login " + name
	case ps.BaseURL == "":
		return "needs baseUrl"
	case len(ps.APIKeyEnv) > 0:
		return "$" + strings.Join(ps.APIKeyEnv, "|$")
	}
	return "onlybash auth login " + name
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func firstNonEmptyStr(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}
