import type { Game } from "./types";

export const REGULATION_SECS = 12 * 60;
export const OT_SECS = 5 * 60;

export function periodLabel(period: number): string {
  if (period <= 4) return `Q${period}`;
  return period === 5 ? "OT" : `${period - 4}OT`;
}

/** Game clock: "5:42", or "12.3" in the last minute. */
export function clock(secs: number): string {
  if (secs < 60) return secs.toFixed(1);
  const m = Math.floor(secs / 60);
  const s = Math.floor(secs % 60);
  return `${m}:${String(s).padStart(2, "0")}`;
}

export function statusText(g: Game): string {
  switch (g.status) {
    case "final":
      return g.period > 4 ? `Final/${periodLabel(g.period)}` : "Final";
    case "break":
      if (g.period === 2) return "Halftime";
      return `End of ${periodLabel(g.period)}`;
    default:
      return `${periodLabel(g.period)} ${clock(g.clock_secs)}`;
  }
}

/** Seconds since tip-off at the start of a period. */
export function periodStart(period: number): number {
  return period <= 4
    ? (period - 1) * REGULATION_SECS
    : 4 * REGULATION_SECS + (period - 5) * OT_SECS;
}

/** Inverse of elapsed seconds: which period and clock a game time falls in. */
export function fromElapsed(t: number): { period: number; clock: number } {
  // ceil, so a play at 0:00 belongs to the period that just ended.
  if (t <= 4 * REGULATION_SECS) {
    const period = Math.max(1, Math.ceil(t / REGULATION_SECS));
    return { period, clock: period * REGULATION_SECS - t };
  }
  const ot = t - 4 * REGULATION_SECS;
  const period = 4 + Math.max(1, Math.ceil(ot / OT_SECS));
  return { period, clock: (period - 4) * OT_SECS - ot };
}

export function pct(made: number, att: number): string {
  return att ? `${((100 * made) / att).toFixed(1)}%` : "–";
}
