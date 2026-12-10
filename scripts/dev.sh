#!/usr/bin/env bash
# Start EVRA locally with sane development defaults.
set -euo pipefail
cd "$(dirname "$0")/.."
export EVRA_TRANSPORT="${EVRA_TRANSPORT:-memory}"
export EVRA_EXECUTOR="${EVRA_EXECUTOR:-local}"
exec go run ./cmd/evra server "$@"
