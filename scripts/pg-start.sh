#!/usr/bin/env bash
# Runs a project-local Postgres on port 5433 with data in ./.data/postgres,
# using Homebrew postgresql@14 binaries. Local connections need no password.
# Stop with: ./scripts/pg-stop.sh
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BIN="${PG_BIN:-/opt/homebrew/opt/postgresql@14/bin}"
DATA="$ROOT/.data/postgres"
PORT="${PG_PORT:-5433}"

if [ ! -f "$DATA/PG_VERSION" ]; then
  echo "Initializing Postgres cluster (first run)..."
  "$BIN/initdb" -D "$DATA" -U postgres --auth=trust >/dev/null
fi

if "$BIN/pg_ctl" -D "$DATA" status >/dev/null 2>&1; then
  echo "Postgres already running on port $PORT"
else
  "$BIN/pg_ctl" -D "$DATA" -l "$ROOT/.data/postgres.log" \
    -o "-p $PORT -k /tmp -c listen_addresses=localhost" -w start
fi

"$BIN/psql" -h localhost -p "$PORT" -U postgres -d postgres -tAc \
  "select 1 from pg_database where datname='nba_live'" | grep -q 1 \
  || "$BIN/createdb" -h localhost -p "$PORT" -U postgres nba_live
echo "postgres://postgres@localhost:$PORT/nba_live"
