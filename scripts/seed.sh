#!/usr/bin/env bash
# Seed a local OnlyBash server with a demo agent.
set -euo pipefail
BASE="${ONLYBASH_BASE_URL:-http://localhost:8080}"
TOKEN="${ONLYBASH_API_TOKEN:-}"
auth=()
[ -n "$TOKEN" ] && auth=(-H "Authorization: Bearer $TOKEN")

resp=$(curl -sf "${auth[@]}" -X POST "$BASE/v1/agents" \
  -H 'Content-Type: application/json' \
  -d '{
    "name":"research-agent",
    "description":"Autonomous research agent",
    "model":"'"${ONLYBASH_MODEL:-claude-sonnet-5-5}"'",
    "provider":"'"${ONLYBASH_PROVIDER:-anthropic}"'",
    "runtime":"freehand",
    "capabilities":["bash","delegation"],
    "execution":{"mode":"autonomous","max_runtime":1200,"max_budget":2.0}
  }')
printf '%s\n' "$resp"
printf '%s\n' "$resp" | sed -n 's/.*"id":"\([^"]*\)".*/\1/p'
