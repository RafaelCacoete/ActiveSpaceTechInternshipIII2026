import { useEffect, useMemo, useState } from 'react';

import { commands } from '@/utils/commands';
import { MODE } from '@/utils/mode';
import {
  fitAt,
  fmtRate,
  needsHandValve,
  resultLabel,
  type SectionReport,
} from '@/utils/models/hydrotest';
import { useChartHistory, useTelemetry } from '@/utils/source';
import { useMissionControl } from '@/utils/store';

import styles from './console.module.scss';
import {
  BoardRow,
  fmtBar,
  Hero,
  Stat,
  useValveLock,
  ValveTools,
} from './parts';
import Shell from './Shell';
import StationDiagram from './StationDiagram';
import TraceChart, { type TracePoint } from './TraceChart';

// Which of the charts' channels is each section's transducer.
const CHANNEL: Record<
  string,
  'n2Line' | 'n2oLine' | 'copv' | 'regOut' | 'tankBottom' | 'qdLine'
> = {
  n2Line: 'n2Line',
  n2oLine: 'n2oLine',
  copv: 'copv',
  regOut: 'regOut',
  tank: 'tankBottom',
  qd: 'qdLine',
};

const IDLE_WINDOW_S = 120;
const FIT_AHEAD = 0.15;
// Never zoom past this: at 0.01 bar a tick, noise otherwise fills the plot.
const MIN_SPAN_BAR = 2;
const API = '/api/hydrotest/results';

type SavedResult = {
  name: string;
  at: string;
  section: string;
  sensor: string;
  pressure: number;
  rateBarS: number;
  sigmaBarS: number;
  heldS: number;
  changeBar: number;
  source: string;
};

/**
 * One point a second: the fit runs on the same, and 20 Hz is only noise here.
 * The bins are whole seconds of the clock, not of the chart: cut from "now",
 * every redraw would regroup the readings and the line would shiver.
 */
export function perSecond(
  samples: { t: number; v: number }[],
  toChart: (ms: number) => number
): TracePoint[] {
  const out: TracePoint[] = [];
  let bin = Number.NaN;
  let sum = 0;
  let n = 0;
  for (const p of samples) {
    const b = Math.floor(p.t / 1000);
    if (b !== bin && n) {
      out.push({ t: toChart(bin * 1000 + 500), v: sum / n });
      sum = 0;
      n = 0;
    }
    bin = b;
    sum += p.v;
    n += 1;
  }
  if (n) out.push({ t: toChart(bin * 1000 + 500), v: sum / n });
  return out;
}

function csv(results: SavedResult[]): string {
  const cols = Object.keys(results[0]) as (keyof SavedResult)[];
  const cell = (v: string | number) =>
    typeof v === 'string' ? `"${v.replaceAll('"', '""')}"` : String(v);
  return [
    cols.join(','),
    ...results.map((r) => cols.map((c) => cell(r[c])).join(',')),
  ].join('\n');
}

function resultClass(s: SectionReport, confirmed: string[]): string {
  if (needsHandValve(s, confirmed)) return styles.waiting;
  if (s.status === 'measured' && s.finding === 'loss') return styles.loss;
  if (s.status === 'measured' && s.finding === 'rise') return styles.rise;
  if (s.status === 'measured') return styles.stable;
  return styles.waiting;
}

/** The next thing the operator has to do for this section, in words. */
function nextStep(s: SectionReport): string {
  switch (s.status) {
    case 'open':
      return 'The hold starts when every valve below is closed.';
    case 'noReading':
      return `${s.sensor} has no reading. Check the transducer and its board.`;
    case 'saturated':
      return `${s.sensor} is at the top of its range. Bring the pressure down.`;
    case 'unpressured':
      return 'Pressurise this section with N2, then close it off.';
    case 'collecting':
      return 'Hold. Keep every valve closed.';
    case 'settling':
      return 'Hold. The temperature is still moving, so this rate can change.';
    default:
      return 'The rate is what it loses now, and follows the leak if it changes.';
  }
}

