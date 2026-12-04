#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BIN="${PG_BIN:-/opt/homebrew/opt/postgresql@14/bin}"
"$BIN/pg_ctl" -D "$ROOT/.data/postgres" stop
