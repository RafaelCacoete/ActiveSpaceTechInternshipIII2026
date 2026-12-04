import { useLayoutEffect, useMemo, useRef, useState } from 'react';

import styles from './TraceChart.module.scss';

export type TracePoint = { t: number; v: number };

type Props = {
  /** The measured line, t in seconds. */
  points: TracePoint[];
  /** A second line: the fit, drawn dashed and dim, and past the last reading. */
  fit?: TracePoint[];
  /** Up to here the fit calls it settling: shaded and labelled. */
  settledAt?: number | null;
  unit?: string;
  label: string;
  fitLabel?: string;
  decimals?: number;
  /** A fixed window this many seconds back from now, labelled at its ends. */
  lastS?: number;
  /** Levels to draw across the plot, each named on its line. */
  marks?: { v: number; label: string; below?: boolean }[];
  /** Never zoom in further than this many units, so noise stays small. */
  minSpan?: number;
  /** The time axis, fixed, instead of the data's first and last points. */
  domain?: [number, number];
  /** No value by the last point: the page already says it in large type. */
  hideValue?: boolean;
};

const MARGIN = { top: 26, right: 30, bottom: 30, left: 56 };
const MAX_POINTS = 600;

function nice(lo: number, hi: number, count: number): number[] {
  const span = hi - lo || 1;
  const raw = span / count;
  const mag = 10 ** Math.floor(Math.log10(raw));
  const step = [1, 2, 5, 10].map((m) => m * mag).find((s) => s >= raw) ?? mag;
  const out: number[] = [];
  for (let v = Math.ceil(lo / step) * step; v <= hi + 1e-9; v += step)
    out.push(v);
  return out;
}

type Range = { lo: number; hi: number };

/**
 * The y range to draw: the data's, padded and snapped out to whole ticks, and
 * kept from the last frame for as long as the data still fits it well. Refitting
 * to every frame's min and max makes noise move the axis, and the line with it.
 */
export function steady(lo: number, hi: number, prev: Range | null): Range {
  const pad = (hi - lo) * 0.08;
  if (prev && lo >= prev.lo && hi <= prev.hi) {
    // Shrink only once the data uses well under half of the range.
    if ((hi - lo) / (prev.hi - prev.lo) > 0.35) return prev;
  }
  const step = nice(lo - pad, hi + pad, 4);
  const d = step.length > 1 ? step[1] - step[0] : (hi - lo) / 4 || 1;
  return {
    lo: Math.floor((lo - pad) / d) * d,
    hi: Math.ceil((hi + pad) / d) * d,
  };
}

/** Frames a smaller range must be wanted in a row before the axis takes it. */
export const SHRINK_AFTER = 8;

/**
 * The range to draw, and how long a smaller one has been asked for. A larger
 * range is taken at once, since data off the plot hides a reading. A smaller one
 * waits SHRINK_AFTER frames (two seconds at the chart's redraw), so one sample
 * slipping in and out of the window cannot flip the axis between 0-200 and
 * 35-50 bar (Alex, 2026-11-10).
 */
export function settle(
  lo: number,
  hi: number,
  prev: Range | null,
  pending: number
): { range: Range; pending: number } {
  const next = steady(lo, hi, prev);
  if (!prev || next === prev) return { range: next, pending: 0 };
  const grows = next.lo < prev.lo || next.hi > prev.hi;
  if (grows)
    return {
      range: steady(Math.min(lo, prev.lo), Math.max(hi, prev.hi), null),
      pending: 0,
    };
  return pending + 1 >= SHRINK_AFTER
    ? { range: next, pending: 0 }
    : { range: prev, pending: pending + 1 };
}

function thin(points: TracePoint[]): TracePoint[] {
  if (points.length <= MAX_POINTS) return points;
  const step = points.length / MAX_POINTS;
  const out: TracePoint[] = [];
  for (let i = 0; i < MAX_POINTS; i++) out.push(points[Math.floor(i * step)]);
  out.push(points[points.length - 1]);
  return out;
}

/** How far along a mark's label goes so it clears the earlier ones near it. */
function labelShift(
  marks: { v: number; label: string }[],
  i: number,
  y: (v: number) => number
): number {
  let shift = 0;
  for (let j = 0; j < i; j++) {
    if (Math.abs(y(marks[j].v) - y(marks[i].v)) < 20) {
      shift += marks[j].label.length * 9 + 24;
    }
  }
  return shift;
}

const path = (
  pts: TracePoint[],
  x: (t: number) => number,
  y: (v: number) => number
) =>
  pts
    .map((p, i) => `${i ? 'L' : 'M'}${x(p.t).toFixed(1)} ${y(p.v).toFixed(1)}`)
    .join(' ');

