import { Trash2 } from 'lucide-react';
import { useEffect, useMemo, useRef, useState } from 'react';

import { SLOTS, tPlus } from '@/components/AnalysisPlot/AnalysisPlot';
import Button from '@/elements/Button';
import Select from '@/elements/Select';
import { fetchCorrelation, fetchStats } from '@/utils/analysis/data';
import { useAnalysis, viewRange } from '@/utils/analysis/store';
import type { Correlation, WindowStats } from '@/utils/analysis/types';

import styles from './InsightsPanel.module.scss';

type Tab = 'window' | 'correlate' | 'summary' | 'notes';

const n = (x: number | null | undefined, d = 2) =>
  x !== null && x !== undefined && Number.isFinite(x) ? x.toFixed(d) : '—';

/** How long the window must hold still before the backend is asked. */
const SETTLE_MS = 200;

/**
 * What the backend computes over every frame of the window, asked for once
 * the window settles; the last answer stays up while the next is coming.
 * key names the question: a new key is a new request.
 */
function useBackend<T>(
  key: string | null,
  ask: (signal: AbortSignal) => Promise<T>
): { data: T | null; busy: boolean; error: string | null } {
  const [state, setState] = useState<{
    data: T | null;
    busy: boolean;
    error: string | null;
  }>({ data: null, busy: false, error: null });
  const askRef = useRef(ask);
  askRef.current = ask;
  useEffect(() => {
    if (key === null) return;
    const ctl = new AbortController();
    setState((s) => ({ ...s, busy: true }));
    const timer = setTimeout(() => {
      askRef
        .current(ctl.signal)
        .then((data) => setState({ data, busy: false, error: null }))
        .catch((e: Error) => {
          if (!ctl.signal.aborted)
            setState((s) => ({ ...s, busy: false, error: e.message }));
        });
    }, SETTLE_MS);
    return () => {
      clearTimeout(timer);
      ctl.abort();
    };
  }, [key]);
  return state;
}

/** Statistics of every plotted channel over the plots' window. */
function WindowTab() {
  const rec = useAnalysis((s) => s.rec);
  const plots = useAnalysis((s) => s.plots);
  const view = useAnalysis((s) => s.view);
  const [a, b] = viewRange(rec, view);
  const ids = [...new Set(plots.flatMap((p) => p.channels))];
  const file = rec?.file ?? null;
  const { data, busy, error } = useBackend<Record<
    string,
    WindowStats | null
  > | null>(file && `${file}|${a}|${b}|${ids.join(',')}`, (signal) =>
    file ? fetchStats(file, a, b, ids, signal) : Promise.resolve(null)
  );
  if (!rec) return null;
  return (
    <>
      <p className={styles.caption}>
        {tPlus(a, true)} to {tPlus(b, true)}, every frame. Zoom the plots to
        change it.{busy && ' Computing…'}
        {error && ` Could not compute: ${error}`}
      </p>
      <table className={styles.table}>
        <thead>
          <tr>
            <th>Channel</th>
            <th>min</th>
            <th>max</th>
            <th>mean</th>
            <th>Δ</th>
            <th>slope /s</th>
            <th>σ</th>
          </tr>
        </thead>
        <tbody>
          {ids.map((id) => {
            const c = rec.channels.find((x) => x.id === id);
            if (!c) return null;
            const w = data?.[id];
            return (
              <tr key={id}>
                <th title={c.unit}>
                  {c.label} <small>{c.unit}</small>
                </th>
                {w ? (
                  <>
                    <td title={`at ${tPlus(w.tMin, true)}`}>{n(w.min)}</td>
                    <td title={`at ${tPlus(w.tMax, true)}`}>{n(w.max)}</td>
                    <td>{n(w.mean)}</td>
                    <td>{n(w.delta)}</td>
                    <td>{n(w.slope, 3)}</td>
                    <td>{n(w.sd, 3)}</td>
                  </>
                ) : (
                  <td colSpan={6}>{data ? 'no readings' : '…'}</td>
                )}
              </tr>
            );
          })}
        </tbody>
      </table>
    </>
  );
}

