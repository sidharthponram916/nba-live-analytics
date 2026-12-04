package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/sidpo/nba-live/internal/events"
	"github.com/sidpo/nba-live/internal/kafka"
	"github.com/sidpo/nba-live/internal/synth"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: loadgen produce|ws [flags]")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	switch os.Args[1] {
	case "produce":
		produce(ctx, os.Args[2:])
	case "ws":
		wsClients(ctx, os.Args[2:])
	default:
		fmt.Fprintln(os.Stderr, "usage: loadgen produce|ws [flags]")
		os.Exit(2)
	}
}

func produce(ctx context.Context, args []string) {
	fs := flag.NewFlagSet("produce", flag.ExitOnError)
	brokers := fs.String("brokers", kafka.DefaultBrokers, "comma-separated Kafka brokers")
	topic := fs.String("topic", kafka.TopicEvents, "topic")
	games := fs.Int("games", 1000, "number of synthetic games")
	start := fs.Int("start", 0, "first game number (use a new range to avoid deduplication against earlier runs)")
	seed := fs.Uint64("seed", 1, "random seed")
	rate := fs.Int("rate", 0, "target events/second across all games (0 = as fast as possible)")
	fs.Parse(args)

	t0 := time.Now()
	all := make([][]events.Event, *games)
	total := 0
	for i := range all {
		all[i] = synth.Game(*start+i, *seed)
		total += len(all[i])
	}
	log.Printf("generated %d games, %d events in %s", *games, total, time.Since(t0).Round(time.Millisecond))

	client, err := kafka.NewClient(*brokers,
		kgo.DefaultProduceTopic(*topic),
		kgo.RequiredAcks(kgo.AllISRAcks()),
		kgo.ProducerLinger(5*time.Millisecond),
		kgo.MaxBufferedRecords(100_000),
	)
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	var sent, failed atomic.Int64
	var interval time.Duration
	if *rate > 0 {
		interval = time.Second / time.Duration(*rate)
	}
	t0 = time.Now()
	next := t0

	n := 0
	for idx := 0; n < total && ctx.Err() == nil; idx++ {
		for _, evs := range all {
			if idx >= len(evs) {
				continue
			}
			e := evs[idx]
			val, _ := json.Marshal(e)
			client.Produce(ctx, &kgo.Record{Key: e.Key(), Value: val}, func(_ *kgo.Record, err error) {
				if err != nil {
					failed.Add(1)
					return
				}
				sent.Add(1)
			})
			n++
			if interval > 0 {
				next = next.Add(interval)
				if d := time.Until(next); d > 0 {
					time.Sleep(d)
				}
			}
		}
	}
	if err := client.Flush(context.Background()); err != nil {
		log.Printf("flush: %v", err)
	}
	secs := time.Since(t0).Seconds()
	log.Printf("produced %d events (%d failed) in %.2fs: %.0f events/s", sent.Load(), failed.Load(), secs, float64(sent.Load())/secs)
}

func wsClients(ctx context.Context, args []string) {
	fs := flag.NewFlagSet("ws", flag.ExitOnError)
	url := fs.String("url", "ws://localhost:8080/ws", "WebSocket URL")
	clients := fs.Int("clients", 100, "concurrent connections")
	duration := fs.Duration("duration", 30*time.Second, "how long to stay connected")
	fs.Parse(args)

	ctx, cancel := context.WithTimeout(ctx, *duration)
	defer cancel()

	var (
		connected, failed, dropped atomic.Int64
		msgs, bytes                atomic.Int64
		mu                         sync.Mutex
		lat                        []time.Duration
		wg                         sync.WaitGroup
	)
	t0 := time.Now()
	for i := 0; i < *clients; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			conn, _, err := websocket.Dial(ctx, *url, nil)
			if err != nil {
				failed.Add(1)
				return
			}
			defer conn.CloseNow()
			conn.SetReadLimit(64 << 20)
			connected.Add(1)
			var local []time.Duration
			defer func() {
				mu.Lock()
				lat = append(lat, local...)
				mu.Unlock()
			}()
			for {
				_, b, err := conn.Read(ctx)
				if err != nil {
					if ctx.Err() == nil {
						dropped.Add(1)
					}
					return
				}
				now := time.Now()
				msgs.Add(1)
				bytes.Add(int64(len(b)))
				var m struct {
					Type string `json:"type"`
					Game struct {
						UpdatedAt int64 `json:"updated_at"`
					} `json:"game"`
				}
				if json.Unmarshal(b, &m) == nil && m.Type == "update" && m.Game.UpdatedAt > 0 {
					local = append(local, now.Sub(time.UnixMilli(m.Game.UpdatedAt)))
				}
			}
		}()
		if i%100 == 99 {
			time.Sleep(50 * time.Millisecond)
		}
	}

	go func() {
		for t := time.NewTicker(5 * time.Second); ; {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				log.Printf("ws: %d connected, %d messages so far", connected.Load()-dropped.Load(), msgs.Load())
			}
		}
	}()
	wg.Wait()

	secs := time.Since(t0).Seconds()
	log.Printf("ws: %d clients connected, %d failed to connect, %d dropped by server", connected.Load(), failed.Load(), dropped.Load())
	log.Printf("ws: %d messages (%.0f/s, %.1f MB/s total)", msgs.Load(), float64(msgs.Load())/secs, float64(bytes.Load())/secs/1e6)
	if len(lat) > 0 {
		slices.Sort(lat)
		p := func(q float64) time.Duration { return lat[int(q*float64(len(lat)-1))].Round(time.Millisecond) }
		log.Printf("ws: publish->client latency p50 %s p95 %s p99 %s max %s (%d samples)", p(0.5), p(0.95), p(0.99), p(1), len(lat))
	}
}
