import { create } from 'zustand';

import { useFillProgress } from '@/utils/fillProgress';
import { stripMode } from '@/utils/mode';
import type { FaultName, Scenario, SimControl } from '@/utils/models/sim';
import { diagramOpen, useDiagramLock, useProfile } from '@/utils/profile';
import { useMissionControl } from '@/utils/store';

import {
  endPenalties,
  type GraderState,
  grade,
  newGrader,
  outcome,
  type Report,
  score,
} from './grader';
import { lessonById } from './lessons';
import {
  emptyProgress,
  loadAll,
  type Progress,
  save,
  savedOperator,
  saveOperator,
} from './progress';
import type { Ctx } from './types';

export type Difficulty = 'free' | 'calm' | 'faults' | 'chaos';

export const DifficultyNames: Record<Difficulty, string> = {
  free: 'Free simulation',
  calm: 'Calm: nothing breaks',
  faults: 'One fault, somewhere',
  chaos: 'Two faults, any time',
};

/** The difficulties a marked run offers; a free simulation is its own door. */
export const MarkedDifficulties: Difficulty[] = ['calm', 'faults', 'chaos'];

type Scheduled = {
  at: number;
  fault: FaultName;
  target?: number;
  value?: number;
};

type Active =
  | {
      kind: 'lesson';
      lessonId: string;
      step: number;
      stepAt: number | null; // sim s the step began, once the pad has said its time
      lessonAt: number | null;
      hint: boolean;
      warning: string | null;
      finished: boolean;
      took: number[];
    }
  | {
      kind: 'practice';
      scenario: Scenario;
      difficulty: Difficulty;
      startAt: number | null;
      faults: Scheduled[];
      grader: GraderState;
      phases: { state: number; s: number }[];
    };

type TrainingState = {
  operator: string;
  progress: Progress;
  active: Active | null;
  report: Report | null;
  setOperator: (name: string) => void;
  startLesson: (id: string) => void;
  next: () => void;
  showHint: () => void;
  exit: () => void;
  /** A graded run. A free one keeps the pad's speed, draws no faults and
   *  ends only when the operator ends it. */
  startPractice: (scenario: Scenario, difficulty: Difficulty) => void;
  endPractice: (why?: string) => void;
};

const control = (c: SimControl) => useMissionControl.getState().simControl(c);

// The faults a practice run may draw, with what each needs to name.
const FAULT_POOL: Omit<Scheduled, 'at'>[] = [
  { fault: 'tank_leak' },
  { fault: 'stuck_valve', target: 1 }, // the vent
  { fault: 'stuck_valve', target: 4 }, // N2O fill
  { fault: 'leaky_valve', target: 4 }, // N2O fill does not seal
  { fault: 'sensor_dead', target: 0 }, // regulator outlet (PI-UF)
  { fault: 'sensor_offset', target: 0, value: 5 },
  { fault: 'hydra_offline', target: 2 }, // the N2 hydra
  { fault: 'ematch_dud' },
];

function draw(n: number, latest: number): Scheduled[] {
  const pool = [...FAULT_POOL];
  const out: Scheduled[] = [];
  for (let i = 0; i < n && pool.length; i++) {
    const [f] = pool.splice(Math.floor(Math.random() * pool.length), 1);
    out.push({ ...f, at: 30 + Math.random() * latest });
  }
  return out;
}

function ctxNow(stepAt: number | null, lessonAt: number | null): Ctx | null {
  const s = useMissionControl.getState();
  const sim = s.telemetry.sim;
  if (!sim) return null;
  return {
    t: s.telemetry,
    sim,
    path: stripMode(window.location.pathname),
    diagramOpen: diagramOpen(
      useProfile.getState().profile,
      useDiagramLock.getState().unlocked
    ),
    log: s.log.map((l) => l.info),
    stepS: stepAt === null ? 0 : sim.timeS - stepAt,
    lessonS: lessonAt === null ? 0 : sim.timeS - lessonAt,
  };
}

