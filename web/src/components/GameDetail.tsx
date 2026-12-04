import type { Game, Player, Team } from "../types";
import { clock, pct, periodLabel, statusText } from "../format";
import { GameFlow } from "./GameFlow";
import { useFlash } from "./Scoreboard";

export function GameDetail({ game: g }: { game: Game }) {
  return (
    <div className="detail">
      <ScoreHeader game={g} />
      <div className="grid-2">
        <GameFlow game={g} />
        <PlayFeed game={g} />
      </div>
      <TeamComparison game={g} />
      <div className="grid-2">
        <BoxScore team={g.away} players={g.players ?? []} />
        <BoxScore team={g.home} players={g.players ?? []} />
      </div>
    </div>
  );
}

function ScoreHeader({ game: g }: { game: Game }) {
  const flashAway = useFlash(g.away_score);
  const flashHome = useFlash(g.home_score);
  const periods = Math.max(4, g.period, g.home.period_points?.length ?? 0);
  const cols = Array.from({ length: periods }, (_, i) => i);
  const run = g.run.points >= 6 && g.status !== "final" ? g.run : null;

  return (
    <section className="card score-header">
      <div className="big-score">
        <div className="team-score">
          <span className="team-name">{g.away_team}</span>
          <span className={`hero${flashAway ? " flash" : ""}`}>{g.away_score}</span>
        </div>
        <div className="mid">
          <span className={`status-pill ${g.status}`}>
            {g.status === "live" && <span className="live-dot" aria-hidden />}
            {statusText(g)}
          </span>
          {run && (
            <span className="muted">
              {run.team} on a {run.points}-0 run
            </span>
          )}
        </div>
        <div className="team-score">
          <span className={`hero${flashHome ? " flash" : ""}`}>{g.home_score}</span>
          <span className="team-name">{g.home_team}</span>
        </div>
      </div>
      <table className="stats line-score">
        <thead>
          <tr>
            <th />
            {cols.map((i) => (
              <th key={i}>{periodLabel(i + 1)}</th>
            ))}
            <th>T</th>
          </tr>
        </thead>
        <tbody>
          {[g.away, g.home].map((t) => (
            <tr key={t.team}>
              <th scope="row">{t.team}</th>
              {cols.map((i) => (
                <td key={i}>{i < (t.period_points?.length ?? 0) ? t.period_points![i] : i < g.period ? 0 : "–"}</td>
              ))}
              <td className="strong">{t.pts}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}

const COMPARE: { label: string; value: (t: Team) => string; num: (t: Team) => number; lowerBetter?: boolean }[] = [
  { label: "Field goals", value: (t) => `${t.fgm}-${t.fga} (${pct(t.fgm, t.fga)})`, num: (t) => (t.fga ? t.fgm / t.fga : 0) },
  { label: "3-pointers", value: (t) => `${t.tpm}-${t.tpa} (${pct(t.tpm, t.tpa)})`, num: (t) => (t.tpa ? t.tpm / t.tpa : 0) },
  { label: "Free throws", value: (t) => `${t.ftm}-${t.fta} (${pct(t.ftm, t.fta)})`, num: (t) => (t.fta ? t.ftm / t.fta : 0) },
  { label: "Rebounds (off)", value: (t) => `${t.reb} (${t.oreb})`, num: (t) => t.reb },
  { label: "Assists", value: (t) => `${t.ast}`, num: (t) => t.ast },
  { label: "Steals", value: (t) => `${t.stl}`, num: (t) => t.stl },
  { label: "Blocks", value: (t) => `${t.blk}`, num: (t) => t.blk },
  { label: "Turnovers", value: (t) => `${t.tov}`, num: (t) => t.tov, lowerBetter: true },
  { label: "Fouls", value: (t) => `${t.pf}`, num: (t) => t.pf, lowerBetter: true },
  { label: "Largest lead", value: (t) => `${t.largest_lead}`, num: (t) => t.largest_lead },
];

function TeamComparison({ game: g }: { game: Game }) {
  return (
    <section className="card">
      <header className="card-head">
        <h3>Team stats</h3>
      </header>
      <table className="stats compare">
        <thead>
          <tr>
            <th>{g.away_team}</th>
            <th />
            <th>{g.home_team}</th>
          </tr>
        </thead>
        <tbody>
          {COMPARE.map((row) => {
            const a = row.num(g.away);
            const h = row.num(g.home);
            const better = a === h ? 0 : (a > h) !== !!row.lowerBetter ? -1 : 1; // -1 away, 1 home
            return (
              <tr key={row.label}>
                <td className={better === -1 ? "strong" : ""}>{row.value(g.away)}</td>
                <th scope="row" className="muted">{row.label}</th>
                <td className={better === 1 ? "strong" : ""}>{row.value(g.home)}</td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </section>
  );
}

function BoxScore({ team, players }: { team: Team; players: Player[] }) {
  const rows = players
    .filter((p) => p.team === team.team)
    .sort((a, b) => b.pts - a.pts || b.reb + b.ast - (a.reb + a.ast));
  return (
    <section className="card">
      <header className="card-head">
        <h3>{team.team} box score</h3>
      </header>
      <div className="scroll-x">
        <table className="stats box">
          <thead>
            <tr>
              <th className="left">Player</th>
              <th>PTS</th>
              <th>REB</th>
              <th>AST</th>
              <th>FG</th>
              <th>3PT</th>
              <th>FT</th>
              <th>STL</th>
              <th>BLK</th>
              <th>TO</th>
              <th>PF</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((p) => (
              <tr key={p.id}>
                <th scope="row" className="left">{p.name}</th>
                <td className="strong">{p.pts}</td>
                <td>{p.reb}</td>
                <td>{p.ast}</td>
                <td>{p.fgm}-{p.fga}</td>
                <td>{p.tpm}-{p.tpa}</td>
                <td>{p.ftm}-{p.fta}</td>
                <td>{p.stl}</td>
                <td>{p.blk}</td>
                <td>{p.tov}</td>
                <td>{p.pf}</td>
              </tr>
            ))}
          </tbody>
          <tfoot>
            <tr>
              <th scope="row" className="left">Team</th>
              <td className="strong">{team.pts}</td>
              <td>{team.reb}</td>
              <td>{team.ast}</td>
              <td>{team.fgm}-{team.fga}</td>
              <td>{team.tpm}-{team.tpa}</td>
              <td>{team.ftm}-{team.fta}</td>
              <td>{team.stl}</td>
              <td>{team.blk}</td>
              <td>{team.tov}</td>
              <td>{team.pf}</td>
            </tr>
          </tfoot>
        </table>
      </div>
    </section>
  );
}

function PlayFeed({ game: g }: { game: Game }) {
  const plays = [...(g.recent ?? [])].reverse();
  return (
    <section className="card">
      <header className="card-head">
        <h3>Play-by-play</h3>
        <span className="muted">Latest {plays.length}</span>
      </header>
      <ol className="feed" aria-live="polite">
        {plays.map((p) => (
          <li key={p.event_num} className={p.points ? "scoring" : ""}>
            <span className="feed-time">
              {periodLabel(p.period)} {clock(p.clock_secs)}
            </span>
            <span className="feed-team">{p.team ?? ""}</span>
            <span className="feed-desc">{p.description}</span>
            <span className="feed-score num">
              {p.away_score}-{p.home_score}
            </span>
          </li>
        ))}
      </ol>
    </section>
  );
}
