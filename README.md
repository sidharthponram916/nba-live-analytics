# nba-live

Streams NBA play-by-play events through Kafka and computes live score, player, and team analytics, pushed to a React dashboard over WebSockets.

Historical games are replayed as if live (real game clock, with a speed multiplier).

## Layout

```
cmd/producer     replays play-by-play into Kafka
cmd/processor    consumes events, computes analytics, writes Postgres/Redis
cmd/wsserver     pushes updates to the dashboard
internal/        events (schema), kafka, store, analytics
data/            play-by-play data (raw/ is gitignored)
web/             React dashboard
scripts/         local infra helpers
```

## Local services (no Docker)

- Kafka 4.4 (KRaft, single node): `./scripts/kafka-install.sh` once, then `./scripts/kafka-start.sh` (listens on `localhost:9092`).
  To wipe all topics and offsets, stop Kafka and run `./scripts/kafka-reset.sh`.
- Postgres: `brew services start postgresql@14`
- Redis: built from source into `.tools/redis-stable` (`.tools/redis-stable/src/redis-server`)

Requires Java 17+ for Kafka.

## Getting game data

Play-by-play comes from stats.nba.com via the unofficial [`nba_api`](https://github.com/swar/nba_api) package, converted to our event format, one JSONL file per game in `data/games/` (gitignored).

```bash
python3 -m venv .venv && .venv/bin/pip install -r tools/requirements.txt
.venv/bin/python tools/fetch_games.py --season 2025-26 --date 2026-04-12   # one day
.venv/bin/python tools/fetch_games.py --game-id 0022501194                 # one game
```

## Replaying games

```bash
./scripts/create-topics.sh
go run ./cmd/producer -speed 10 data/games/*.jsonl   # 10x real time; -speed 0 = as fast as possible
```

## Processing

```bash
go run ./cmd/processor        # consumer group "nba-processor"; resumes from committed offsets
go run ./cmd/processor -v     # log every event, not just scoring plays
```
