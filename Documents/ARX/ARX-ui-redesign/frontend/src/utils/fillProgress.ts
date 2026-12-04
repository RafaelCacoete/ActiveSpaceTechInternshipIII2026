import { create } from 'zustand';

import { MODE } from './mode';
import { MissionState } from './models/missionstate';
import {
  type FillBand,
  Program,
  ProgramNames,
  ProgramState,
} from './models/program';
import { ValveState } from './models/valve';
import { useMissionControl } from './store';

export const FILL_ORDER: Program[] = [
  Program.FillN2,
  Program.PrePressurize,
  Program.FillN2O,
  Program.PostPressurize,
];

/** The steps after the programs, done by hand on the crew's valves. */
export type ManualStep = 'purge' | 'disconnect';
export type FillStep = Program | ManualStep;

/** The fill, in order: the lines are purged before the QDs let go. */
export const STEP_ORDER: FillStep[] = [...FILL_ORDER, 'purge', 'disconnect'];

export const STEP_NAMES: Record<FillStep, string> = {
  ...ProgramNames,
  purge: 'Purge lines',
  disconnect: 'Quick disconnects',
};

export const isProgramStep = (s: FillStep): s is Program =>
  typeof s === 'number';

const KEY = 'arx-fill-done';

// The team's numbers (Alex, 2026-11-10). Each can still be edited on the page.
// Post Pressurize is 51/49 (Alex, 2026-11-24): vent above 51, down to 49.
const CHECKLIST: Record<Program, FillBand> = {
  [Program.FillN2]: { triggerP: 0, targetP: 200, triggerT: 0, targetT: 0 },
  [Program.PrePressurize]: {
    triggerP: 26,
    targetP: 24,
    triggerT: 0,
    targetT: 0,
  },
  [Program.FillN2O]: {
    triggerP: 26,
    targetP: 24,
    triggerT: -15,
    targetT: -10,
  },
  [Program.PostPressurize]: {
    triggerP: 51,
    targetP: 49,
    triggerT: 0,
    targetT: 0,
  },
};

/**
 * Whether this pressure is where the program was asked to bring it. Fill N2 has
 * only a target to reach; the others hold a band and vent down into it from
 * above. For Fill N2O this is pressure alone: it does not say the tank is full.
 */
export function inBand(
  program: Program,
  band: FillBand,
  bar: number | null
): boolean {
  if (bar === null) return false;
  return program === Program.FillN2
    ? bar >= band.targetP
    : bar >= band.targetP && bar <= band.triggerP;
}

/**
 * The list with the running program added, once it has reached its band. A
 * program stopped short of it is not done, and the sequence stays on it.
 */
export function withDone(
  done: FillStep[],
  state: MissionState,
  bands: Record<Program, FillBand>,
  pressureOf: (program: Program) => number | null
): FillStep[] {
  const program = FILL_ORDER.find((p) => ProgramState[p] === state);
  if (program === undefined || done.includes(program)) return done;
  return inBand(program, bands[program], pressureOf(program))
    ? [...done, program]
    : done;
}

/** Under this the N2 line counts as purged (Alex, 2026-11-07). */
export const PURGED_BAR = 1;

/**
 * Whether the crew may call the lines purged: both purges have been open, the
 * valves are closed again, and the N2 line reads empty. Only N2 can be checked:
 * P2 N2O sits before the fill valve and does not see a purge.
 */
export function purgeFinished(
  purgesSeenOpen: boolean,
  allClosed: boolean,
  n2Bar: number | null
): boolean {
  return purgesSeenOpen && allClosed && n2Bar !== null && n2Bar < PURGED_BAR;
}

/** Where the sequence has reached: past the furthest step done. */
export function nextIndex(done: FillStep[]): number {
  return Math.max(-1, ...done.map((s) => STEP_ORDER.indexOf(s))) + 1;
}

