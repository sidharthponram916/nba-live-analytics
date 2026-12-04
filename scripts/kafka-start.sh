#!/usr/bin/env bash
# Runs a single-node Kafka (KRaft mode) natively, with data kept in ./.data/kafka.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
KAFKA="$ROOT/.tools/kafka"
DATA="$ROOT/.data/kafka"
CONF="$ROOT/.data/server.properties"

mkdir -p "$DATA"
sed "s#^log.dirs=.*#log.dirs=$DATA#" "$KAFKA/config/server.properties" > "$CONF"

if [ ! -f "$DATA/meta.properties" ]; then
  echo "Formatting Kafka storage (first run)..."
  "$KAFKA/bin/kafka-storage.sh" format --standalone \
    -t "$("$KAFKA/bin/kafka-storage.sh" random-uuid)" -c "$CONF"
fi

exec "$KAFKA/bin/kafka-server-start.sh" "$CONF"