export const useTraining = create<TrainingState>()((set, get) => ({
  operator: savedOperator(),
  progress: emptyProgress(),
  active: null,
  report: null,

  setOperator: (name) => {
    saveOperator(name);
    set({ operator: name, progress: emptyProgress() });
    loadAll().then((all) => {
      if (get().operator === name)
        set({ progress: all[name] ?? emptyProgress() });
    });
  },

  startLesson: (id) => {
    const l = lessonById(id);
    if (!l) return;
    // The lessons walk Pad's stages, and start with the manual control locked and
    // the fill steps unticked: a fresh pad.
    useProfile.getState().setProfile('pad');
    useFillProgress.getState().clear();
    control({ action: 'reset', scenario: l.scenario, preset: l.preset });
    control({ action: 'speed', value: l.speed ?? 1 });
    set({
      report: null,
      active: {
        kind: 'lesson',
        lessonId: id,
        step: 0,
        stepAt: null,
        lessonAt: null,
        hint: false,
        warning: null,
        finished: false,
        took: [],
      },
    });
    for (const c of l.steps[0].onEnter ?? []) control(c);
  },

  next: () => {
    const a = get().active;
    if (a?.kind !== 'lesson') return;
    const l = lessonById(a.lessonId);
    if (!l) return;
    const now = useMissionControl.getState().telemetry.sim?.timeS ?? 0;
    const took = [...a.took, a.stepAt === null ? 0 : now - a.stepAt];
    if (a.step + 1 >= l.steps.length) {
      set({ active: { ...a, finished: true, took } });
      const { operator, progress } = get();
      const p = {
        ...progress,
        lessons: {
          ...progress.lessons,
          [l.id]: {
            done: true,
            at: Date.now(),
            seconds: took.reduce((x, y) => x + y, 0),
          },
        },
      };
      set({ progress: p });
      save(operator, p);
      return;
    }
    for (const c of l.steps[a.step + 1].onEnter ?? []) control(c);
    set({
      active: {
        ...a,
        step: a.step + 1,
        stepAt: null,
        hint: false,
        warning: null,
        took,
      },
    });
  },

  showHint: () => {
    const a = get().active;
    if (a?.kind === 'lesson') set({ active: { ...a, hint: true } });
  },

  exit: () => set({ active: null }),

  startPractice: (scenario, difficulty) => {
    useProfile.getState().setProfile('pad');
    useFillProgress.getState().clear();
    control({ action: 'reset', scenario, preset: 'empty' });
    if (difficulty !== 'free') control({ action: 'speed', value: 5 });
    const n = difficulty === 'faults' ? 1 : difficulty === 'chaos' ? 2 : 0;
    set({
      report: null,
      active: {
        kind: 'practice',
        scenario,
        difficulty,
        startAt: null,
        faults: draw(n, difficulty === 'chaos' ? 500 : 300),
        grader: newGrader(),
        phases: [],
      },
    });
  },

  endPractice: (reason) => {
    const a = get().active;
    if (a?.kind !== 'practice') return;
    const sim = useMissionControl.getState().telemetry.sim;
    // Ended by hand: the mission may well be over already (a free run never
    // ends itself), so say how it stands rather than call it cut short.
    const c = ctxNow(a.startAt, a.startAt);
    const why =
      reason ??
      (c && outcome(c, a.grader)) ??
      (a.grader.burnoutAt !== null ? 'Fired' : 'Ended early');
    const { score: s, grade: g } = score(a.grader, why);
    const report: Report = {
      scenario: a.scenario,
      difficulty: a.difficulty,
      score: s,
      grade: g,
      outcome: why,
      durationS: sim ? sim.timeS - (a.startAt ?? 0) : 0,
      mistakes: [
        ...a.grader.mistakes,
        ...endPenalties(a.grader, why, sim ? sim.timeS - (a.startAt ?? 0) : 0),
      ],
      phases: a.phases,
      recording: sim?.recording ?? '',
      at: Date.now(),
    };
    const { operator, progress } = get();
    const p = { ...progress, runs: [...progress.runs, report].slice(-50) };
    set({ active: null, report, progress: p });
    save(operator, p);
    control({ action: 'pause' });
  },
}));

