package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/sidpo/nba-live/internal/events"
	"github.com/sidpo/nba-live/internal/kafka"
)

func main() {
	brokers := flag.String("brokers", kafka.DefaultBrokers, "comma-separated Kafka brokers")
	topic := flag.String("topic", kafka.TopicEvents, "topic to produce to")
	speed := flag.Float64("speed", 1, "replay speed multiplier (1 = real game time, 0 = as fast as possible)")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: producer [flags] game.jsonl [game.jsonl ...]\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() == 0 || *speed < 0 {
		flag.Usage()
		os.Exit(2)
	}

	var games [][]events.Event
	for _, path := range flag.Args() {
		evs, err := events.ReadJSONLFile(path)
		if err != nil {
			log.Fatal(err)
		}
		if len(evs) > 0 {
			games = append(games, evs)
		}
	}

	client, err := kafka.NewClient(*brokers,
		kgo.DefaultProduceTopic(*topic),
		kgo.RequiredAcks(kgo.AllISRAcks()),
	)
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	var sent, failed atomic.Int64
	start := time.Now()
	var wg sync.WaitGroup
	for _, g := range games {
		wg.Add(1)
		go func(evs []events.Event) {
			defer wg.Done()
			replayGame(ctx, client, evs, *speed, &sent, &failed)
		}(g)
	}
	wg.Wait()

	if err := client.Flush(context.Background()); err != nil {
		log.Printf("flush: %v", err)
	}
	log.Printf("done: %d games, %d events sent, %d failed in %s",
		len(games), sent.Load(), failed.Load(), time.Since(start).Round(time.Millisecond))
	if failed.Load() > 0 {
		os.Exit(1)
	}
}

func replayGame(ctx context.Context, client *kgo.Client, evs []events.Event, speed float64, sent, failed *atomic.Int64) {
	first := evs[0]
	log.Printf("replaying %s (%s @ %s): %d events", first.GameID, first.AwayTeam, first.HomeTeam, len(evs))

	prev := first.ElapsedSecs()
	for _, e := range evs {
		if speed > 0 {
			if wait := (e.ElapsedSecs() - prev) / speed; wait > 0 {
				select {
				case <-ctx.Done():
					return
				case <-time.After(time.Duration(wait * float64(time.Second))):
				}
			}
			prev = e.ElapsedSecs()
		} else if ctx.Err() != nil {
			return
		}

		val, err := json.Marshal(e)
		if err != nil {
			log.Printf("%s: marshal: %v", e.ID(), err)
			failed.Add(1)
			continue
		}
		rec := &kgo.Record{
			Key:     e.Key(),
			Value:   val,
			Headers: []kgo.RecordHeader{{Key: "event_id", Value: []byte(e.ID())}},
		}
		client.Produce(ctx, rec, func(_ *kgo.Record, err error) {
			if err != nil {
				log.Printf("%s: produce: %v", e.ID(), err)
				failed.Add(1)
				return
			}
			sent.Add(1)
		})
	}
	log.Printf("finished %s: final %s %d - %s %d",
		first.GameID, evs[len(evs)-1].AwayTeam, evs[len(evs)-1].AwayScore,
		evs[len(evs)-1].HomeTeam, evs[len(evs)-1].HomeScore)
}