/** A against B as points, on a canvas: a few thousand dots, no axes to argue with. */
function Scatter({ xs, ys }: { xs: (number | null)[]; ys: (number | null)[] }) {
  const ref = useRef<HTMLCanvasElement>(null);
  useEffect(() => {
    const cv = ref.current;
    if (!cv) return;
    const dpr = devicePixelRatio;
    const W = cv.clientWidth * dpr;
    const H = cv.clientHeight * dpr;
    cv.width = W;
    cv.height = H;
    const ctx = cv.getContext('2d');
    if (!ctx) return;
    const pts: [number, number][] = [];
    for (let i = 0; i < xs.length; i++) {
      const x = xs[i];
      const y = ys[i];
      if (x !== null && y !== null) pts.push([x, y]);
    }
    if (pts.length < 2) return;
    let [x0, x1, y0, y1] = [Infinity, -Infinity, Infinity, -Infinity];
    for (const [x, y] of pts) {
      x0 = Math.min(x0, x);
      x1 = Math.max(x1, x);
      y0 = Math.min(y0, y);
      y1 = Math.max(y1, y);
    }
    const pad = 8 * dpr;
    ctx.fillStyle = SLOTS[0];
    ctx.globalAlpha = 0.5;
    for (const [x, y] of pts) {
      const px = pad + ((x - x0) / (x1 - x0 || 1)) * (W - 2 * pad);
      const py = H - pad - ((y - y0) / (y1 - y0 || 1)) * (H - 2 * pad);
      ctx.fillRect(px - dpr, py - dpr, 2 * dpr, 2 * dpr);
    }
  }, [xs, ys]);
  return (
    <canvas
      ref={ref}
      className={styles.scatter}
      aria-label="Scatter of A against B"
    />
  );
}

/**
 * How two channels move together over the window: Pearson's r as they are,
 * and the lag at which they match best -- which one leads, and by how much.
 * Computed by the backend from every frame.
 */
function CorrelateTab() {
  const rec = useAnalysis((s) => s.rec);
  const view = useAnalysis((s) => s.view);
  const [ia, setA] = useState('tankBottom');
  const [ib, setB] = useState('bottleWeight');
  const live = useMemo(
    () => rec?.channels.filter((c) => c.hasData) ?? [],
    [rec]
  );
  const [a, b] = viewRange(rec, view);
  const ca = live.find((c) => c.id === ia);
  const cb = live.find((c) => c.id === ib);
  const file = rec?.file ?? null;
  const { data, busy, error } = useBackend<Correlation | null>(
    file && ca && cb ? `${file}|${ca.id}|${cb.id}|${a}|${b}` : null,
    (signal) =>
      file && ca && cb
        ? fetchCorrelation(file, ca.id, cb.id, a, b, signal)
        : Promise.resolve(null)
  );

  if (!rec) return null;
  const result = data?.result ?? null;
  const lagS = (result?.lag ?? 0) / 1000;
  const reading = busy
    ? 'Computing…'
    : error
      ? `Could not compute: ${error}`
      : !result || !ca || !cb
        ? 'Not enough overlapping readings in this window.'
        : Math.abs(result.r) < 0.3
          ? `${ca.label} and ${cb.label} do not move together here.`
          : `${cb.label} ${result.r > 0 ? 'follows' : 'mirrors'} ${ca.label}` +
            (Math.abs(lagS) < result.step / 1000
              ? ' with no measurable lag'
              : lagS > 0
                ? `, ${lagS.toFixed(2)} s behind`
                : `, ${(-lagS).toFixed(2)} s ahead`) +
            ` (r = ${result.r.toFixed(2)}).`;

  const pick = (label: string, value: string, set: (v: string) => void) => (
    <Select
      label={label}
      value={value}
      onValueChange={(v) => v && set(v)}
      className={styles.pick}
    >
      {live.map((c) => (
        <Select.Item key={c.id} value={c.id}>
          {c.label}
        </Select.Item>
      ))}
    </Select>
  );

  return (
    <>
      <div className={styles.row}>
        {pick('A', ia, setA)}
        {pick('B', ib, setB)}
      </div>
      <p className={styles.reading}>{reading}</p>
      <dl className={styles.metrics}>
        <div>
          <dt>r at zero lag</dt>
          <dd>{n(data?.at0)}</dd>
        </div>
        <div>
          <dt>best lag</dt>
          <dd>{result ? `${lagS.toFixed(2)} s` : '—'}</dd>
        </div>
        <div>
          <dt>r at best lag</dt>
          <dd>{result ? n(result.r) : '—'}</dd>
        </div>
      </dl>
      {data && <Scatter xs={data.xs} ys={data.ys} />}
      <p className={styles.caption}>
        Over {tPlus(a)}–{tPlus(b)}, every frame. Correlation is not cause: a
        fill moves every tank channel at once. Zoom to the stretch around one
        event for a clean answer.
      </p>
    </>
  );
}

