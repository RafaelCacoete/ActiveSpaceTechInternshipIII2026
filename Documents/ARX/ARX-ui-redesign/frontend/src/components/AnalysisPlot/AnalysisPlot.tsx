import { X } from 'lucide-react';
import { useEffect, useRef } from 'react';
import uPlot from 'uplot';
import 'uplot/dist/uPlot.min.css';

import Button from '@/elements/Button';
import { splice } from '@/utils/analysis/data';
import { type Plot, useAnalysis, viewRange } from '@/utils/analysis/store';
import type { Phase } from '@/utils/analysis/types';
import { useTheme } from '@/utils/theme';

import styles from './AnalysisPlot.module.scss';

// The categorical slots, in fixed order: the same five the live charts use
// (components/TimeChart), validated there for the navy surface.
export const SLOTS = ['#3987E5', '#D95926', '#199E70', '#C98500', '#D55181'];

// The canvas cannot read CSS, so the theme's tokens are read when a plot is
// built; a theme change rebuilds the plots.
function palette() {
  const css = getComputedStyle(document.documentElement);
  const v = (name: string, fallback: string) =>
    css.getPropertyValue(name).trim() || fallback;
  return {
    ink: v('--ink-2', '#c7d3e6'),
    grid: v('--line', 'rgba(255,255,255,0.14)'),
    command: v('--accent', '#6ea8ff'),
    nack: v('--crit', '#ff6b5e'),
    valve: v('--line-strong', '#6b7fa0'),
    note: v('--sim', '#b9a3ff'),
    selected: v('--warn', '#ffc53d'),
    band: [
      v('--surface', 'rgba(255,255,255,0.05)'),
      v('--surface-2', 'rgba(255,255,255,0.09)'),
    ],
  };
}
let MARK = palette();

const FONT = '16px "Geist Sans", system-ui, sans-serif';
const HEIGHT = 220;

const DECIMALS: Record<string, number> = {
  bar: 2,
  '°C': 1,
  kgf: 1,
  kg: 2,
  m: 0,
  'm/s': 1,
  g: 2,
};

/** T+m:ss.s for the time axis and the readout. */
export function tPlus(ms: number, precise = false): string {
  const s = ms / 1000;
  const m = Math.floor(Math.abs(s) / 60);
  const rest = Math.abs(s) - m * 60;
  const sec = precise
    ? rest.toFixed(2).padStart(5, '0')
    : Math.floor(rest).toString().padStart(2, '0');
  return `T+${m}:${sec}`;
}

// Phase bands behind the lines, then the marks over them. Read from the
// store when drawn, so a new selection repaints without rebuilding the plot.
function drawBands(u: uPlot, phases: Phase[]) {
  const { ctx } = u;
  const { top, height } = u.bbox;
  ctx.save();
  phases.forEach((p, i) => {
    const x0 = u.valToPos(p.t0, 'x', true);
    const x1 = u.valToPos(p.t1, 'x', true);
    if (x1 < u.bbox.left || x0 > u.bbox.left + u.bbox.width) return;
    ctx.fillStyle = MARK.band[i % 2];
    ctx.fillRect(x0, top, x1 - x0, height);
  });
  ctx.restore();
}

