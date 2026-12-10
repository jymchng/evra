#!/usr/bin/env bash
# Seed a local EVRA server with a demo agent.
set -euo pipefail
BASE="${EVRA_BASE_URL:-http://localhost:8080}"
TOKEN="${EVRA_API_TOKEN:-}"
auth=()
[ -n "$TOKEN" ] && auth=(-H "Authorization: Bearer $TOKEN")

resp=$(curl -sf "${auth[@]}" -X POST "$BASE/v1/agents" \
  -H 'Content-Type: application/json' \
  -d '{
    "name":"research-agent",
    "description":"Autonomous research agent",
    "model":"'"${EVRA_MODEL:-claude-sonnet-5-5}"'",
    "provider":"'"${EVRA_PROVIDER:-anthropic}"'",
    "runtime":"freehand",
    "capabilities":["bash","delegation"],
    "execution":{"mode":"autonomous","max_runtime":1200,"max_budget":2.0}
  }')
printf '%s\n' "$resp"
printf '%s\n' "$resp" | sed -n 's/.*"id":"\([^"]*\)".*/\1/p'
