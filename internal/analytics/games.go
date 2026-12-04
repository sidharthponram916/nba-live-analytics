package analytics

import (
	"sort"

	"github.com/sidpo/nba-live/internal/events"
)

type Games struct {
	byID map[string]*Game
}

func NewGames() *Games { return &Games{byID: map[string]*Game{}} }

func (gs *Games) Apply(e events.Event) (*Game, bool) {
	g, ok := gs.byID[e.GameID]
	if !ok {
		g = NewGame(e)
		gs.byID[e.GameID] = g
	}
	return g, g.Apply(e)
}

func (gs *Games) Get(id string) *Game { return gs.byID[id] }

func (gs *Games) All() []*Game {
	out := make([]*Game, 0, len(gs.byID))
	for _, g := range gs.byID {
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].GameID < out[j].GameID })
	return out
}

func (gs *Games) Len() int { return len(gs.byID) }
