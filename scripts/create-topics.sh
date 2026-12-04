#!/usr/bin/env bash
# Creates the project's Kafka topics (safe to re-run).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BROKERS="${BROKERS:-localhost:9092}"
"$ROOT/.tools/kafka/bin/kafka-topics.sh" --bootstrap-server "$BROKERS" --create --if-not-exists \
  --topic nba.pbp.events --partitions 6 --replication-factor 1
