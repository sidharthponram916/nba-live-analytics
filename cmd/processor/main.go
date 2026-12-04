package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"os"
	"os/signal"
	"slices"
	"syscall"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/sidpo/nba-live/internal/analytics"
	"github.com/sidpo/nba-live/internal/events"
	"github.com/sidpo/nba-live/internal/kafka"
	"github.com/sidpo/nba-live/internal/store"
)

func main() {
	brokers := flag.String("brokers", kafka.DefaultBrokers, "comma-separated Kafka brokers")
	topic := flag.String("topic", kafka.TopicEvents, "topic to consume")
	group := flag.String("group", kafka.GroupProcessor, "consumer group id")
	dbURL := flag.String("db", envOr("DATABASE_URL", store.DefaultPostgresURL), "Postgres URL (env DATABASE_URL)")
	redisAddr := flag.String("redis", envOr("REDIS_ADDR", store.DefaultRedisAddr), "Redis address (env REDIS_ADDR)")
	reset := flag.Bool("reset", false, "delete all stored games and events before starting")
	statsEvery := flag.Duration("stats", 5*time.Second, "how often to log throughput and latency (0 = never)")
	saveEvery := flag.Duration("save-every", 5*time.Second, "max rate of game/player row writes to Postgres, per game")
	publishEvery := flag.Duration("publish-every", 200*time.Millisecond, "max rate of snapshot publishes to Redis, per game")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pg, err := store.OpenPostgres(ctx, *dbURL, 30*time.Second)
	if err != nil {
		log.Fatal(err)
	}
	defer pg.Close()
	cache, err := store.OpenRedis(ctx, *redisAddr)
	if err != nil {
		log.Fatalf("redis: %v", err)
	}
	defer cache.Close()

	if *reset {
		if err := pg.Reset(ctx); err != nil {
			log.Fatal(err)
		}
		if err := cache.Reset(ctx); err != nil {
			log.Fatal(err)
		}
		log.Printf("reset: cleared Postgres and Redis (Kafka offsets untouched; use a new -group to reprocess)")
	}

	games := analytics.NewGames()
	start := time.Now()
	n, err := pg.LoadEvents(ctx, func(e events.Event) { games.Apply(e) })
	if err != nil {
		log.Fatalf("recover: %v", err)
	}
	if err := pg.SaveGames(ctx, games.All()); err != nil {
		log.Fatalf("recover: save games: %v", err)
	}
	if err := cache.Publish(ctx, games.All()); err != nil {
		log.Printf("recover: refresh cache: %v", err)
	}
	log.Printf("recovered %d games from %d stored events in %s", games.Len(), n, time.Since(start).Round(time.Millisecond))

	client, err := kafka.NewClient(*brokers,
		kgo.ConsumerGroup(*group),
		kgo.ConsumeTopics(*topic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.DisableAutoCommit(),

		kgo.BlockRebalanceOnPoll(),

		kgo.SessionTimeout(10*time.Second),
		kgo.HeartbeatInterval(3*time.Second),
	)
	if err != nil {
		log.Fatal(err)
	}

	p := &processor{pg: pg, cache: cache, games: games, stats: newStats(),
		save: newThrottle(*saveEvery), publish: newThrottle(*publishEvery)}
	log.Printf("consuming %s as group %s", *topic, *group)

	var tick <-chan time.Time
	if *statsEvery > 0 {
		t := time.NewTicker(*statsEvery)
		defer t.Stop()
		tick = t.C
	}
	for {

		pollCtx, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
		fetches := client.PollRecords(pollCtx, 2000)
		cancel()
		if fetches.IsClientClosed() || ctx.Err() != nil {
			break
		}
		fetches.EachError(func(t string, part int32, err error) {
			if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
				log.Printf("fetch %s[%d]: %v", t, part, err)
			}
		})

		p.handle(fetches.Records())

		if err := client.CommitUncommittedOffsets(ctx); err != nil && ctx.Err() == nil {
			log.Printf("commit: %v", err)
		}
		client.AllowRebalance()

		select {
		case <-tick:
			p.stats.log()
		default:
		}
	}

	if err := client.CommitUncommittedOffsets(context.Background()); err != nil {
		log.Printf("final commit: %v", err)
	}
	client.AllowRebalance()
	client.Close()
	p.flush()
	p.stats.log()
	log.Printf("stopped")
}

type processor struct {
	pg    *store.Postgres
	cache *store.Cache
	games *analytics.Games
	stats *stats

	save    *throttle
	publish *throttle
}

func (p *processor) handle(recs []*kgo.Record) {
	if len(recs) == 0 {
		p.publishDue(false)
		return
	}
	evs := make([]events.Event, 0, len(recs))
	for _, r := range recs {
		var e events.Event
		err := json.Unmarshal(r.Value, &e)
		if err == nil {
			err = e.Validate()
		}
		if err != nil {

			log.Printf("skip %s[%d]@%d: %v", r.Topic, r.Partition, r.Offset, err)
			p.stats.bad++
			continue
		}
		evs = append(evs, e)
	}

	apply := func(fresh []events.Event) []*analytics.Game {
		for _, e := range fresh {
			g, changed := p.games.Apply(e)
			if !changed {
				continue
			}
			p.save.mark(g)
			p.publish.mark(g)
			if g.Status == analytics.StatusFinal && e.Type == events.PeriodEnd {
				log.Printf("final %s: %s %d @ %s %d", g.GameID, g.AwayTeam, g.AwayScore, g.HomeTeam, g.HomeScore)
			}
		}
		return p.save.due(time.Now(), false)
	}

	ingestCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	fresh, err := p.pg.Ingest(ingestCtx, evs, apply)
	cancel()
	if err != nil {
		log.Fatalf("ingest failed, exiting so restart can recover from Postgres: %v", err)
	}

	p.publishDue(false)

	now := time.Now()
	p.stats.fresh += fresh
	p.stats.dupes += len(evs) - fresh
	for _, r := range recs {
		p.stats.latency = append(p.stats.latency, now.Sub(r.Timestamp))
	}
}

func (p *processor) publishDue(all bool) {
	now := time.Now()
	due := p.publish.due(now, all)
	if len(due) == 0 {
		return
	}
	for _, g := range due {
		g.UpdatedAt = now.UnixMilli()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := p.cache.Publish(ctx, due); err != nil {
		log.Printf("publish: %v", err)
	}
}

func (p *processor) flush() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if games := p.save.due(time.Now(), true); len(games) > 0 {
		if err := p.pg.SaveGames(ctx, games); err != nil {
			log.Printf("flush: save games: %v", err)
		}
	}
	p.publishDue(true)
}

type stats struct {
	since             time.Time
	fresh, dupes, bad int
	latency           []time.Duration
}

func newStats() *stats { return &stats{since: time.Now()} }

func (s *stats) log() {
	n := s.fresh + s.dupes + s.bad
	if n == 0 {
		s.since = time.Now()
		return
	}
	secs := time.Since(s.since).Seconds()
	slices.Sort(s.latency)
	pct := func(q float64) time.Duration {
		return s.latency[int(q*float64(len(s.latency)-1))].Round(time.Millisecond)
	}
	log.Printf("stats: %d events (%.0f/s): %d new, %d duplicate, %d bad | latency p50 %s p99 %s max %s",
		n, float64(n)/secs, s.fresh, s.dupes, s.bad, pct(0.5), pct(0.99), pct(1))
	*s = stats{since: time.Now(), latency: s.latency[:0]}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
