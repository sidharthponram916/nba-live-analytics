package store

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/sidpo/nba-live/internal/analytics"
	"github.com/sidpo/nba-live/internal/events"
)

func openTestDB(t *testing.T) *Postgres {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pg, err := OpenPostgres(ctx, url, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err := pg.Reset(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pg.Close)
	return pg
}

func TestIngestDeduplicatesAndRecovers(t *testing.T) {
	pg := openTestDB(t)
	ctx := context.Background()
	evs, err := events.ReadJSONLFile("../analytics/testdata/0022501194.jsonl")
	if err != nil {
		t.Fatal(err)
	}

	games := analytics.NewGames()
	apply := func(fresh []events.Event) []*analytics.Game {
		touched := map[string]*analytics.Game{}
		for _, e := range fresh {
			g, _ := games.Apply(e)
			touched[g.GameID] = g
		}
		var out []*analytics.Game
		for _, g := range touched {
			out = append(out, g)
		}
		return out
	}

	half := len(evs) / 2
	steps := []struct {
		batch []events.Event
		fresh int
	}{
		{evs[:half], half},
		{evs[half-50 : half+10], 10},
		{evs[half:], len(evs) - half - 10},
		{evs, 0},
	}
	for i, s := range steps {
		n, err := pg.Ingest(ctx, s.batch, apply)
		if err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
		if n != s.fresh {
			t.Errorf("step %d: %d fresh events, want %d", i, n, s.fresh)
		}
	}

	rebuilt := analytics.NewGames()
	n, err := pg.LoadEvents(ctx, func(e events.Event) { rebuilt.Apply(e) })
	if err != nil {
		t.Fatal(err)
	}
	if n != len(evs) {
		t.Fatalf("loaded %d events, want %d", n, len(evs))
	}
	live, again := games.Get(evs[0].GameID), rebuilt.Get(evs[0].GameID)
	if live.HomeScore != 132 || again.HomeScore != live.HomeScore || again.LastEventNum != live.LastEventNum {
		t.Fatalf("rebuilt state differs: live %d/%d, rebuilt %d/%d",
			live.HomeScore, live.LastEventNum, again.HomeScore, again.LastEventNum)
	}

	var status string
	var pts, players int
	if err := pg.pool.QueryRow(ctx, `SELECT status, home_score FROM games WHERE game_id = $1`, live.GameID).Scan(&status, &pts); err != nil {
		t.Fatal(err)
	}
	if err := pg.pool.QueryRow(ctx, `SELECT count(*) FROM player_stats WHERE game_id = $1`, live.GameID).Scan(&players); err != nil {
		t.Fatal(err)
	}
	if status != "final" || pts != 132 || players != len(live.Players) {
		t.Errorf("games row %s/%d, %d player rows (want final/132, %d)", status, pts, players, len(live.Players))
	}
}
