package events

import (
	"strings"
	"testing"
)

func TestElapsedSecs(t *testing.T) {
	cases := []struct {
		period int
		clock  float64
		want   float64
	}{
		{1, 720, 0},
		{1, 0, 720},
		{4, 0, 2880},
		{5, 300, 2880},
		{6, 0, 3480},
	}
	for _, c := range cases {
		got := Event{Period: c.period, ClockSecs: c.clock}.ElapsedSecs()
		if got != c.want {
			t.Errorf("period %d clock %.0f: got %.0f, want %.0f", c.period, c.clock, got, c.want)
		}
	}
}

func TestValidate(t *testing.T) {
	ok := Event{GameID: "G", EventNum: 1, Period: 1, ClockSecs: 700, Type: ShotMade, Points: 2}
	if err := ok.Validate(); err != nil {
		t.Fatalf("valid event rejected: %v", err)
	}
	bad := []Event{
		{EventNum: 1, Period: 1, Type: ShotMade},
		{GameID: "G", Period: 1, Type: ShotMade},
		{GameID: "G", EventNum: 1, Period: 0, Type: ShotMade},
		{GameID: "G", EventNum: 1, Period: 5, ClockSecs: 400, Type: ShotMade},
		{GameID: "G", EventNum: 1, Period: 1, ClockSecs: 10},
		{GameID: "G", EventNum: 1, Period: 1, ClockSecs: 10, Type: ShotMade, Points: 4},
	}
	for i, e := range bad {
		if e.Validate() == nil {
			t.Errorf("case %d: expected error", i)
		}
	}
}

func TestReadJSONLSortsAndValidates(t *testing.T) {
	in := `{"game_id":"G","event_num":2,"period":1,"clock_secs":600,"type":"rebound"}

{"game_id":"G","event_num":1,"period":1,"clock_secs":720,"type":"period_start"}
`
	evs, err := ReadJSONL(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 2 || evs[0].EventNum != 1 || evs[1].EventNum != 2 {
		t.Fatalf("unexpected result: %+v", evs)
	}

	if _, err := ReadJSONL(strings.NewReader(`{"game_id":"G","event_num":1}`)); err == nil {
		t.Fatal("expected validation error")
	}
}

func TestSampleGame(t *testing.T) {
	evs, err := ReadJSONLFile("testdata/sample_game.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	last := evs[len(evs)-1]
	if last.HomeScore != 4 || last.AwayScore != 2 {
		t.Fatalf("final score %d-%d, want 4-2", last.HomeScore, last.AwayScore)
	}
}
