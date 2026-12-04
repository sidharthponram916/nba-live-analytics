#!/usr/bin/env bash
# Downloads Kafka into ./.tools/kafka (gitignored). Needs Java 17+.
set -euo pipefail
VERSION="${KAFKA_VERSION:-4.4.0}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
[ -d "$ROOT/.tools/kafka" ] && { echo "Kafka already installed."; exit 0; }
mkdir -p "$ROOT/.tools" && cd "$ROOT/.tools"
curl -fL "https://downloads.apache.org/kafka/$VERSION/kafka_2.13-$VERSION.tgz" | tar xz
mv "kafka_2.13-$VERSION" kafka
echo "Kafka $VERSION installed in .tools/kafka"
