package main

import (
	"time"

	"github.com/sidpo/nba-live/internal/analytics"
)

type throttle struct {
	every time.Duration
	dirty map[string]*analytics.Game
	last  map[string]time.Time
}

func newThrottle(every time.Duration) *throttle {
	return &throttle{every: every, dirty: map[string]*analytics.Game{}, last: map[string]time.Time{}}
}

func (t *throttle) mark(g *analytics.Game) { t.dirty[g.GameID] = g }

func (t *throttle) due(now time.Time, all bool) []*analytics.Game {
	var out []*analytics.Game
	for id, g := range t.dirty {
		if all || g.Status == analytics.StatusFinal || now.Sub(t.last[id]) >= t.every {
			out = append(out, g)
			delete(t.dirty, id)
			t.last[id] = now
		}
	}
	return out
}

func (t *throttle) pending() int { return len(t.dirty) }
