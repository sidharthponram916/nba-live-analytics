package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sidpo/nba-live/internal/analytics"
	"github.com/sidpo/nba-live/internal/events"
)

const DefaultPostgresURL = "postgres://postgres@localhost:5433/nba_live"

const schema = `
CREATE TABLE IF NOT EXISTS events (
	game_id     text        NOT NULL,
	event_num   int         NOT NULL,
	payload     jsonb       NOT NULL,
	ingested_at timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (game_id, event_num)
);

CREATE TABLE IF NOT EXISTS games (
	game_id        text PRIMARY KEY,
	home_team      text        NOT NULL,
	away_team      text        NOT NULL,
	status         text        NOT NULL,
	period         int         NOT NULL,
	clock_secs     real        NOT NULL,
	home_score     int         NOT NULL,
	away_score     int         NOT NULL,
	last_event_num int         NOT NULL,
	snapshot       jsonb       NOT NULL,
	updated_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS player_stats (
	game_id   text NOT NULL REFERENCES games ON DELETE CASCADE,
	player_id text NOT NULL,
	team      text NOT NULL,
	name      text NOT NULL,
	pts int NOT NULL, fgm int NOT NULL, fga int NOT NULL, tpm int NOT NULL, tpa int NOT NULL,
	ftm int NOT NULL, fta int NOT NULL, oreb int NOT NULL, dreb int NOT NULL, reb int NOT NULL,
	ast int NOT NULL, stl int NOT NULL, blk int NOT NULL, tov int NOT NULL, pf int NOT NULL,
	PRIMARY KEY (game_id, player_id)
);
`

type Postgres struct {
	pool *pgxpool.Pool
}

func OpenPostgres(ctx context.Context, url string, wait time.Duration) (*Postgres, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(wait)
	for {
		err = pool.Ping(ctx)
		if err == nil || time.Now().After(deadline) || ctx.Err() != nil {
			break
		}
		time.Sleep(time.Second)
	}
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres: %w", err)
	}
	if _, err := pool.Exec(ctx, schema); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres schema: %w", err)
	}
	return &Postgres{pool: pool}, nil
}

func (p *Postgres) Close() { p.pool.Close() }

type ApplyFunc func(fresh []events.Event) []*analytics.Game

func (p *Postgres) Ingest(ctx context.Context, evs []events.Event, apply ApplyFunc) (fresh int, err error) {
	if len(evs) == 0 {
		return 0, nil
	}
	ids := make([]string, len(evs))
	nums := make([]int32, len(evs))
	payloads := make([]string, len(evs))
	for i, e := range evs {
		b, err := json.Marshal(e)
		if err != nil {
			return 0, err
		}
		ids[i], nums[i], payloads[i] = e.GameID, int32(e.EventNum), string(b)
	}

	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `
		INSERT INTO events (game_id, event_num, payload)
		SELECT * FROM unnest($1::text[], $2::int[], $3::jsonb[])
		ON CONFLICT DO NOTHING
		RETURNING game_id, event_num`, ids, nums, payloads)
	if err != nil {
		return 0, fmt.Errorf("insert events: %w", err)
	}
	inserted := map[string]bool{}
	for rows.Next() {
		var id string
		var num int32
		if err := rows.Scan(&id, &num); err != nil {
			rows.Close()
			return 0, err
		}
		inserted[fmt.Sprintf("%s:%d", id, num)] = true
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("insert events: %w", err)
	}

	var newEvs []events.Event
	for _, e := range evs {
		if inserted[e.ID()] {
			newEvs = append(newEvs, e)
			delete(inserted, e.ID())
		}
	}
	if len(newEvs) == 0 {
		return 0, tx.Commit(ctx)
	}

	if err := saveGames(ctx, tx, apply(newEvs)); err != nil {
		return 0, err
	}
	return len(newEvs), tx.Commit(ctx)
}

func (p *Postgres) SaveGames(ctx context.Context, games []*analytics.Game) error {
	if len(games) == 0 {
		return nil
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := saveGames(ctx, tx, games); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func saveGames(ctx context.Context, tx pgx.Tx, games []*analytics.Game) error {
	if len(games) == 0 {
		return nil
	}
	b := &pgx.Batch{}
	for _, g := range games {
		snap, err := json.Marshal(g)
		if err != nil {
			return err
		}
		b.Queue(`
			INSERT INTO games (game_id, home_team, away_team, status, period, clock_secs,
				home_score, away_score, last_event_num, snapshot, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, now())
			ON CONFLICT (game_id) DO UPDATE SET
				status = excluded.status, period = excluded.period, clock_secs = excluded.clock_secs,
				home_score = excluded.home_score, away_score = excluded.away_score,
				last_event_num = excluded.last_event_num, snapshot = excluded.snapshot,
				updated_at = now()`,
			g.GameID, g.HomeTeam, g.AwayTeam, string(g.Status), g.Period, g.ClockSecs,
			g.HomeScore, g.AwayScore, g.LastEventNum, snap)
		for _, pl := range g.Players {
			s := pl.Stats
			b.Queue(`
				INSERT INTO player_stats (game_id, player_id, team, name,
					pts, fgm, fga, tpm, tpa, ftm, fta, oreb, dreb, reb, ast, stl, blk, tov, pf)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)
				ON CONFLICT (game_id, player_id) DO UPDATE SET
					name = excluded.name, pts = excluded.pts, fgm = excluded.fgm, fga = excluded.fga,
					tpm = excluded.tpm, tpa = excluded.tpa, ftm = excluded.ftm, fta = excluded.fta,
					oreb = excluded.oreb, dreb = excluded.dreb, reb = excluded.reb, ast = excluded.ast,
					stl = excluded.stl, blk = excluded.blk, tov = excluded.tov, pf = excluded.pf`,
				g.GameID, pl.ID, pl.Team, pl.Name,
				s.PTS, s.FGM, s.FGA, s.TPM, s.TPA, s.FTM, s.FTA, s.OREB, s.DREB, s.REB,
				s.AST, s.STL, s.BLK, s.TOV, s.PF)
		}
	}
	if err := tx.SendBatch(ctx, b).Close(); err != nil {
		return fmt.Errorf("save games: %w", err)
	}
	return nil
}

func (p *Postgres) LoadEvents(ctx context.Context, fn func(events.Event)) (int, error) {
	rows, err := p.pool.Query(ctx, `SELECT payload FROM events ORDER BY game_id, event_num`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return n, err
		}
		var e events.Event
		if err := json.Unmarshal(raw, &e); err != nil {
			return n, fmt.Errorf("stored event %d: %w", n, err)
		}
		fn(e)
		n++
	}
	return n, rows.Err()
}

func (p *Postgres) Reset(ctx context.Context) error {
	_, err := p.pool.Exec(ctx, `TRUNCATE events, games, player_stats`)
	return err
}
