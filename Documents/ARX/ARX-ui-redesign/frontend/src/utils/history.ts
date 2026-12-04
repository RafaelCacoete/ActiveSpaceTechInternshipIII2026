import type { Telemetry } from './models/telemetry';

/**
 * The last few minutes of telemetry, kept in the page so it can be drawn.
 *
 * Every chart in ARX is drawn from this, live or replaying: the page already
 * receives every frame it needs, and a replay is private to one page, so a
 * chart fed from anywhere else would show one person's recording to everyone.
 */
export type Sample = {
  /** Milliseconds: into the recording while replaying, since the page opened otherwise. */
  t: number;
  regOut: number | null;
  tankBottom: number | null;
  copv: number | null;
  n2Line: number | null;
  n2oLine: number | null;
  qdLine: number | null;
  probes: (number | null)[];
  bottleWeight: number | null;
  chamberPressure: number | null;
  /** The three thrust loadcells, in cell order. */
  thrustCells: (number | null)[];
  /** Their sum: the three cells are one measurement of one motor. */
  thrust: number | null;
  altitude: number | null;
  velocityZ: number | null;
  accelerationZ: number | null;
  /** 1 once the ematch has fired, 0 before, null while nothing reports it. */
  drogueChute: number | null;
  mainChute: number | null;
};

/**
 * About ten minutes at 20 Hz (the poll rate since 2026-10-02), which is longer
 * than any fill anyone watches at once.
 */
export const MAX_SAMPLES = 12000;

const sum = (values: (number | null)[]): number | null => {
  const known = values.filter((v): v is number => v !== null);
  return known.length ? known.reduce((a, b) => a + b, 0) : null;
};

const flag = (b: boolean | null | undefined): number | null =>
  b === null || b === undefined ? null : b ? 1 : 0;

export function sampleFrom(t: number, telemetry: Telemetry): Sample {
  const s = telemetry.status;
  const cells = [s.liftR.loadcell1, s.liftR.loadcell2, s.liftR.loadcell3];

  return {
    t,
    regOut: s.hydraUf.regOutPressure,
    tankBottom: s.hydraLf.tankBottomPressure,
    copv: s.hydraUf.copvPressure,
    n2Line: s.hydraFs.n2.pressure,
    n2oLine: s.hydraFs.n2o.pressure,
    qdLine: s.hydraFs.quickDc.pressure,
    probes: [
      s.hydraUf.probeThermo1,
      s.hydraUf.probeThermo2,
      s.hydraUf.probeThermo3,
      s.hydraLf.probeThermo1,
      s.hydraLf.probeThermo2,
    ],
    bottleWeight: s.liftFs.n2oLoadcell,
    chamberPressure: s.hydraLf.chamberPressure,
    thrustCells: cells,
    thrust: sum(cells),
    altitude: s.navigator.kalman.altitude ?? s.navigator.gps.altitude,
    velocityZ: s.navigator.kalman.velocityZ,
    accelerationZ: s.navigator.kalman.accelerationZ,
    drogueChute: flag(s.elytra.drogueChuteEmatch),
    mainChute: flag(s.elytra.mainChuteEmatch),
  };
}

/**
 * Appends a sample, and reports the history to keep.
 *
 * Two things reset it rather than append: a different recording, and a
 * playhead that has gone backwards. Drawing a seek as a line would join two
 * moments that never followed each other.
 */
export function append(history: Sample[], next: Sample): Sample[] {
  const last = history[history.length - 1];

  if (last && next.t < last.t) return [next];

  const grown = [...history, next];
  return grown.length > MAX_SAMPLES ? grown.slice(-MAX_SAMPLES) : grown;
}
