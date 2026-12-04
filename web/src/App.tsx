import { useEffect, useMemo, useState } from "react";
import { useLiveGames, type Connection } from "./useLiveGames";
import { Scoreboard } from "./components/Scoreboard";
import { GameDetail } from "./components/GameDetail";

export function App() {
  const { games, connection } = useLiveGames();
  const list = useMemo(() => [...games.values()].sort((a, b) => a.game_id.localeCompare(b.game_id)), [games]);
  const [selected, setSelected] = useHashSelection();

  // Default to the first live game, else the first game.
  const current =
    (selected && games.get(selected)) || list.find((g) => g.status === "live") || list[0] || null;

  return (
    <div className="app">
      <header className="topbar">
        <h1>NBA Live</h1>
        <ConnectionPill state={connection} />
      </header>
      {list.length === 0 ? (
        <p className="empty">
          {connection === "live"
            ? "No games yet. Start the producer to replay some: go run ./cmd/producer -speed 10 data/games/*.jsonl"
            : "Connecting to the live server…"}
        </p>
      ) : (
        <>
          <Scoreboard games={list} selected={current?.game_id ?? null} onSelect={setSelected} />
          {current && <GameDetail game={current} />}
        </>
      )}
    </div>
  );
}

function ConnectionPill({ state }: { state: Connection }) {
  const label = { connecting: "Connecting", live: "Live", reconnecting: "Reconnecting" }[state];
  return (
    <span className={`conn conn-${state}`} role="status">
      <span className="conn-icon" aria-hidden>
        {state === "live" ? "●" : "↻"}
      </span>
      {label}
    </span>
  );
}

function useHashSelection(): [string | null, (id: string) => void] {
  const read = () => location.hash.match(/^#\/game\/(\w+)/)?.[1] ?? null;
  const [id, setId] = useState<string | null>(read);
  useEffect(() => {
    const onHash = () => setId(read());
    addEventListener("hashchange", onHash);
    return () => removeEventListener("hashchange", onHash);
  }, []);
  return [id, (next) => (location.hash = `#/game/${next}`)];
}