/**
 * What is wrong with this pressure against the program's band, or null. Only
 * being over it is: under the target is simply where a fill starts. Above the
 * trigger with the vent open is cortex doing its job, and normal for a long
 * stretch of a vent-fill (Alex, 2026-11-07); with the vent closed, nothing is
 * relieving it.
 */
export function bandAlert(
  program: Program,
  band: FillBand,
  bar: number | null,
  venting: boolean
): string | null {
  if (bar === null) return null;
  if (venting && program !== Program.FillN2) return null;
  // Fill N2 has only a target; the others vent above their trigger.
  const [limit, name] =
    program === Program.FillN2
      ? [band.targetP, 'target']
      : [band.triggerP, 'trigger'];
  return bar > limit
    ? `Above ${name} by ${(bar - limit).toFixed(1)} bar`
    : null;
}

function readSaved(): FillStep[] {
  // A sim tab's pad dies with its connection, so its list must too.
  if (MODE !== 'live') return [];
  try {
    return JSON.parse(sessionStorage.getItem(KEY) ?? '[]');
  } catch {
    return [];
  }
}

function save(done: FillStep[]) {
  if (MODE !== 'live') return;
  try {
    sessionStorage.setItem(KEY, JSON.stringify(done));
  } catch {
    // Private browsing: the list still lasts as long as the page.
  }
}

/**
 * Which programs reached their band while cortex was running them, watched from
 * the store whichever page is open. Cortex reports no history, so this is all ARX
 * knows. The bands live here too, so a page change does not lose an edit.
 */
export const useFillProgress = create<{
  done: FillStep[];
  /** Both purge valves have been open since the list was cleared. */
  purgesSeenOpen: boolean;
  /** What the N2O bottle weighed when Fill N2O first ran, for what has loaded. */
  n2oStartKg: number | null;
  bands: Record<Program, FillBand>;
  setBand: (program: Program, band: FillBand) => void;
  markDone: (step: FillStep) => void;
  clear: () => void;
}>()((set, get) => ({
  done: readSaved(),
  purgesSeenOpen: false,
  n2oStartKg: null,
  bands: CHECKLIST,
  setBand: (program, band) =>
    set((s) => ({ bands: { ...s.bands, [program]: band } })),
  markDone: (step) => {
    const { done } = get();
    if (done.includes(step)) return;
    const next = [...done, step];
    save(next);
    set({ done: next });
  },
  clear: () => {
    n2oPurgeSeen = false;
    n2PurgeSeen = false;
    save([]);
    set({ done: [], purgesSeenOpen: false, n2oStartKg: null });
  },
}));

let lastSimT: number | undefined;
let n2oPurgeSeen = false;
let n2PurgeSeen = false;

useMissionControl.subscribe((s) => {
  // A simulator reset sends its clock back, and it is a new pad.
  const simT = s.telemetry.sim?.timeS;
  if (lastSimT !== undefined && (simT === undefined || simT < lastSimT)) {
    useFillProgress.getState().clear();
  }
  lastSimT = simT;

  const { done, bands } = useFillProgress.getState();
  const st = s.telemetry.status;
  const { n2, n2o } = st.hydraFs;
  n2oPurgeSeen ||= n2o.purgeValve === ValveState.Opened;
  n2PurgeSeen ||= n2.purgeValve === ValveState.Opened;
  if (
    n2oPurgeSeen &&
    n2PurgeSeen &&
    !useFillProgress.getState().purgesSeenOpen
  ) {
    useFillProgress.setState({ purgesSeenOpen: true });
  }
  const weight = st.liftFs.n2oLoadcell;
  if (
    st.obc.state === MissionState.FillN2O &&
    weight &&
    useFillProgress.getState().n2oStartKg === null
  ) {
    useFillProgress.setState({ n2oStartKg: weight });
  }
  const next = withDone(done, st.obc.state, bands, (p) =>
    p === Program.FillN2
      ? (st.hydraUf.copvPressure ?? n2.pressure)
      : st.hydraLf.tankBottomPressure
  );
  if (next !== done) {
    save(next);
    useFillProgress.setState({ done: next });
  }
});
