#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

cd "$ROOT"
BIN="$TMP/freshfish"
go build -o "$BIN" ./cmd/freshfish
exec go run ./eval scale -bin "$BIN" "$@"