/**
 * One look at the pad for whatever is running: a lesson's step checked, a
 * practice run graded and its faults injected on time. Driven by the
 * telemetry, a few times a second.
 */
export function tick() {
  const st = useTraining.getState();
  const a = st.active;
  const sim = useMissionControl.getState().telemetry.sim;
  if (!sim) return;
  if (!a) {
    // On the pad with nothing going (opened from the navbar, a reload, back
    // from a debrief): a free run from here, so End run has a run to mark.
    const page = stripMode(window.location.pathname);
    if (!sim.paused && !/^\/($|start|train|practice)/.test(page)) {
      useTraining.setState({
        report: null,
        active: {
          kind: 'practice',
          scenario: sim.scenario,
          difficulty: 'free',
          startAt: sim.timeS,
          faults: [],
          grader: newGrader(),
          phases: [],
        },
      });
    }
    return;
  }

  if (a.kind === 'lesson') {
    if (a.finished) return;
    // The pad's clock restarts on a reset: the step starts when it has.
    if (a.stepAt === null || sim.timeS < a.stepAt) {
      useTraining.setState({
        active: { ...a, stepAt: sim.timeS, lessonAt: a.lessonAt ?? sim.timeS },
      });
      return;
    }
    const l = lessonById(a.lessonId);
    const step = l?.steps[a.step];
    if (!l || !step) return;
    const c = ctxNow(a.stepAt, a.lessonAt);
    if (!c) return;
    const warning = step.warn?.(c) ?? null;
    if (warning !== a.warning)
      useTraining.setState({ active: { ...a, warning } });
    if (!step.manual && step.done?.(c)) st.next();
    else if (step.hintAfterS && c.stepS > step.hintAfterS && !a.hint)
      st.showHint();
    return;
  }

  // Practice.
  if (a.startAt === null || sim.timeS < a.startAt) {
    useTraining.setState({ active: { ...a, startAt: sim.timeS } });
    return;
  }
  const c = ctxNow(a.startAt, a.startAt);
  if (!c) return;
  const start = a.startAt;
  const due = a.faults.filter((f) => sim.timeS - start >= f.at);
  if (due.length) {
    for (const f of due) {
      control({
        action: 'fault',
        fault: f.fault,
        target: f.target,
        on: true,
        value: f.value,
      });
    }
    useTraining.setState({
      active: { ...a, faults: a.faults.filter((f) => !due.includes(f)) },
    });
  }
  const last = a.phases[a.phases.length - 1];
  if (!last || last.state !== c.t.status.obc.state) {
    a.phases.push({ state: c.t.status.obc.state, s: c.stepS });
  }
  grade(c, a.grader);
  const end = a.difficulty !== 'free' && outcome(c, a.grader);
  if (end) st.endPractice(end);
}

// Start loading the saved operator's record, and tick on telemetry, at most
// four times a second.
if (typeof window !== 'undefined') {
  const op = useTraining.getState().operator;
  if (op) useTraining.getState().setOperator(op);
  let timer: ReturnType<typeof setTimeout> | null = null;
  useMissionControl.subscribe((s, prev) => {
    if (s.telemetry === prev.telemetry || timer) return;
    timer = setTimeout(() => {
      timer = null;
      tick();
    }, 250);
  });
}

// In dev, beside window.arx: a headless browser can drive a lesson.
if (import.meta.env.DEV && typeof window !== 'undefined') {
  (window as unknown as { arxTraining: typeof useTraining }).arxTraining =
    useTraining;
}
