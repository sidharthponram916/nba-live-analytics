package synth

import (
	"fmt"
	"math/rand/v2"

	"github.com/sidpo/nba-live/internal/events"
)

var teams = []string{"ATL", "BOS", "BKN", "CHA", "CHI", "CLE", "DAL", "DEN", "DET", "GSW",
	"HOU", "IND", "LAC", "LAL", "MEM", "MIA", "MIL", "MIN", "NOP", "NYK",
	"OKC", "ORL", "PHI", "PHX", "POR", "SAC", "SAS", "TOR", "UTA", "WAS"}

func Game(n int, seed uint64) []events.Event {
	r := rand.New(rand.NewPCG(seed, uint64(n)))
	home := teams[r.IntN(len(teams))]
	away := home
	for away == home {
		away = teams[r.IntN(len(teams))]
	}
	g := &gen{r: r, id: fmt.Sprintf("LT%07d", n), home: home, away: away}
	for period := 1; period <= 4 || g.hs == g.as; period++ {
		g.period(period)
	}
	return g.out
}

type gen struct {
	r          *rand.Rand
	id         string
	home, away string
	hs, as     int
	cur        int
	clock      float64
	out        []events.Event
}

func (g *gen) emit(typ events.Type, team string, player int, pts, shotValue int, desc string) {
	e := events.Event{
		GameID: g.id, EventNum: len(g.out) + 1, HomeTeam: g.home, AwayTeam: g.away,
		Period: g.cur, ClockSecs: g.clock, Type: typ, Team: team,
		Points: pts, ShotValue: shotValue, Description: desc,
	}
	if team == g.home {
		g.hs += pts
	} else if team == g.away {
		g.as += pts
	}
	e.HomeScore, e.AwayScore = g.hs, g.as
	if player > 0 {
		e.PlayerID = fmt.Sprintf("%s-%s-%d", g.id, team, player)
		e.PlayerName = fmt.Sprintf("%s Player %d", team, player)
	}
	g.out = append(g.out, e)
}

func (g *gen) period(p int) {
	g.cur = p
	g.clock = events.PeriodLength(p)
	g.emit(events.PeriodStart, "", 0, 0, 0, fmt.Sprintf("Start of period %d", p))
	offense := g.home
	if g.r.IntN(2) == 0 {
		offense = g.away
	}
	for {

		g.clock -= 8 + g.r.Float64()*14
		if g.clock <= 0 {
			break
		}
		g.clock = float64(int(g.clock*10)) / 10
		offense = g.possession(offense)
	}
	g.clock = 0
	g.emit(events.PeriodEnd, "", 0, 0, 0, fmt.Sprintf("End of period %d", p))
}

func (g *gen) possession(off string) string {
	def := g.home
	if off == g.home {
		def = g.away
	}
	shooter := 1 + g.r.IntN(10)
	switch x := g.r.Float64(); {
	case x < 0.13:
		g.emit(events.Turnover, off, shooter, 0, 0, "Turnover")
		if g.r.IntN(2) == 0 {
			g.emit(events.Steal, def, 1+g.r.IntN(10), 0, 0, "Steal")
		}
		return def
	case x < 0.22:
		g.emit(events.Foul, def, 1+g.r.IntN(10), 0, 0, "Shooting foul")
		for i := 0; i < 2; i++ {
			if g.r.Float64() < 0.78 {
				g.emit(events.FreeThrowMade, off, shooter, 1, 0, "Free throw made")
			} else {
				g.emit(events.FreeThrowMissed, off, shooter, 0, 0, "Free throw missed")
			}
		}
		return def
	}
	value := 2
	if g.r.Float64() < 0.4 {
		value = 3
	}
	pMake := 0.53
	if value == 3 {
		pMake = 0.36
	}
	if g.r.Float64() < pMake {
		g.emit(events.ShotMade, off, shooter, value, value, fmt.Sprintf("%d-pt shot made", value))
		return def
	}
	g.emit(events.ShotMissed, off, shooter, 0, value, fmt.Sprintf("%d-pt shot missed", value))
	if g.r.Float64() < 0.06 {
		g.emit(events.Block, def, 1+g.r.IntN(10), 0, 0, "Block")
	}
	if g.r.Float64() < 0.27 {
		g.emit(events.Rebound, off, 1+g.r.IntN(10), 0, 0, "Offensive rebound")
		return g.possession(off)
	}
	g.emit(events.Rebound, def, 1+g.r.IntN(10), 0, 0, "Defensive rebound")
	return def
}
