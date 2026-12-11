#!/usr/bin/env bash
# cli-smoke.sh — run every onlybash CLI command once and record the result.
#
#   scripts/cli-smoke.sh [path/to/onlybash] [log file]
#
# Model-backed commands (run, task, chat) use the per-user daemon and your
# configured provider, so they cost a few cents. Commands that write
# settings or credentials (config set, auth login/logout, mcp add/remove)
# run against a throwaway ONLYBASH_HOME and project folder: your own
# ~/.onlybash is only read. Prints PASS/FAIL per command and exits 1 if any
# failed.
set -u
B=${1:-onlybash}
LOG=${2:-cli-smoke.log}
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
FAKEHOME=$WORK/home
PROJ=$WORK/project
mkdir -p "$FAKEHOME" "$PROJ"
(cd "$PROJ" && git init -q && echo hi >a.txt && git add . && git -c user.email=s@s -c user.name=s commit -qm init)

pass=0
failed=()
: >"$LOG.tmp"

# step NAME EXPECT_EXIT MATCH -- command...: MATCH is an extended regex the
# output must contain ("" for none).
step() {
	local name=$1 want=$2 match=$3
	shift 4
	local out code
	out=$("$@" 2>&1)
	code=$?
	local ok=1
	[ "$code" = "$want" ] || ok=0
	if [ -n "$match" ] && ! grep -Eq -- "$match" <<<"$out"; then ok=0; fi
	{
		echo "\$ onlybash ${name}"
		head -n 12 <<<"$out" | sed 's/^/  /'
		[ "$(wc -l <<<"$out")" -gt 12 ] && echo "  … ($(wc -l <<<"$out") lines)"
		if [ $ok = 1 ]; then echo "→ exit $code · PASS"; else echo "→ exit $code (want $want, match /$match/) · FAIL"; fi
		echo
	} >>"$LOG.tmp"
	if [ $ok = 1 ]; then pass=$((pass + 1)); else failed+=("$name"); fi
	LAST=$out
}

# Top level.
step "help" 0 "Usage:" -- "$B" help
step "--help" 0 "Usage:" -- "$B" --help
step "version" 0 "onlybash" -- "$B" version
step "bogus (unknown command)" 2 "unknown command" -- "$B" bogus

# Daemon lifecycle; --help must not act.
step "stop --help" 0 "usage: onlybash stop" -- "$B" stop --help
step "restart --help" 0 "usage: onlybash restart" -- "$B" restart --help
step "restart" 0 "daemon restarted" -- "$B" restart
step "status" 0 "daemon: +running" -- "$B" status
step "logs" 0 "daemon listening" -- "$B" logs

# Settings, credentials, skills, MCP: throwaway home and project.
iso() { (cd "$PROJ" && ONLYBASH_HOME=$FAKEHOME "$@"); }
step "config" 0 "" -- iso "$B" config
step "config path" 0 "$FAKEHOME" -- iso "$B" config path
step "config init --print" 0 "discoverModels" -- iso "$B" config init --print
step "config init" 0 "wrote" -- iso "$B" config init
step "config init (exists)" 1 "already exists" -- iso "$B" config init
step "config env" 0 "ONLYBASH_MAX_RETRIES" -- iso "$B" config env
step "config env --all" 0 "CLAUDE_CODE_SHELL_PREFIX" -- iso "$B" config env --all
step "config providers" 0 "chatgpt" -- iso "$B" config providers
step "config set logLevel debug" 0 "" -- iso "$B" config set logLevel debug
step "config (shows logLevel)" 0 "debug" -- iso "$B" config
step "config unset logLevel" 0 "" -- iso "$B" config unset logLevel
step "auth" 0 "" -- iso "$B" auth
step "auth login openrouter --key …" 0 "" -- iso "$B" auth login openrouter --key sk-or-smoke-test
step "auth (shows openrouter)" 0 "openrouter" -- iso "$B" auth
step "auth logout openrouter" 0 "" -- iso "$B" auth logout openrouter
step "skills" 0 "" -- iso "$B" skills
step "skills path" 0 "skills" -- iso "$B" skills path
step "mcp add smoke-echo cat" 0 "" -- iso "$B" mcp add smoke-echo cat
step "mcp get smoke-echo" 0 "smoke-echo" -- iso "$B" mcp get smoke-echo
step "mcp add-json -s project smoke-proj …" 0 "" -- iso "$B" mcp add-json -s project smoke-proj '{"type":"stdio","command":"cat"}'
step "mcp approve smoke-proj" 0 "" -- iso "$B" mcp approve smoke-proj
step "mcp deny smoke-proj" 0 "" -- iso "$B" mcp deny smoke-proj
step "mcp list" 0 "smoke-echo" -- iso timeout 60 "$B" mcp list
step "mcp remove smoke-echo" 0 "" -- iso "$B" mcp remove smoke-echo
step "mcp remove -s project smoke-proj" 0 "" -- iso "$B" mcp remove -s project smoke-proj