function drawMarks(u: uPlot) {
  const { events, notes, selected, showKinds } = useAnalysis.getState();
  const { ctx } = u;
  const { top, height, left, width } = u.bbox;
  const line = (t: number, color: string, w: number, dash: number[] = []) => {
    const x = u.valToPos(t, 'x', true);
    if (x < left || x > left + width) return;
    ctx.strokeStyle = color;
    ctx.lineWidth = w * devicePixelRatio;
    ctx.setLineDash(dash.map((d) => d * devicePixelRatio));
    ctx.beginPath();
    ctx.moveTo(x, top);
    ctx.lineTo(x, top + height);
    ctx.stroke();
  };
  ctx.save();
  for (const e of events) {
    if (!showKinds[e.kind]) continue;
    if (e.kind === 'command') {
      line(e.t, e.severity === 'warning' ? MARK.nack : MARK.command, 1);
    } else if (e.kind === 'valve') {
      line(e.t, MARK.valve, 1, [3, 3]);
    }
  }
  if (showKinds.note) for (const n of notes) line(n.t, MARK.note, 1.5, [6, 3]);
  const sel = events.find((e) => e.id === selected);
  if (sel) {
    line(sel.t, MARK.selected, 2);
    if (sel.t2 !== undefined && sel.t2 !== sel.t)
      line(sel.t2, MARK.selected, 1, [4, 4]);
  }
  ctx.restore();
}

/** What a plot of these channels draws now: the overview, the detail in it. */
function plotData(ids: string[]): uPlot.AlignedData {
  const { rec, detail } = useAnalysis.getState();
  if (!rec) return [[]];
  const { t, cols } = splice(rec.overview, detail, ids);
  return [t, ...cols];
}

/**
 * One plot of the analysis page: a few channels of one unit (one axis, never
 * two), on the recording's time. Every plot shares one view and one cursor:
 * drag to zoom to a stretch, wheel to zoom about the cursor, shift-drag to
 * pan, double-click for the whole recording. It draws the recording's
 * overview, and the store's detail over the stretch zoomed into, so a
 * zoom shows ever finer data down to every frame.
 */
