// Mirrors internal/analytics (Go). Every message carries full game snapshots.

export interface Stats {
  pts: number;
  fgm: number;
  fga: number;
  tpm: number;
  tpa: number;
  ftm: number;
  fta: number;
  oreb: number;
  dreb: number;
  reb: number;
  ast: number;
  stl: number;
  blk: number;
  tov: number;
  pf: number;
}

export interface Player extends Stats {
  id: string;
  name: string;
  team: string;
}

export interface Team extends Stats {
  team: string;
  period_points: number[] | null;
  largest_lead: number;
  timeouts: number;
}

export interface MarginPoint {
  t: number; // game seconds since tip-off
  m: number; // home minus away
}

export interface Play {
  event_num: number;
  period: number;
  clock_secs: number;
  team?: string;
  type: string;
  points?: number;
  home_score: number;
  away_score: number;
  description: string;
}

export type Status = "live" | "break" | "final";

export interface Game {
  game_id: string;
  home_team: string;
  away_team: string;
  status: Status;
  period: number;
  clock_secs: number;
  home_score: number;
  away_score: number;
  last_event_num: number;
  home: Team;
  away: Team;
  players: Player[] | null;
  lead_changes: number;
  times_tied: number;
  run: { team: string; points: number };
  margin: MarginPoint[] | null;
  recent: Play[] | null;
}

export type ServerMessage =
  | { type: "snapshot"; games: Game[] }
  | { type: "update"; game: Game };