/**
 * One measured line against time. Past is bright, what the fit expects next is
 * dim, the latest reading is a dot with its value beside it. One scale, on the
 * left. Hover reads any point.
 */
export default function TraceChart({
  points,
  fit,
  settledAt,
  unit = 'bar',
  label,
  fitLabel = 'Fit',
  decimals = 2,
  lastS,
  marks,
  minSpan = 0.5,
  domain,
  hideValue = false,
}: Props) {
  const box = useRef<HTMLDivElement>(null);
  const [size, setSize] = useState({ w: 600, h: 300 });
  const [hover, setHover] = useState<TracePoint | null>(null);
  const range = useRef<Range | null>(null);
  const pending = useRef(0);
  // Another quantity on the same chart (the step changed): its own scale.
  const shownLabel = useRef(label);
  if (shownLabel.current !== label) {
    shownLabel.current = label;
    range.current = null;
    pending.current = 0;
  }

  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return;
    const ro = new ResizeObserver(() =>
      setSize({ w: el.clientWidth, h: el.clientHeight })
    );
    ro.observe(el);
    setSize({ w: el.clientWidth, h: el.clientHeight });
    return () => ro.disconnect();
  }, []);

  const shown = useMemo(() => thin(points), [points]);
  const [d0, d1] = domain ?? [];

  const scale = useMemo(() => {
    const all = [...shown, ...(fit ?? [])];
    if (!all.length) return null;
    const ts = all.map((p) => p.t);
    const vs = all.map((p) => p.v);
    let lo = lastS ? 0 : Math.min(...vs);
    let hi = lastS
      ? Math.max(...vs, ...(marks ?? []).map((m) => m.v), 1)
      : Math.max(...vs);
    // A quiet section should look quiet: never zoom past half a bar, or noise
    // fills the plot and reads as a dramatic swing.
    if (hi - lo < minSpan) {
      const mid = (hi + lo) / 2;
      lo = mid - minSpan / 2;
      hi = mid + minSpan / 2;
    }
    const settled = settle(lo, hi, range.current, pending.current);
    const r = settled.range;
    range.current = r;
    pending.current = settled.pending;
    return {
      t0: lastS ? -lastS : (d0 ?? Math.min(...ts)),
      t1: lastS ? 0 : (d1 ?? Math.max(...ts)),
      lo: lastS ? 0 : r.lo,
      hi: r.hi,
    };
  }, [shown, fit, lastS, marks, minSpan, d0, d1]);

  const plotW = size.w - MARGIN.left - MARGIN.right;
  const plotH = size.h - MARGIN.top - MARGIN.bottom;

  if (!scale || plotW <= 0 || plotH <= 0) {
    return (
      <div ref={box} className={styles.chart}>
        <p className={styles.empty}>{label}: no reading</p>
      </div>
    );
  }

  const x = (t: number) =>
    MARGIN.left + ((t - scale.t0) / (scale.t1 - scale.t0 || 1)) * plotW;
  const y = (v: number) =>
    MARGIN.top + (1 - (v - scale.lo) / (scale.hi - scale.lo)) * plotH;

  const last = shown[shown.length - 1];
  const yTicks = nice(scale.lo, scale.hi, 4);
  const xTicks = nice(scale.t0, scale.t1, 6);
  const line = shown.length ? path(shown, x, y) : '';
  const area = shown.length
    ? `${line} L${x(last.t).toFixed(1)} ${MARGIN.top + plotH} L${x(shown[0].t).toFixed(1)} ${MARGIN.top + plotH} Z`
    : '';

  // The value sits on the side of the line it is not coming from.
  const prev = shown[Math.max(shown.length - 12, 0)];
  const falling = prev && last && prev.v > last.v;

  const onMove = (e: React.MouseEvent<SVGRectElement>) => {
    const rect = e.currentTarget.getBoundingClientRect();
    const t =
      scale.t0 + ((e.clientX - rect.left) / rect.width) * (scale.t1 - scale.t0);
    let best: TracePoint | null = null;
    for (const p of shown) {
      if (!best || Math.abs(p.t - t) < Math.abs(best.t - t)) best = p;
    }
    setHover(best);
  };

  return (
    <div ref={box} className={styles.chart}>
      <div className={styles.legend}>
        <span>{label}</span>
        {fit && fit.length > 0 && (
          <span>
            <i className={styles.keyFit} />
            {fitLabel}
          </span>
        )}
      </div>
      <svg
        width={size.w}
        height={size.h}
        role="img"
        aria-label={`${label} over time`}
      >
        <defs>
          <linearGradient id="trace-area" x1="0" y1="0" x2="0" y2="1">
            <stop offset="0" className={styles.areaTop} />
            <stop offset="1" className={styles.areaBottom} />
          </linearGradient>
        </defs>

        {settledAt != null && settledAt > scale.t0 && (
          <>
            <rect
              className={styles.settling}
              x={x(scale.t0)}
              y={MARGIN.top}
              width={Math.max(
                x(Math.min(settledAt, scale.t1)) - x(scale.t0),
                0
              )}
              height={plotH}
            />
            <text
              className={styles.tick}
              x={x(scale.t0) + 6}
              y={MARGIN.top + 14}
            >
              settling
            </text>
          </>
        )}

        {yTicks.map((v) => (
          <g key={v}>
            <line
              className={styles.grid}
              x1={MARGIN.left}
              x2={size.w - MARGIN.right}
              y1={y(v)}
              y2={y(v)}
            />
            <text
              className={styles.tick}
              x={MARGIN.left - 8}
              y={y(v) + 6}
              textAnchor="end"
            >
              {v.toFixed(
                scale.hi - scale.lo < 2 ? 2 : scale.hi - scale.lo < 20 ? 1 : 0
              )}
            </text>
          </g>
        ))}
        {lastS ? (
          <>
            <text className={styles.tick} x={MARGIN.left} y={size.h - 6}>
              {lastS < 120
                ? `${lastS} s ago`
                : `${Math.round(lastS / 60)} min ago`}
            </text>
            <text
              className={styles.tick}
              x={size.w - MARGIN.right}
              y={size.h - 6}
              textAnchor="end"
            >
              Now
            </text>
          </>
        ) : (
          xTicks.map((t) => (
            <text
              key={t}
              className={styles.tick}
              x={x(t)}
              y={size.h - 6}
              textAnchor="middle"
            >
              {t.toFixed(0)} s
            </text>
          ))
        )}

        {marks?.map((m, i) => (
          <g key={m.label}>
            <line
              className={styles.mark}
              x1={MARGIN.left}
              x2={size.w - MARGIN.right}
              y1={y(m.v)}
              y2={y(m.v)}
            />
            <text
              className={styles.tick}
              // Marks close together would print over each other: each one
              // within a line's height of an earlier one moves along.
              x={MARGIN.left + 8 + labelShift(marks, i, y)}
              y={
                // At the top of the plot there is no room above the line.
                m.below || y(m.v) < MARGIN.top + 20 ? y(m.v) + 18 : y(m.v) - 6
              }
            >
              {m.label}
            </text>
          </g>
        ))}

        {area && <path d={area} fill="url(#trace-area)" />}
        {fit && fit.length > 1 && (
          <path className={styles.fit} d={path(fit, x, y)} />
        )}
        {line && <path className={styles.line} d={line} />}

        {last && !hover && (lastS || hideValue) && (
          <circle className={styles.dot} cx={x(last.t)} cy={y(last.v)} r="5" />
        )}

        {last && !hover && !lastS && !hideValue && (
          <>
            <circle
              className={styles.dot}
              cx={x(last.t)}
              cy={y(last.v)}
              r="5"
            />
            <text
              className={styles.value}
              x={Math.min(x(last.t), size.w - 90)}
              y={falling ? y(last.v) + 22 : Math.max(y(last.v) - 12, 14)}
              textAnchor="end"
            >
              {last.v.toFixed(decimals)} {unit}
            </text>
          </>
        )}

        {hover && (
          <>
            <line
              className={styles.cross}
              x1={x(hover.t)}
              x2={x(hover.t)}
              y1={MARGIN.top}
              y2={MARGIN.top + plotH}
            />
            <circle
              className={styles.dot}
              cx={x(hover.t)}
              cy={y(hover.v)}
              r="5"
            />
            <text
              className={styles.value}
              x={Math.max(x(hover.t) - 10, MARGIN.left + 100)}
              y={Math.max(y(hover.v) - 12, 14)}
              textAnchor="end"
            >
              {hover.v.toFixed(decimals)} {unit} · {hover.t.toFixed(0)} s
            </text>
          </>
        )}

        {/* biome-ignore lint/a11y/noStaticElementInteractions: the crosshair is a hover aid; the numbers are also in the readouts */}
        <rect
          x={MARGIN.left}
          y={MARGIN.top}
          width={plotW}
          height={plotH}
          fill="transparent"
          onMouseMove={onMove}
          onMouseLeave={() => setHover(null)}
        />
      </svg>
    </div>
  );
}
