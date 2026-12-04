package synth

import (
	"testing"

	"github.com/sidpo/nba-live/internal/analytics"
)

func TestGamesAreValidAndConsistent(t *testing.T) {
	for n := 0; n < 200; n++ {
		evs := Game(n, 1)
		if len(evs) < 300 || len(evs) > 800 {
			t.Fatalf("game %d: %d events", n, len(evs))
		}
		g := analytics.NewGame(evs[0])
		for i, e := range evs {
			if err := e.Validate(); err != nil {
				t.Fatalf("game %d event %d: %v", n, i, err)
			}
			if !g.Apply(e) {
				t.Fatalf("game %d event %d rejected", n, i)
			}
		}
		if g.Status != analytics.StatusFinal {
			t.Fatalf("game %d: status %s after %d periods", n, g.Status, g.Period)
		}
		if g.Home.PTS != g.HomeScore || g.Away.PTS != g.AwayScore {
			t.Fatalf("game %d: team pts %d/%d vs score %d/%d", n, g.Home.PTS, g.Away.PTS, g.HomeScore, g.AwayScore)
		}
	}
	if a, b := Game(7, 1), Game(7, 1); a[len(a)-1] != b[len(b)-1] {
		t.Fatal("not deterministic")
	}
}
