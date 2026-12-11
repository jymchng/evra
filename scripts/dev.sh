#!/usr/bin/env bash
# Start OnlyBash locally with sane development defaults.
set -euo pipefail
cd "$(dirname "$0")/.."
export ONLYBASH_TRANSPORT="${ONLYBASH_TRANSPORT:-memory}"
export ONLYBASH_EXECUTOR="${ONLYBASH_EXECUTOR:-local}"
exec go run ./cmd/onlybash server "$@"
