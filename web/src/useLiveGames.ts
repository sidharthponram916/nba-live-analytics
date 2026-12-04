import { useEffect, useRef, useState } from "react";
import type { Game, ServerMessage } from "./types";

export type Connection = "connecting" | "live" | "reconnecting";

/**
 * Subscribes to the wsserver and keeps every game's latest snapshot.
 *
 * - Reconnects with exponential backoff; each connect starts with a full
 *   snapshot, so nothing missed while disconnected stays missing.
 * - An update older than what we hold (it raced the snapshot) is ignored.
 * - Updates are coalesced to at most one React render per animation frame,
 *   so a fast replay doesn't re-render hundreds of times a second.
 */
export function useLiveGames() {
  const [games, setGames] = useState<Map<string, Game>>(new Map());
  const [connection, setConnection] = useState<Connection>("connecting");
  const pending = useRef<Map<string, Game> | null>(null);

  useEffect(() => {
    let ws: WebSocket | null = null;
    let retry = 0;
    let retryTimer: number | undefined;
    let frame: number | undefined;
    let closed = false;

    const flush = () => {
      frame = undefined;
      const batch = pending.current;
      pending.current = null;
      if (!batch) return;
      setGames((prev) => {
        const next = new Map(prev);
        for (const [id, g] of batch) {
          const cur = next.get(id);
          if (!cur || g.last_event_num >= cur.last_event_num) next.set(id, g);
        }
        return next;
      });
    };

    const connect = () => {
      const proto = location.protocol === "https:" ? "wss" : "ws";
      ws = new WebSocket(`${proto}://${location.host}/ws`);
      ws.onopen = () => {
        retry = 0;
        setConnection("live");
      };
      ws.onmessage = (ev) => {
        const msg = JSON.parse(ev.data) as ServerMessage;
        if (msg.type === "snapshot") {
          // Authoritative: replaces everything (the store may have been reset).
          pending.current = null;
          setGames(new Map(msg.games.map((g) => [g.game_id, g])));
        } else if (msg.type === "update") {
          (pending.current ??= new Map()).set(msg.game.game_id, msg.game);
          frame ??= requestAnimationFrame(flush);
        }
      };
      ws.onclose = () => {
        if (closed) return;
        setConnection("reconnecting");
        const delay = Math.min(10_000, 500 * 2 ** retry++);
        retryTimer = window.setTimeout(connect, delay);
      };
    };
    connect();

    return () => {
      closed = true;
      clearTimeout(retryTimer);
      if (frame !== undefined) cancelAnimationFrame(frame);
      ws?.close();
    };
  }, []);

  return { games, connection };
}
