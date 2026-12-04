package analytics

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/sidpo/nba-live/internal/events"
)

const fixtureGame = "testdata/0022501194.jsonl"

func loadFixture(t *testing.T) []events.Event {
	t.Helper()
	evs, err := events.ReadJSONLFile(fixtureGame)
	if err != nil {
		t.Fatal(err)
	}
	return evs
}

func replay(evs []events.Event) *Game {
	gs := NewGames()
	for _, e := range evs {
		gs.Apply(e)
	}
	return gs.Get(evs[0].GameID)
}

func TestMatchesOfficialBoxScore(t *testing.T) {
	var official struct {
		Players map[string]Stats `json:"players"`
		Teams   map[string]Stats `json:"teams"`
	}
	raw, err := os.ReadFile("testdata/0022501194_boxscore.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &official); err != nil {
		t.Fatal(err)
	}

	g := replay(loadFixture(t))
	seen := map[string]bool{}
	for _, p := range g.Players {
		seen[p.ID] = true
		want, ok := official.Players[p.ID]
		if !ok {
			t.Errorf("player %s (%s) not in official box score", p.ID, p.Name)
			continue
		}
		if p.Stats != want {
			t.Errorf("%s %s:\n got  %+v\n want %+v", p.Team, p.Name, p.Stats, want)
		}
	}
	for id, want := range official.Players {
		if !seen[id] && want != (Stats{}) {
			t.Errorf("player %s has official stats %+v but never appeared", id, want)
		}
	}

	for _, team := range []Team{g.Home, g.Away} {
		got, want := team.Stats, official.Teams[team.Team]
		if got.REB < want.REB || got.TOV < want.TOV {
			t.Errorf("%s team rebounds/turnovers below player totals: got %+v want %+v", team.Team, got, want)
		}
		got.OREB, got.DREB, got.REB, got.TOV = want.OREB, want.DREB, want.REB, want.TOV
		if got != want {
			t.Errorf("%s team:\n got  %+v\n want %+v", team.Team, got, want)
		}
	}
}

func TestFinalState(t *testing.T) {
	g := replay(loadFixture(t))
	if g.Status != StatusFinal || g.HomeScore != 132 || g.AwayScore != 101 {
		t.Fatalf("got %s %d-%d, want final 132-101", g.Status, g.HomeScore, g.AwayScore)
	}
	for _, tm := range []struct {
		team  Team
		score int
	}{{g.Home, g.HomeScore}, {g.Away, g.AwayScore}} {
		sum := 0
		for _, p := range tm.team.PeriodPoints {
			sum += p
		}
		if tm.team.PTS != tm.score || sum != tm.score {
			t.Errorf("%s: pts %d, period sum %d, score %d", tm.team.Team, tm.team.PTS, sum, tm.score)
		}
		if len(tm.team.PeriodPoints) != 4 {
			t.Errorf("%s: %d periods, want 4", tm.team.Team, len(tm.team.PeriodPoints))
		}
	}
	if last := g.Margin[len(g.Margin)-1]; last.Margin != 31 || last.Elapsed > 48*60 {
		t.Errorf("last margin point %+v", last)
	}
	if len(g.Recent) != RecentPlays {
		t.Errorf("recent plays: %d", len(g.Recent))
	}
}

func TestDuplicatesIgnored(t *testing.T) {
	evs := loadFixture(t)
	want, _ := json.Marshal(replay(evs))

	var doubled []events.Event
	for _, e := range evs {
		doubled = append(doubled, e, e)
	}
	doubled = append(doubled, evs...)

	got, _ := json.Marshal(replay(doubled))
	if string(got) != string(want) {
		t.Fatal("state differs after duplicate events")
	}
}

func TestGameFlow(t *testing.T) {
	n := 0
	ev := func(typ events.Type, team string, pts, home, away int) events.Event {
		n++
		return events.Event{
			GameID: "g", EventNum: n, HomeTeam: "HOM", AwayTeam: "AWY",
			Period: 1, ClockSecs: float64(720 - n), Type: typ, Team: team,
			PlayerID: team + "1", PlayerName: team + "1", Points: pts, ShotValue: max(pts, 2),
			HomeScore: home, AwayScore: away,
		}
	}
	plays := []events.Event{
		ev(events.ShotMade, "HOM", 2, 2, 0),
		ev(events.ShotMade, "AWY", 3, 2, 3),
		ev(events.ShotMissed, "AWY", 0, 2, 3),
		ev(events.Rebound, "AWY", 0, 2, 3),
		ev(events.ShotMade, "AWY", 2, 2, 5),
		ev(events.ShotMade, "HOM", 3, 5, 5),
		ev(events.ShotMissed, "HOM", 0, 5, 5),
		ev(events.Rebound, "AWY", 0, 5, 5),
		ev(events.ShotMade, "HOM", 2, 7, 5),
	}
	g := replay(plays)

	check := func(name string, got, want any) {
		t.Helper()
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
	check("lead changes", g.LeadChanges, 2)
	check("times tied", g.TimesTied, 1)
	check("run", g.Run, Run{Team: "HOM", Points: 5})
	check("away oreb/dreb", [2]int{g.Away.OREB, g.Away.DREB}, [2]int{1, 1})
	check("home largest lead", g.Home.LargestLead, 2)
	check("away largest lead", g.Away.LargestLead, 3)
	check("away 3pt", [2]int{g.Away.TPM, g.Away.TPA}, [2]int{1, 1})
	check("margin points", len(g.Margin), 5)
	check("period points", [2][]int{g.Home.PeriodPoints, g.Away.PeriodPoints}, [2][]int{{7}, {5}})
}

func BenchmarkApplyGame(b *testing.B) {
	evs, err := events.ReadJSONLFile(fixtureGame)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		replay(evs)
	}
	b.ReportMetric(float64(len(evs)*b.N)/b.Elapsed().Seconds(), "events/s")
}
