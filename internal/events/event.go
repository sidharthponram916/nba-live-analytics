package events

import (
	"errors"
	"fmt"
)

type Type string

const (
	PeriodStart     Type = "period_start"
	PeriodEnd       Type = "period_end"
	JumpBall        Type = "jump_ball"
	ShotMade        Type = "shot_made"
	ShotMissed      Type = "shot_missed"
	FreeThrowMade   Type = "free_throw_made"
	FreeThrowMissed Type = "free_throw_missed"
	Rebound         Type = "rebound"
	Turnover        Type = "turnover"
	Steal           Type = "steal"
	Block           Type = "block"
	Foul            Type = "foul"
	TechnicalFoul   Type = "technical_foul"
	Substitution    Type = "substitution"
	Timeout         Type = "timeout"
	Other           Type = "other"
)

type Event struct {
	GameID   string `json:"game_id"`
	EventNum int    `json:"event_num"`

	HomeTeam string `json:"home_team"`
	AwayTeam string `json:"away_team"`

	Period    int     `json:"period"`
	ClockSecs float64 `json:"clock_secs"`

	Type Type   `json:"type"`
	Team string `json:"team,omitempty"`

	PlayerID   string `json:"player_id,omitempty"`
	PlayerName string `json:"player_name,omitempty"`
	AssistID   string `json:"assist_id,omitempty"`
	AssistName string `json:"assist_name,omitempty"`

	Points    int `json:"points,omitempty"`
	ShotValue int `json:"shot_value,omitempty"`

	HomeScore int `json:"home_score"`
	AwayScore int `json:"away_score"`

	Description string `json:"description,omitempty"`
}

const (
	regulationPeriodSecs = 12 * 60
	overtimePeriodSecs   = 5 * 60
)

func PeriodLength(period int) float64 {
	if period <= 4 {
		return regulationPeriodSecs
	}
	return overtimePeriodSecs
}

func (e Event) ElapsedSecs() float64 {
	if e.Period <= 4 {
		return float64(e.Period-1)*regulationPeriodSecs + (regulationPeriodSecs - e.ClockSecs)
	}
	return 4*regulationPeriodSecs + float64(e.Period-5)*overtimePeriodSecs + (overtimePeriodSecs - e.ClockSecs)
}

func (e Event) Key() []byte { return []byte(e.GameID) }

func (e Event) ID() string { return fmt.Sprintf("%s:%d", e.GameID, e.EventNum) }

func (e Event) Validate() error {
	switch {
	case e.GameID == "":
		return errors.New("missing game_id")
	case e.EventNum <= 0:
		return fmt.Errorf("%s: event_num must be > 0", e.GameID)
	case e.Period < 1:
		return fmt.Errorf("%s: period must be >= 1", e.ID())
	case e.ClockSecs < 0 || e.ClockSecs > PeriodLength(e.Period):
		return fmt.Errorf("%s: clock_secs %.1f out of range for period %d", e.ID(), e.ClockSecs, e.Period)
	case e.Type == "":
		return fmt.Errorf("%s: missing type", e.ID())
	case e.Points < 0 || e.Points > 3:
		return fmt.Errorf("%s: points %d out of range", e.ID(), e.Points)
	case e.ShotValue != 0 && e.ShotValue != 2 && e.ShotValue != 3:
		return fmt.Errorf("%s: shot_value %d must be 2 or 3", e.ID(), e.ShotValue)
	}
	return nil
}
