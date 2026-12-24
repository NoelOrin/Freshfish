#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

cd "$ROOT"
BIN="$TMP/agentguard"
go build -o "$BIN" ./cmd/agentguard
exec go run ./eval scale -bin "$BIN" "$@"
