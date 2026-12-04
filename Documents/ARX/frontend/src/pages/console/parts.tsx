import { Lock } from 'lucide-react';

import { commands } from '@/utils/commands';
import type { Sample } from '@/utils/history';
import { etaS, fmtDuration, fmtRate, rateOf } from '@/utils/insights';
import { MODE } from '@/utils/mode';
import type { ValveID } from '@/utils/models/valve';
import { ValveState } from '@/utils/models/valve';
import { diagramOpen, useDiagramLock, useProfile } from '@/utils/profile';
import { useTelemetry } from '@/utils/source';
import { useMissionControl } from '@/utils/store';

import styles from './console.module.scss';
import type { TracePoint } from './TraceChart';

export const isOpen = (s: ValveState) =>
  s === ValveState.Opened || s === ValveState.Opening;

/**
 * Every board cortex polls, by name, green while it answers and red with how
 * long it has been silent when it does not (Alex, 2026-11-10): which one is
 * lost is read off its place in the row, not searched for.
 */
export function BoardRow() {
  const boards = useTelemetry((t) => t.status.boards);
  if (!boards?.length) return null;
  return (
    <ul className={styles.boards} aria-label="Boards">
      {boards.map((b) => (
        <li
          key={b.board}
          className={b.live ? '' : styles.boardDown}
          title={
            b.live
              ? `${b.board} answering`
              : b.ageS === null
                ? `${b.board} has not answered since cortex started`
                : `${b.board} silent for ${b.saturated ? 'over 25' : b.ageS.toFixed(0)} s`
          }
        >
          <i aria-hidden="true" />
          {b.board === 'Navigator' ? 'NAV' : b.board.replace(/^Hydra\s*/, '')}
          {!b.live && (
            <em>
              {b.ageS === null
                ? 'never'
                : `${b.saturated ? '>25' : b.ageS.toFixed(0)} s`}
            </em>
          )}
        </li>
      ))}
    </ul>
  );
}

/** One valve of a by-hand step, as a toggle: this step is what it is for. */
export function StepValve({
  id,
  name,
  state,
  disabled = false,
}: {
  id: ValveID;
  name: string;
  state: ValveState;
  disabled?: boolean;
}) {
  const hasControl = useMissionControl((s) => s.hasControl);
  const opened = isOpen(state);
  return (
    <button
      type="button"
      className={`${styles.stepValve} ${opened ? styles.stepValveOpen : ''}`}
      aria-label={`${name}, ${state === ValveState.Unknown ? 'unknown' : opened ? 'open' : 'closed'}`}
      aria-pressed={opened}
      disabled={!hasControl || disabled}
      onClick={() => commands.setValve(id, !opened)}
    >
      {state === ValveState.Unknown ? '?' : opened ? 'Open' : 'Closed'}
    </button>
  );
}

export function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div className={styles.stat}>
      <span>{label}</span>
      <strong>{value}</strong>
    </div>
  );
}

export function Hero({
  title,
  value,
  unit,
  name,
  alert,
  over = false,
  danger = false,
  children,
  status,
}: {
  title: string;
  value: string;
  unit: string;
  name: string;
  alert?: string | null;
  over?: boolean;
  danger?: boolean;
  /** Under the number: its gauge and its trend. */
  children?: React.ReactNode;
  /** The line under the gauge when nothing is wrong: the trend, say. */
  status?: React.ReactNode;
}) {
  return (
    <div className={`${styles.action} ${danger ? styles.abort : ''}`}>
      <h2>{title}</h2>
      <h1 className={over ? styles.over : ''}>
        {value}
        <small>{unit}</small>
      </h1>
      <p className={styles.vessel}>{name}</p>
      {children}
      {/* Always there, so a warning moves nothing below it. */}
      {/* One line, always there: a warning takes the trend's place, so it
          moves nothing below it. */}
      {alert ? (
        <p className={styles.alert}>▲ {alert}</p>
      ) : (
        (status ?? <p className={styles.alert}>{'\u00a0'}</p>)
      )}
    </div>
  );
}

export type GaugeMark = { v: number; label: string };

/**
 * Where a reading stands against what the step asks of it: a bar from zero,
 * the band the program holds shaded, each limit named under its tick.
 */