export default function HydroTestPage() {
  const report = useTelemetry((t) => t.hydrotest);
  const hasControl = useMissionControl((s) => s.hasControl);
  const history = useChartHistory();
  const lock = useValveLock();
  const [picked, setPicked] = useState('tank');
  const [confirmed, setConfirmed] = useState<string[]>([]);
  const [name, setName] = useState('');
  const [saved, setSaved] = useState<SavedResult[]>([]);
  const [saveError, setSaveError] = useState<string | null>(null);

  const load = () =>
    fetch(API)
      .then((r) => r.json())
      .then(setSaved)
      .catch(() => setSaveError('Could not read the saved results'));
  // biome-ignore lint/correctness/useExhaustiveDependencies: once, on opening
  useEffect(() => {
    load();
  }, []);

  const sections = report?.sections ?? [];
  const s = sections.find((x) => x.id === picked) ?? sections[0];
  const heldS = s?.heldS ?? 0;
  const fit = s?.fit ?? null;
  const channel = s ? CHANNEL[s.id] : undefined;
  const rateShown = Boolean(fit && s && s.status !== 'open');

  const points = useMemo<TracePoint[]>(() => {
    if (!channel || !history.length) return [];
    const end = history[history.length - 1].t;
    const windowS = heldS > 0 ? heldS : IDLE_WINDOW_S;
    // The first second straddles the hold's start: a reading from before it
    // (the line still filling) would drop in and out of the window.
    const from = end - (windowS - (heldS > 0 ? 1 : 0)) * 1000;
    const samples: { t: number; v: number }[] = [];
    for (const h of history) {
      const v = h[channel];
      if (h.t >= from && v !== null) samples.push({ t: h.t, v });
    }
    return perSecond(samples, (ms) => windowS - (end - ms) / 1000);
  }, [history, channel, heldS]);

  const fitLine = useMemo<TracePoint[]>(() => {
    if (!fit || heldS <= 0) return [];
    const end = heldS * (1 + FIT_AHEAD);
    const from = fit.fromS;
    return Array.from({ length: 80 }, (_, i) => {
      const t = from + ((end - from) * i) / 79;
      return { t, v: fitAt(fit, t) };
    });
  }, [fit, heldS]);

  const open = s?.valves.filter((v) => !v.closed) ?? [];
  const pendingHand = (s?.manualValves ?? []).filter(
    (m) => !confirmed.includes(m)
  );
  const canSave =
    s?.status === 'measured' &&
    fit !== null &&
    pendingHand.length === 0 &&
    name.trim() !== '';

  const save = () => {
    if (!s || !fit) return;
    const result: SavedResult = {
      name: name.trim(),
      at: new Date().toISOString(),
      section: s.name,
      sensor: s.sensor,
      pressure: s.pressure ?? 0,
      rateBarS: fit.rateBarS,
      sigmaBarS: fit.sigmaBarS,
      heldS: s.heldS,
      changeBar: -s.dropBar,
      source: MODE,
    };
    setSaveError(null);
    fetch(API, { method: 'POST', body: JSON.stringify(result) })
      .then((r) => {
        if (!r.ok) throw new Error();
        setName('');
        return load();
      })
      .catch(() => setSaveError('The result was not saved'));
  };

  const exportCsv = () => {
    const url = URL.createObjectURL(
      new Blob([csv(saved)], { type: 'text/csv' })
    );
    const a = document.createElement('a');
    a.href = url;
    a.download = 'hydraulic_tests.csv';
    a.click();
    URL.revokeObjectURL(url);
  };

  // This section's own, from this kind of tab: a sim's number is not a test's.
  const mine = saved
    .filter((r) => r.section === s?.name && r.source === MODE)
    .slice(-3)
    .reverse();

  return (
    <Shell>
      <div className={styles.page}>
        <section className={styles.left}>
          <div className={styles.heroWrap}>
            <Hero
              title={s?.name ?? 'Hydraulic test'}
              value={rateShown && fit ? fmtRate(fit.rateBarS) : '—'}
              unit="bar/s"
              name={
                s
                  ? `${s.sensor}, ${fmtBar(s.pressure)} bar`
                  : 'Waiting for cortex'
              }
            />
            {s && (
              <p className={`${styles.result} ${resultClass(s, confirmed)}`}>
                {resultLabel(s, confirmed)}
              </p>
            )}
          </div>

          <ol className={styles.sections}>
            {sections.map((x) => (
              <li key={x.id}>
                <button
                  type="button"
                  className={x.id === s?.id ? styles.stepOn : ''}
                  aria-current={x.id === s?.id ? 'step' : undefined}
                  onClick={() => setPicked(x.id)}
                >
                  <b>{x.name}</b>
                  <span>{fmtBar(x.pressure)} bar</span>
                  <em
                    className={x.id === s?.id ? '' : resultClass(x, confirmed)}
                  >
                    {resultLabel(x, confirmed)}
                  </em>
                  <span>
                    {x.fit && x.status !== 'open'
                      ? `${fmtRate(x.fit.rateBarS)} bar/s`
                      : ''}
                  </span>
                </button>
              </li>
            ))}
          </ol>

          <div className={styles.detail}>
            {s && (
              <>
                <p>{nextStep(s)}</p>
                {heldS > 0 && (
                  <div className={styles.flightStats}>
                    <Stat
                      label="Uncertainty"
                      value={
                        rateShown && fit ? `± ${fit.sigmaBarS.toFixed(5)}` : '—'
                      }
                    />
                    <Stat
                      label="Held"
                      value={heldS > 0 ? `${heldS.toFixed(0)} s` : '—'}
                    />
                    <Stat
                      label="Temp. corrected"
                      value={
                        s.tempCorrectedBarS === null
                          ? '—'
                          : `${fmtRate(s.tempCorrectedBarS)} bar/s`
                      }
                    />
                  </div>
                )}
                {open.length > 0 && (
                  <div className={styles.closeRow}>
                    {open.map((v) => (
                      <button
                        type="button"
                        key={v.id}
                        className={styles.toolButton}
                        disabled={!hasControl}
                        onClick={() => commands.setValve(v.id, false)}
                      >
                        Close {v.name}
                      </button>
                    ))}
                  </div>
                )}
                {(s.manualValves ?? []).map((m) => (
                  <label key={m} className={styles.handValve}>
                    <input
                      type="checkbox"
                      checked={confirmed.includes(m)}
                      onChange={(e) =>
                        setConfirmed(
                          e.target.checked
                            ? [...confirmed, m]
                            : confirmed.filter((x) => x !== m)
                        )
                      }
                    />
                    {m} closed
                  </label>
                ))}
              </>
            )}
            {saveError && <p className={styles.note}>{saveError}</p>}
          </div>

          <div className={styles.bottom}>
            <input
              className={styles.nameInput}
              placeholder="Test name"
              aria-label="Test name"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
            <button
              type="button"
              className={styles.primary}
              disabled={!canSave}
              onClick={save}
            >
              Save result
            </button>
          </div>
        </section>

        <section className={styles.right}>
          <div className={styles.station} data-tour="diagram">
            <BoardRow />
            <ValveTools lock={lock} />
            <StationDiagram live={lock.live} section={s?.id} />
          </div>
          <div className={styles.charts}>
            <TraceChart
              points={points}
              fit={fitLine}
              settledAt={
                // The backend reads the second derivative: settling lasts as
                // long as the curvature says the pressure is still levelling.
                s?.status === 'settling'
                  ? heldS
                  : s && s.settledAtS > 0
                    ? s.settledAtS
                    : null
              }
              label={`${s?.sensor ?? ''}, bar`}
              fitLabel="Fit"
              minSpan={MIN_SPAN_BAR}
              // A fixed axis: from the data's own first point, the left edge
              // moved every time an old reading slid out.
              domain={
                heldS > 0 ? [0, heldS * (1 + FIT_AHEAD)] : [0, IDLE_WINDOW_S]
              }
              hideValue
            />
            <div className={styles.history}>
              <div className={styles.historyHead}>
                <b>Saved for this section</b>
                <button
                  type="button"
                  className={styles.toolButton}
                  disabled={saved.length === 0}
                  onClick={exportCsv}
                >
                  Export all
                </button>
              </div>
              {mine.length === 0 ? (
                <p>Nothing saved yet.</p>
              ) : (
                <table>
                  <tbody>
                    {mine.map((r) => (
                      <tr key={r.at}>
                        <td>{r.name}</td>
                        <td>{r.at.slice(0, 10)}</td>
                        <td>{fmtRate(r.rateBarS)} bar/s</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </div>
          </div>
        </section>
      </div>
    </Shell>
  );
}
