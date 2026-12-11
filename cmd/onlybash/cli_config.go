package main

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/jymchng/onlybash/internal/config"
)

func init() { subcommands["config"] = runConfig }

const configUsage = `Usage:
  onlybash config                    Show the effective configuration and where it comes from
  onlybash config providers          List known providers and whether a key is available
  onlybash config path               Print the user settings file path
  onlybash config set KEY VALUE      Set a value in ~/.onlybash/settings.json
  onlybash config unset KEY          Remove a value

Keys (camelCase, as in Claude Code's settings.json):
  provider, model, mode, server, apiToken, apiAddr, dataDir, executor, sandboxImage,
  sandboxNetwork, transport, natsUrl, dbUrl, logLevel, logFormat, daemonIdleMinutes
  env.NAME                       environment variable for OnlyBash and its agents
  mcpServers.NAME                an MCP server entry (JSON); see "onlybash mcp help"
  enableAllProjectMcpServers, enabledMcpjsonServers, disabledMcpjsonServers
                                 approve project (.mcp.json) MCP servers
  providers.NAME.FIELD           define or override a provider. FIELD: title, api
                                 (openai|anthropic|codex), baseUrl, auth (apiKey|optional|
                                 none|chatgpt-oauth), apiKey, apiKeyEnv, apiKeyHelper,
                                 authHeader, headers.NAME, model, models, discoverModels,
                                 aliases, local, hidden, disabled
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
  onlybash config set model gpt-6-luna`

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
	files := "none (built-in defaults; create one with `onlybash config set`)"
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
	return exitOK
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
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", mark, name, ps.API, readiness(cfg, name, ps), dash(ps.Model), ps.Title)
	}
	_ = tw.Flush()
	fmt.Fprintln(stdout, "\nREADY: yes = usable now; otherwise what is missing. Add or override providers under \"providers\" in settings.json.")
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