export function BandGauge({
  value,
  max,
  marks,
  band,
}: {
  value: number | null;
  max: number;
  marks: GaugeMark[];
  /** The stretch the program brings the reading into. */
  band?: [number, number];
}) {
  const pct = (v: number) => `${Math.min(Math.max(v / max, 0), 1) * 100}%`;
  return (
    // The number itself is in the heading above; this only draws it.
    <div className={styles.gauge} aria-hidden="true">
      <div className={styles.gaugeTrack}>
        {band && (
          <i
            className={styles.gaugeBand}
            style={{
              left: pct(band[0]),
              right: `calc(100% - ${pct(band[1])})`,
            }}
          />
        )}
        {value !== null && (
          <i className={styles.gaugeFill} style={{ width: pct(value) }} />
        )}
        {marks.map((m) => (
          <i
            key={m.label}
            className={styles.gaugeTick}
            style={{ left: pct(m.v) }}
          />
        ))}
      </div>
      <div className={styles.gaugeLabels}>
        {marks.map((m, i) => (
          <span
            key={m.label}
            // The lower limit reads leftwards and the upper rightwards, so two
            // close together do not print over each other.
            className={
              marks.length > 1
                ? i === 0
                  ? styles.gaugeLeft
                  : styles.gaugeRight
                : // One mark: centred on its tick, but never past the ends.
                  m.v / max < 0.2
                  ? styles.gaugeStart
                  : m.v / max > 0.8
                    ? styles.gaugeEnd
                    : styles.gaugeMid
            }
            style={{ left: pct(m.v) }}
          >
            {m.label}
          </span>
        ))}
      </div>
    </div>
  );
}

// Under this a slope is noise: the reading is holding.
const STEADY_BAR_MIN = 0.3;

/** Which way a reading is going and how fast, and when it gets there. */
export function Trend({
  history,
  pick,
  now,
  target,
  unit = 'bar',
}: {
  history: Sample[];
  pick: (h: Sample) => number | null;
  now: number | null;
  /** Given while a program is bringing the reading to it. */
  target?: number;
  unit?: string;
}) {
  const rate = rateOf(history, pick);
  let text = '\u00a0';
  if (rate !== null && now !== null) {
    const perMin = rate * 60;
    const eta =
      target !== undefined && now < target ? etaS(now, target, rate) : null;
    text =
      Math.abs(perMin) < STEADY_BAR_MIN
        ? 'Steady'
        : `${perMin > 0 ? 'Rising' : 'Falling'} ${fmtRate(Math.abs(rate), unit).replace('+', '')}`;
    if (eta) text += `, ${target} ${unit} in about ${fmtDuration(eta)}`;
  }
  return <p className={styles.trend}>{text}</p>;
}

/** Why the button below does nothing yet, said where the operator is looking. */
export function Blocked({ children }: { children: React.ReactNode }) {
  return (
    <p className={styles.blocked}>
      <Lock aria-hidden="true" />
      {children}
    </p>
  );
}

/** The line every commanding page shows a page that is only watching. */
export function NeedsControl() {
  const hasControl = useMissionControl((s) => s.hasControl);
  const held = useMissionControl((s) => s.controlHeld);
  if (hasControl || MODE !== 'live') return null;
  return (
    <Blocked>
      {held
        ? 'Another page holds control. This one is watching.'
        : 'Watching only. Take control, top right, to command.'}
    </Blocked>
  );
}

export const fmtBar = (v: number | null | undefined, digits = 1) =>
  v === null || v === undefined ? '—' : v.toFixed(digits);

/** A channel of the history over the last windowS seconds, t counting back from 0. */
export function seriesOf(
  history: Sample[],
  windowS: number,
  pick: (h: Sample) => number | null
): TracePoint[] {
  if (!history.length) return [];
  const end = history[history.length - 1].t;
  const out: TracePoint[] = [];
  for (const h of history) {
    const age = (end - h.t) / 1000;
    const v = pick(h);
    if (age <= windowS && v !== null) out.push({ t: -age, v });
  }
  return out;
}

/**
 * The diagram's valve switch, the same on every page that draws it: Bench is
 * always unlocked, Pad behind a switch. `live` is whether a click commands.
 */
export function useValveLock() {
  const profile = useProfile((s) => s.profile);
  const hasControl = useMissionControl((s) => s.hasControl);
  const manual = useDiagramLock((s) => s.unlocked);
  const setManual = useDiagramLock((s) => s.setUnlocked);
  const unlocked = diagramOpen(profile, manual);
  return {
    profile,
    manual,
    setManual,
    unlocked,
    hasControl,
    live: unlocked && hasControl,
  };
}

export function ValveTools({
  lock,
}: {
  lock: ReturnType<typeof useValveLock>;
}) {
  const { profile, manual, setManual, unlocked, hasControl } = lock;
  // A replay commands nothing, so it offers no switch.
  if (MODE === 'replay') return null;
  return (
    <div className={styles.valveTools}>
      <div className={styles.toolRow}>
        {unlocked && (
          <button
            type="button"
            className={styles.toolButton}
            disabled={!hasControl}
            onClick={commands.releaseAll}
          >
            All to Auto
          </button>
        )}
        {profile === 'pad' && (
          <button
            type="button"
            data-tour="diagram-lock"
            className={`${styles.manual} ${manual ? styles.manualOn : ''}`}
            aria-pressed={manual}
            onClick={() => setManual(!manual)}
          >
            <i aria-hidden="true" />
            {!manual
              ? 'Manual control locked'
              : hasControl
                ? 'Manual control unlocked'
                : 'Manual locked: no control'}
          </button>
        )}
      </div>
      {unlocked && <span>Right-click a valve for Auto</span>}
    </div>
  );
}
