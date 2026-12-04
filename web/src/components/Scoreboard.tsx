import { useEffect, useRef, useState } from "react";
import type { Game } from "../types";
import { statusText } from "../format";

/** A strip of compact game cards; clicking one selects it. */
export function Scoreboard({
  games,
  selected,
  onSelect,
}: {
  games: Game[];
  selected: string | null;
  onSelect: (id: string) => void;
}) {
  return (
    <nav className="scoreboard" aria-label="Games">
      {games.map((g) => (
        <GameCard key={g.game_id} game={g} active={g.game_id === selected} onSelect={onSelect} />
      ))}
    </nav>
  );
}

function GameCard({ game: g, active, onSelect }: { game: Game; active: boolean; onSelect: (id: string) => void }) {
  const flash = useFlash(g.home_score + g.away_score);
  const homeWin = g.status === "final" && g.home_score > g.away_score;
  const awayWin = g.status === "final" && g.away_score > g.home_score;
  return (
    <button
      className={`game-card${active ? " active" : ""}${flash ? " flash" : ""}`}
      onClick={() => onSelect(g.game_id)}
      aria-pressed={active}
    >
      <span className={`gc-status ${g.status}`}>
        {g.status === "live" && <span className="live-dot" aria-hidden />}
        {statusText(g)}
      </span>
      <span className={`gc-row${g.status === "final" && !awayWin ? " lost" : ""}`}>
        <span>{g.away_team}</span>
        <span className="num">{g.away_score}</span>
      </span>
      <span className={`gc-row${g.status === "final" && !homeWin ? " lost" : ""}`}>
        <span>{g.home_team}</span>
        <span className="num">{g.home_score}</span>
      </span>
    </button>
  );
}

/** True briefly whenever value changes (but not on first render). */
export function useFlash(value: number, ms = 900): boolean {
  const [on, setOn] = useState(false);
  const prev = useRef(value);
  useEffect(() => {
    if (prev.current === value) return;
    prev.current = value;
    setOn(true);
    const t = setTimeout(() => setOn(false), ms);
    return () => clearTimeout(t);
  }, [value, ms]);
  return on;
}
