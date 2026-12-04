import { useEffect, useId, useRef, useState } from "react";
import type { Game, MarginPoint } from "../types";
import { clock, fromElapsed, periodLabel, periodStart, REGULATION_SECS, OT_SECS } from "../format";

const HEIGHT = 220;
const PAD = { top: 14, right: 72, bottom: 26, left: 36 };

/**
 * Score margin over game time: a step line that sits above the zero line while
 * the home team leads (blue) and below it while the away team leads (red).
 * Diverging encoding, so the two arms use the palette's blue/red poles and the
 * zero line is a neutral baseline.
 */
export function GameFlow({ game }: { game: Game }) {
  const wrap = useRef<HTMLDivElement>(null);
  const width = useWidth(wrap);
  const clipId = useId();
  const [hover, setHover] = useState<number | null>(null); // index into points

  const points: MarginPoint[] = game.margin ?? [];
  const periods = Math.max(4, game.period);
  const totalSecs = periodStart(periods + 1);
  // Where the line ends: the current game time, or the end of the game.
  const nowSecs =
    game.status === "final" ? points.at(-1)?.t ?? totalSecs : elapsedAt(game.period, game.clock_secs);

  const maxAbs = Math.max(10, ...points.map((p) => Math.abs(p.m)));
  const step = maxAbs > 20 ? 10 : 5;
  const yMax = Math.ceil((maxAbs + 1) / step) * step; // always some headroom above the peak

  const plotW = Math.max(0, width - PAD.left - PAD.right);
  const plotH = HEIGHT - PAD.top - PAD.bottom;
  const x = (t: number) => PAD.left + (t / totalSecs) * plotW;
  const y = (m: number) => PAD.top + ((yMax - m) / (2 * yMax)) * plotH;
  const y0 = y(0);

  let line = `M${x(0)},${y0}`;
  for (const p of points) line += `H${x(p.t)}V${y(p.m)}`;
  line += `H${x(Math.max(nowSecs, points.at(-1)?.t ?? 0))}`;
  const area = `${line}V${y0}Z`;

  const last = points.at(-1);
  const endMargin = last?.m ?? 0;
  const lead = (m: number) =>
    m === 0 ? "Tied" : m > 0 ? `${game.home_team} +${m}` : `${game.away_team} +${-m}`;

  const ticks: number[] = [];
  for (let v = -yMax; v <= yMax; v += step) ticks.push(v);

  const onPointer = (clientX: number) => {
    const box = wrap.current?.getBoundingClientRect();
    if (!box || points.length === 0) return;
    const t = ((clientX - box.left - PAD.left) / plotW) * totalSecs;
    setHover(nearest(points, t));
  };
  const onKey = (e: React.KeyboardEvent) => {
    if (points.length === 0) return;
    if (e.key === "ArrowRight" || e.key === "ArrowLeft") {
      e.preventDefault();
      const dir = e.key === "ArrowRight" ? 1 : -1;
      setHover((h) => Math.min(points.length - 1, Math.max(0, (h ?? (dir > 0 ? -1 : points.length)) + dir)));
    } else if (e.key === "Escape") setHover(null);
  };

  const hp = hover !== null ? points[hover] : null;
  const hpTime = hp ? fromElapsed(hp.t) : null;

  return (
    <section className="card">
      <header className="card-head">
        <h3>Game flow</h3>
        <span className="muted">Score margin over time</span>
      </header>
      <div
        ref={wrap}
        className="flow"
        tabIndex={0}
        role="img"
        aria-label={`Score margin chart. ${lead(endMargin)}. ${game.lead_changes} lead changes. Use arrow keys to step through scoring plays.`}
        onPointerMove={(e) => onPointer(e.clientX)}
        onPointerLeave={() => setHover(null)}
        onKeyDown={onKey}
        onBlur={() => setHover(null)}
      >
        {width > 0 && (
          <svg width={width} height={HEIGHT}>
            <defs>
              <clipPath id={`${clipId}-home`}>
                <rect x={0} y={0} width={width} height={y0} />
              </clipPath>
              <clipPath id={`${clipId}-away`}>
                <rect x={0} y={y0} width={width} height={HEIGHT - y0} />
              </clipPath>
            </defs>

            {/* grid: margin ticks and period boundaries */}
            {ticks.map((v) => (
              <g key={v}>
                {v !== 0 && <line className="grid" x1={PAD.left} x2={PAD.left + plotW} y1={y(v)} y2={y(v)} />}
                <text className="tick" x={PAD.left - 8} y={y(v)} dy="0.32em" textAnchor="end">
                  {Math.abs(v)}
                </text>
              </g>
            ))}
            {Array.from({ length: periods }, (_, i) => {
              const p = i + 1;
              const start = periodStart(p);
              const len = p <= 4 ? REGULATION_SECS : OT_SECS;
              return (
                <g key={p}>
                  {p > 1 && <line className="grid" x1={x(start)} x2={x(start)} y1={PAD.top} y2={PAD.top + plotH} />}
                  <text className="tick" x={x(start + len / 2)} y={HEIGHT - 8} textAnchor="middle">
                    {periodLabel(p)}
                  </text>
                </g>
              );
            })}

            {/* side labels: which side of zero means which team leads */}
            <g className="side-label">
              <rect className="swatch-home" x={PAD.left + 8} y={PAD.top + 4} width={10} height={10} rx={2} />
              <text x={PAD.left + 24} y={PAD.top + 9} dy="0.32em">{game.home_team} leads</text>
              <rect className="swatch-away" x={PAD.left + 8} y={PAD.top + plotH - 14} width={10} height={10} rx={2} />
              <text x={PAD.left + 24} y={PAD.top + plotH - 9} dy="0.32em">{game.away_team} leads</text>
            </g>

            <path className="area-home" d={area} clipPath={`url(#${clipId}-home)`} />
            <path className="area-away" d={area} clipPath={`url(#${clipId}-away)`} />
            <line className="baseline" x1={PAD.left} x2={PAD.left + plotW} y1={y0} y2={y0} />
            <path className="line-home" d={line} clipPath={`url(#${clipId}-home)`} />
            <path className="line-away" d={line} clipPath={`url(#${clipId}-away)`} />

            {/* end marker + label */}
            {last && (
              <g>
                <circle
                  className={endMargin >= 0 ? "dot-home" : "dot-away"}
                  cx={x(Math.max(nowSecs, last.t))}
                  cy={y(endMargin)}
                  r={4}
                />
                <text className="end-label" x={x(Math.max(nowSecs, last.t)) + 10} y={y(endMargin)} dy="0.32em">
                  {lead(endMargin)}
                </text>
              </g>
            )}

            {/* crosshair */}
            {hp && (
              <g pointerEvents="none">
                <line className="crosshair" x1={x(hp.t)} x2={x(hp.t)} y1={PAD.top} y2={PAD.top + plotH} />
                <circle className={hp.m >= 0 ? "dot-home" : "dot-away"} cx={x(hp.t)} cy={y(hp.m)} r={4} />
              </g>
            )}
          </svg>
        )}
        {hp && hpTime && (
          <div
            className="tooltip"
            style={{
              left: Math.min(x(hp.t) + 12, width - 150),
              top: Math.max(4, Math.min(y(hp.m) - 20, HEIGHT - 64)),
            }}
          >
            <div className="tooltip-value">
              <span className={`key ${hp.m >= 0 ? "key-home" : "key-away"}`} />
              {lead(hp.m)}
            </div>
            <div className="tooltip-label">
              {periodLabel(hpTime.period)} {clock(hpTime.clock)}
            </div>
          </div>
        )}
      </div>
      <div className="flow-facts">
        <span><strong>{game.lead_changes}</strong> lead changes</span>
        <span><strong>{game.times_tied}</strong> times tied</span>
        <span>Largest lead: <strong>{game.home_team} {game.home.largest_lead}</strong>, <strong>{game.away_team} {game.away.largest_lead}</strong></span>
      </div>
      <details className="table-view">
        <summary>View as table</summary>
        <table className="stats">
          <thead>
            <tr><th>Time</th><th>Margin</th></tr>
          </thead>
          <tbody>
            {points.map((p, i) => {
              const tm = fromElapsed(p.t);
              return (
                <tr key={i}>
                  <td>{periodLabel(tm.period)} {clock(tm.clock)}</td>
                  <td>{lead(p.m)}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </details>
    </section>
  );
}

function elapsedAt(period: number, clockSecs: number): number {
  const len = period <= 4 ? REGULATION_SECS : OT_SECS;
  return periodStart(period) + (len - clockSecs);
}

/** Index of the point whose time is closest to t. */
function nearest(points: MarginPoint[], t: number): number {
  let lo = 0;
  let hi = points.length - 1;
  while (lo < hi) {
    const mid = (lo + hi) >> 1;
    if (points[mid].t < t) lo = mid + 1;
    else hi = mid;
  }
  if (lo > 0 && Math.abs(points[lo - 1].t - t) <= Math.abs(points[lo].t - t)) return lo - 1;
  return lo;
}

function useWidth(ref: React.RefObject<HTMLElement | null>): number {
  const [w, setW] = useState(0);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const ro = new ResizeObserver(([entry]) => setW(Math.floor(entry.contentRect.width)));
    ro.observe(el);
    return () => ro.disconnect();
  }, [ref]);
  return w;
}
