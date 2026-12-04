// How fast each closed-off N2 section is losing pressure (backend/hydrotest). ARX
// measures and reports; it never says whether a loss is acceptable.

import type { Reading } from './telemetry';
import type { ValveID, ValveState } from './valve';

export type HoldStatus =
  | 'open'
  | 'noReading'
  | 'saturated'
  | 'unpressured'
  | 'collecting'
  | 'settling'
  | 'measured';

export type Finding = '' | 'loss' | 'stable' | 'rise';

export type HoldFit = {
  c: number;
  a: number;
  tauS: number;
  rateBarS: number;
  sigmaBarS: number;
  /** Where the rate's stretch starts: the rate is what it is losing now. */
  fromS: number;
  /** Second derivative of pressure over the last 30 s (or 60 s), and its sigma. */
  curvBarS2: number;
  curvSigmaBarS2: number;
  /** The curvature says it is still levelling off. */
  settling: boolean;
};

export type SectionReport = {
  id: string;
  name: string;
  sensor: string;
  pressure: Reading;
  status: HoldStatus;
  finding: Finding;
  valves: { id: ValveID; name: string; state: ValveState; closed: boolean }[];
  manualValves: string[] | null;
  note?: string;
  heldS: number;
  dropBar: number;
  fit: HoldFit | null;
  /** Hold time when settling last ended; 0 if it never settled. */
  settledAtS: number;
  tempCorrectedBarS: number | null;
};

export type HydrotestReport = { sections: SectionReport[] };

export const StatusNames: Record<HoldStatus, string> = {
  open: 'Not closed off',
  noReading: 'No reading',
  saturated: 'Sensor at full scale',
  unpressured: 'Not pressurised',
  collecting: 'Collecting',
  settling: 'Settling',
  measured: 'Measured',
};

/**
 * A hand valve ARX cannot see, still open, keeps feeding the section from its
 * bottle. Its rate then reads as no loss whatever is leaking, so no result is
 * shown until the crew has said it is closed.
 */
export const needsHandValve = (s: SectionReport, confirmed: string[]) =>
  (s.manualValves ?? []).some((m) => !confirmed.includes(m));

/** What the section's measurement shows, in words. Never a judgement of it. */
export function resultLabel(
  s: SectionReport,
  confirmed: string[] = []
): string {
  if (s.status === 'measured' && needsHandValve(s, confirmed)) {
    return 'Confirm hand valve';
  }
  if (s.status !== 'measured') return StatusNames[s.status];
  // What it is doing now (Alex, 2026-11-10): never what the hold has lost.
  // Only more than 1 bar in 10 minutes is called (Alex, 2026-11-16).
  if (s.finding === 'loss') return 'Losing over 1 bar / 10 min';
  if (s.finding === 'rise') return 'Rising over 1 bar / 10 min';
  return 'Under 1 bar / 10 min';
}

/** A rate in bar/s with enough decimals for its size, and a real minus sign. */
export function fmtRate(v: number | null | undefined): string {
  if (v === null || v === undefined) return '—';
  const abs = Math.abs(v);
  const text = abs < 0.001 ? abs.toFixed(5) : abs.toFixed(4);
  if (Number(text) === 0) return text;
  return `${v < 0 ? '−' : '+'}${text}`;
}

/** The fit at t seconds into the hold. */
export function fitAt(f: HoldFit, t: number): number {
  const settling = f.tauS > 0 ? f.a * Math.exp(-t / f.tauS) : 0;
  return f.c + settling + f.rateBarS * t;
}