# Agents, sessions, tasks against the daemon.
step "agent create --name cli-smoke" 0 "agt_" -- "$B" agent create --name cli-smoke --json
AGENT=$(jq -r .id <<<"$LAST")
step "agent list" 0 "cli-smoke" -- "$B" agent list
step "agent get" 0 "cli-smoke" -- "$B" agent get "$AGENT"
step "session create" 0 "ses_" -- "$B" session create --agent "$AGENT" --json
SESSION=$(jq -r .session_id <<<"$LAST")
step "session list" 0 "$SESSION" -- "$B" session list
step "session get" 0 "$SESSION" -- "$B" session get "$SESSION"
step "run \"Say only: pong\"" 0 "pong" -- timeout 180 "$B" run --agent "$AGENT" "Say only: pong"
step "task submit" 0 "tsk_" -- "$B" task submit --agent "$AGENT" --json "Say only: ping"
TASK=$(jq -r .task_id <<<"$LAST")
step "task watch" 0 "" -- timeout 180 "$B" task watch "$TASK"
step "task get" 0 "COMPLETED" -- "$B" task get "$TASK"
step "task result" 0 "ping" -- "$B" task result "$TASK"
step "task list --agent" 0 "$TASK" -- "$B" task list --agent "$AGENT"
step "task submit (to cancel)" 0 "tsk_" -- "$B" task submit --agent "$AGENT" --json "Run the shell command: sleep 60"
TASK2=$(jq -r .task_id <<<"$LAST")
sleep 3
step "task cancel" 0 "" -- "$B" task cancel "$TASK2"
sleep 2
step "task get (cancelled)" 0 "CANCELLED" -- "$B" task get "$TASK2"
TSESSION=$("$B" task get --json "$TASK" | jq -r .session_id)
step "session transcript (the task's session)" 0 "ping" -- "$B" session transcript "$TSESSION"
step "chat --json (plain, stdin)" 0 "pong" -- bash -c "cd '$PROJ' && printf 'Say only: pong\n/exit\n' | timeout 180 '$B' chat --json"
step "session close" 0 "" -- "$B" session close "$SESSION"
step "agent delete" 0 "deleted" -- "$B" agent delete "$AGENT"

# The server, on its own port.
PORT=18$((RANDOM % 900 + 100))
"$B" server --addr 127.0.0.1:$PORT >"$WORK/server.log" 2>&1 &
SPID=$!
sleep 3
step "server --addr (GET /healthz)" 0 "ok" -- curl -fsS http://127.0.0.1:$PORT/healthz
kill $SPID 2>/dev/null
wait $SPID 2>/dev/null

step "update --check" 0 "" -- timeout 60 "$B" update --check
step "stop" 0 "daemon stopped" -- "$B" stop
step "status (stopped)" 0 "not running" -- "$B" status

{
	echo "# onlybash CLI smoke test — $(date -u +%Y-%m-%dT%H:%MZ) — $("$B" version)"
	echo "# $pass passed, ${#failed[@]} failed${failed:+: ${failed[*]}}"
	echo
	cat "$LOG.tmp"
} >"$LOG"
rm -f "$LOG.tmp"
echo "$pass passed, ${#failed[@]} failed${failed:+: ${failed[*]}}" >&2
[ ${#failed[@]} = 0 ]
