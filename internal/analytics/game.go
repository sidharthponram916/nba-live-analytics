package analytics

import (
	"github.com/sidpo/nba-live/internal/events"
)

type Status string

const (
	StatusLive  Status = "live"
	StatusBreak Status = "break"
	StatusFinal Status = "final"
)

type Stats struct {
	PTS  int `json:"pts"`
	FGM  int `json:"fgm"`
	FGA  int `json:"fga"`
	TPM  int `json:"tpm"`
	TPA  int `json:"tpa"`
	FTM  int `json:"ftm"`
	FTA  int `json:"fta"`
	OREB int `json:"oreb"`
	DREB int `json:"dreb"`
	REB  int `json:"reb"`
	AST  int `json:"ast"`
	STL  int `json:"stl"`
	BLK  int `json:"blk"`
	TOV  int `json:"tov"`
	PF   int `json:"pf"`
}

type Player struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Team string `json:"team"`
	Stats
}

type Team struct {
	Team string `json:"team"`
	Stats
	PeriodPoints []int `json:"period_points"`
	LargestLead  int   `json:"largest_lead"`
	Timeouts     int   `json:"timeouts"`
}

type Run struct {
	Team   string `json:"team"`
	Points int    `json:"points"`
}

type MarginPoint struct {
	Elapsed float64 `json:"t"`
	Margin  int     `json:"m"`
}

type Play struct {
	EventNum    int     `json:"event_num"`
	Period      int     `json:"period"`
	ClockSecs   float64 `json:"clock_secs"`
	Team        string  `json:"team,omitempty"`
	Type        string  `json:"type"`
	Points      int     `json:"points,omitempty"`
	HomeScore   int     `json:"home_score"`
	AwayScore   int     `json:"away_score"`
	Description string  `json:"description"`
}

const RecentPlays = 12

type Game struct {
	GameID       string  `json:"game_id"`
	HomeTeam     string  `json:"home_team"`
	AwayTeam     string  `json:"away_team"`
	Status       Status  `json:"status"`
	Period       int     `json:"period"`
	ClockSecs    float64 `json:"clock_secs"`
	HomeScore    int     `json:"home_score"`
	AwayScore    int     `json:"away_score"`
	LastEventNum int     `json:"last_event_num"`

	UpdatedAt int64 `json:"updated_at,omitempty"`

	Home    Team      `json:"home"`
	Away    Team      `json:"away"`
	Players []*Player `json:"players"`

	LeadChanges int           `json:"lead_changes"`
	TimesTied   int           `json:"times_tied"`
	Run         Run           `json:"run"`
	Margin      []MarginPoint `json:"margin"`
	Recent      []Play        `json:"recent"`

	players    map[string]*Player
	lastLeader int
	lastMiss   string
}

func NewGame(e events.Event) *Game {
	return &Game{
		GameID:   e.GameID,
		HomeTeam: e.HomeTeam,
		AwayTeam: e.AwayTeam,
		Status:   StatusLive,
		Period:   1,
		Home:     Team{Team: e.HomeTeam},
		Away:     Team{Team: e.AwayTeam},
		players:  map[string]*Player{},
	}
}

