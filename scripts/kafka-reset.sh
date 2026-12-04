#!/usr/bin/env bash
# Wipes all local Kafka data (topics, offsets). Stop Kafka first.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
rm -rf "$ROOT/.data/kafka" "$ROOT/.data/server.properties"
echo "Kafka data wiped."