export default function AnalysisPlot({ plot }: { plot: Plot }) {
  const host = useRef<HTMLDivElement>(null);
  const chart = useRef<uPlot | null>(null);
  const rec = useAnalysis((s) => s.rec);
  const theme = useTheme((s) => s.theme);
  const removePlot = useAnalysis((s) => s.removePlot);
  const key = plot.channels.join(',');

  // biome-ignore lint/correctness/useExhaustiveDependencies: theme is read from CSS when the canvas is built, so a theme change rebuilds it
  useEffect(() => {
    const el = host.current;
    if (!el || !rec) return;
    const chans = key
      .split(',')
      .map((id) => rec.channels.find((c) => c.id === id))
      .filter((c) => c !== undefined);
    if (chans.length === 0) return;
    const unit = chans[0].unit;
    const dec = DECIMALS[unit] ?? 2;
    const { setView, setCursor } = useAnalysis.getState();
    MARK = palette();

    const opts: uPlot.Options = {
      width: el.clientWidth || 600,
      height: HEIGHT,
      scales: { x: { time: false } },
      series: [
        {
          label: 'Time',
          value: (_u, v) => (v === null ? '—' : tPlus(v, true)),
        },
        ...chans.map((c, i) => ({
          label: c.label,
          stroke: SLOTS[i],
          width: 1.5,
          spanGaps: false,
          points: { show: false },
          value: (_u: uPlot, v: number | null) =>
            v === null ? '—' : `${v.toFixed(dec)} ${c.unit}`,
        })),
      ],
      axes: [
        {
          stroke: MARK.ink,
          grid: { stroke: MARK.grid, width: 1 },
          ticks: { stroke: MARK.grid },
          values: (_u, splits) => splits.map((v) => tPlus(v)),
          font: FONT,
          size: 40,
        },
        {
          stroke: MARK.ink,
          grid: { stroke: MARK.grid, width: 1 },
          ticks: { stroke: MARK.grid },
          size: 76,
          label: unit,
          labelFont: FONT,
          labelSize: 22,
          font: FONT,
        },
      ],
      cursor: {
        sync: { key: 'arx-analysis' },
        drag: { x: true, y: false, setScale: false },
        points: { size: 7 },
      },
      legend: { live: true },
      hooks: {
        drawAxes: [(u) => drawBands(u, rec.phases)],
        draw: [(u) => drawMarks(u)],
        setSelect: [
          (u) => {
            if (u.select.width < 4) return;
            const a = u.posToVal(u.select.left, 'x');
            const b = u.posToVal(u.select.left + u.select.width, 'x');
            u.setSelect({ left: 0, top: 0, width: 0, height: 0 }, false);
            setView([a, b]);
          },
        ],
        setCursor: [
          (u) => {
            const i = u.cursor.idx;
            setCursor(
              i === null || i === undefined ? null : (u.data[0][i] as number)
            );
          },
        ],
      },
    };

    const ids = chans.map((c) => c.id);
    const u = new uPlot(opts, plotData(ids), el);
    chart.current = u;
    const [v0, v1] = viewRange(rec, useAnalysis.getState().view);
    u.setScale('x', { min: v0, max: v1 });

    // Wheel: zoom about the cursor. Shift-drag: pan. Double-click: all of it.
    const over = u.over;
    const onWheel = (e: WheelEvent) => {
      e.preventDefault();
      const [a, b] = viewRange(rec, useAnalysis.getState().view);
      const at = u.posToVal(e.offsetX, 'x');
      const k = e.deltaY < 0 ? 0.8 : 1.25;
      setView([at - (at - a) * k, at + (b - at) * k]);
    };
    let pan: { x: number; a: number; b: number } | null = null;
    const onDown = (e: MouseEvent) => {
      if (!e.shiftKey) return;
      e.stopPropagation();
      const [a, b] = viewRange(rec, useAnalysis.getState().view);
      pan = { x: e.clientX, a, b };
    };
    const onMove = (e: MouseEvent) => {
      if (!pan) return;
      const dt =
        ((e.clientX - pan.x) / u.bbox.width) *
        devicePixelRatio *
        (pan.b - pan.a);
      setView([pan.a - dt, pan.b - dt]);
    };
    const onUp = () => {
      pan = null;
    };
    const onDbl = () => setView(null);
    over.addEventListener('wheel', onWheel, { passive: false });
    over.addEventListener('mousedown', onDown, { capture: true });
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
    over.addEventListener('dblclick', onDbl);

    const ro = new ResizeObserver(() => {
      if (el.clientWidth > 0)
        u.setSize({ width: el.clientWidth, height: HEIGHT });
    });
    ro.observe(el);

    // Follow the shared view and the detail in it, and repaint the marks
    // when they change. New data keeps the view: setData without its own
    // rescale, then the view again, which ranges the y axis on what shows.
    const unsub = useAnalysis.subscribe((st, prev) => {
      if (st.detail !== prev.detail) u.setData(plotData(ids), false);
      if (st.view !== prev.view || st.detail !== prev.detail) {
        const [a, b] = viewRange(rec, st.view);
        u.setScale('x', { min: a, max: b });
      }
      if (
        st.selected !== prev.selected ||
        st.showKinds !== prev.showKinds ||
        st.notes !== prev.notes
      ) {
        u.redraw(false);
      }
    });

    return () => {
      unsub();
      ro.disconnect();
      window.removeEventListener('mousemove', onMove);
      window.removeEventListener('mouseup', onUp);
      u.destroy();
      chart.current = null;
    };
  }, [rec, key, theme]);

  const exportPng = () => {
    const u = chart.current;
    if (!u) return;
    const a = document.createElement('a');
    a.href = u.ctx.canvas.toDataURL('image/png');
    a.download = `${plot.title.replace(/\W+/g, '_')}.png`;
    a.click();
  };

  return (
    <section className={styles.plot}>
      <header>
        <h3>{plot.title}</h3>
        <Button variant="outline" size="xs" onClick={exportPng}>
          Save PNG
        </Button>
        <Button
          variant="ghost"
          size="icon"
          onClick={() => removePlot(plot.id)}
          title="Remove this plot"
          aria-label="Remove this plot"
        >
          <X />
        </Button>
      </header>
      <div ref={host} className={styles.canvas} />
    </section>
  );
}