func (g *Game) Apply(e events.Event) bool {
	if e.GameID != g.GameID || e.EventNum <= g.LastEventNum {
		return false
	}
	g.LastEventNum = e.EventNum
	g.Period, g.ClockSecs = e.Period, e.ClockSecs

	team := g.team(e.Team)
	var st *Stats
	if team != nil {
		st = &team.Stats
	}
	var p *Player
	if e.PlayerID != "" && team != nil {
		p = g.player(e.PlayerID, e.PlayerName, e.Team)
	}

	add := func(f func(*Stats)) {
		if st != nil {
			f(st)
		}
		if p != nil {
			f(&p.Stats)
		}
	}

	switch e.Type {
	case events.PeriodStart:
		g.Status = StatusLive
	case events.PeriodEnd:
		if e.Period >= 4 && e.HomeScore != e.AwayScore {
			g.Status = StatusFinal
		} else {
			g.Status = StatusBreak
		}
	case events.ShotMade:
		pts := e.Points
		if pts == 0 {
			pts = e.ShotValue
		}
		add(func(s *Stats) {
			s.FGM++
			s.FGA++
			s.PTS += pts
			if e.ShotValue == 3 {
				s.TPM++
				s.TPA++
			}
		})
		if a := g.assister(e); a != nil && st != nil {
			a.AST++
			st.AST++
		}
		g.lastMiss = ""
	case events.ShotMissed:
		add(func(s *Stats) {
			s.FGA++
			if e.ShotValue == 3 {
				s.TPA++
			}
		})
		g.lastMiss = e.Team
	case events.FreeThrowMade:
		add(func(s *Stats) { s.FTM++; s.FTA++; s.PTS += e.Points })
		g.lastMiss = ""
	case events.FreeThrowMissed:
		add(func(s *Stats) { s.FTA++ })
		g.lastMiss = e.Team
	case events.Rebound:
		offensive := e.Team != "" && e.Team == g.lastMiss
		add(func(s *Stats) {
			s.REB++
			if offensive {
				s.OREB++
			} else {
				s.DREB++
			}
		})
		g.lastMiss = ""
	case events.Turnover:
		add(func(s *Stats) { s.TOV++ })
	case events.Steal:
		add(func(s *Stats) { s.STL++ })
	case events.Block:
		add(func(s *Stats) { s.BLK++ })
	case events.Foul:
		add(func(s *Stats) { s.PF++ })
	case events.Timeout:
		if team != nil {
			team.Timeouts++
		}
	}

	if e.Points > 0 && team != nil {
		g.score(e, team)
	}
	g.HomeScore, g.AwayScore = e.HomeScore, e.AwayScore

	if e.Type != events.Substitution && e.Description != "" {
		g.Recent = append(g.Recent, Play{
			EventNum: e.EventNum, Period: e.Period, ClockSecs: e.ClockSecs,
			Team: e.Team, Type: string(e.Type), Points: e.Points,
			HomeScore: e.HomeScore, AwayScore: e.AwayScore, Description: e.Description,
		})
		if n := len(g.Recent); n > RecentPlays {
			g.Recent = append([]Play(nil), g.Recent[n-RecentPlays:]...)
		}
	}
	return true
}

func (g *Game) score(e events.Event, team *Team) {
	for len(team.PeriodPoints) < e.Period {
		team.PeriodPoints = append(team.PeriodPoints, 0)
	}
	team.PeriodPoints[e.Period-1] += e.Points

	other := g.other(team)
	for len(other.PeriodPoints) < len(team.PeriodPoints) {
		other.PeriodPoints = append(other.PeriodPoints, 0)
	}

	if g.Run.Team == team.Team {
		g.Run.Points += e.Points
	} else {
		g.Run = Run{Team: team.Team, Points: e.Points}
	}

	margin := e.HomeScore - e.AwayScore
	g.Margin = append(g.Margin, MarginPoint{Elapsed: e.ElapsedSecs(), Margin: margin})
	g.Home.LargestLead = max(g.Home.LargestLead, margin)
	g.Away.LargestLead = max(g.Away.LargestLead, -margin)

	switch leader := sign(margin); {
	case leader == 0:
		if g.HomeScore != g.AwayScore {
			g.TimesTied++
		}
	case g.lastLeader != 0 && leader != g.lastLeader:
		g.LeadChanges++
		g.lastLeader = leader
	default:
		g.lastLeader = leader
	}
}

func (g *Game) team(code string) *Team {
	switch code {
	case g.HomeTeam:
		return &g.Home
	case g.AwayTeam:
		return &g.Away
	}
	return nil
}

func (g *Game) other(t *Team) *Team {
	if t == &g.Home {
		return &g.Away
	}
	return &g.Home
}

func (g *Game) player(id, name, team string) *Player {
	if p, ok := g.players[id]; ok {
		if p.Name == "" {
			p.Name = name
		}
		return p
	}
	p := &Player{ID: id, Name: name, Team: team}
	g.players[id] = p
	g.Players = append(g.Players, p)
	return p
}

func (g *Game) assister(e events.Event) *Stats {
	if g.team(e.Team) == nil {
		return nil
	}
	if e.AssistID != "" {
		return &g.player(e.AssistID, e.AssistName, e.Team).Stats
	}
	if e.AssistName == "" {
		return nil
	}
	var match *Player
	for _, p := range g.Players {
		if p.Team == e.Team && p.Name == e.AssistName {
			if match != nil {
				match = nil
				break
			}
			match = p
		}
	}
	if match != nil {
		return &match.Stats
	}
	return &g.player(e.Team+"|"+e.AssistName, e.AssistName, e.Team).Stats
}

func sign(n int) int {
	switch {
	case n > 0:
		return 1
	case n < 0:
		return -1
	}
	return 0
}