function SummaryTab() {
  const rec = useAnalysis((s) => s.rec);
  if (!rec) return null;
  return (
    <dl className={styles.summary}>
      {rec.summary.map((m) => (
        <div key={m.label} title={m.how}>
          <dt>{m.label}</dt>
          <dd>{m.value}</dd>
          <small>{m.how}</small>
        </div>
      ))}
    </dl>
  );
}

function NotesTab() {
  const notes = useAnalysis((s) => s.notes);
  const cursor = useAnalysis((s) => s.cursor);
  const addNote = useAnalysis((s) => s.addNote);
  const removeNote = useAnalysis((s) => s.removeNote);
  const [text, setText] = useState('');
  return (
    <>
      <p className={styles.caption}>
        Saved beside the recording for everyone. A note goes at the cursor (
        {cursor === null ? 'none' : tPlus(cursor, true)}), or across the window
        when the cursor is off the plots.
      </p>
      <form
        className={styles.row}
        onSubmit={(e) => {
          e.preventDefault();
          addNote(text);
          setText('');
        }}
      >
        <input
          className={styles.input}
          value={text}
          onChange={(e) => setText(e.target.value)}
          placeholder="What happened here?"
          aria-label="Note"
        />
        <Button variant="outline" size="xs" type="submit">
          Add
        </Button>
      </form>
      <ol className={styles.notes}>
        {notes.map((nt) => (
          <li key={nt.id}>
            <span>{tPlus(nt.t, true)}</span> {nt.text}
            <Button
              variant="ghost"
              size="icon"
              onClick={() => removeNote(nt.id)}
              title="Delete"
            >
              <Trash2 />
            </Button>
          </li>
        ))}
      </ol>
    </>
  );
}

const TABS: { id: Tab; label: string }[] = [
  { id: 'summary', label: 'Summary' },
  { id: 'window', label: 'Window' },
  { id: 'correlate', label: 'Correlate' },
  { id: 'notes', label: 'Notes' },
];

export default function InsightsPanel() {
  const [tab, setTab] = useState<Tab>('summary');
  const rec = useAnalysis((s) => s.rec);
  return (
    <div className={styles.panel}>
      <div className={styles.tabs} role="tablist">
        {TABS.map((t) => (
          <button
            key={t.id}
            type="button"
            role="tab"
            aria-selected={tab === t.id}
            className={tab === t.id ? styles.active : ''}
            onClick={() => setTab(t.id)}
          >
            {t.label}
          </button>
        ))}
      </div>
      {!rec ? (
        <p className={styles.caption}>No recording loaded.</p>
      ) : tab === 'window' ? (
        <WindowTab />
      ) : tab === 'correlate' ? (
        <CorrelateTab />
      ) : tab === 'summary' ? (
        <SummaryTab />
      ) : (
        <NotesTab />
      )}
    </div>
  );
}
