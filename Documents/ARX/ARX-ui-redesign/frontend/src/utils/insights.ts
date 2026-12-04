import { useEffect, useState } from 'react';

import { valveState } from './commands';
import { cortexHeard } from './cortex';
import { FILL_ORDER, useFillProgress } from './fillProgress';
import type { Sample } from './history';
import { MODE, type Mode } from './mode';
import { MissionState } from './models/missionstate';
import {
  type FillBand,
  Program,
  ProgramNames,
  ProgramState,
} from './models/program';
import type { Telemetry } from './models/telemetry';
import { ValveID, ValveNames, ValveState } from './models/valve';
import { OX_SAFETY_RELEASE_BAR, useOxSafety } from './oxSafety';
import { type Profile, useDiagramLock, useProfile } from './profile';
import { useMissionControl } from './store';

/**
 * What the console has noticed, in words: the advisor at the foot of every
 * page. Each insight is a measurement or a fact with what to do about it, never
 * a verdict the team has not asked ARX to give (a leak's size is theirs to
 * judge). Pure functions of telemetry and its recent history, so each rule has
 * a test.
 */
export type InsightLevel = 'crit' | 'warn' | 'info' | 'ok';

export type Insight = {
  id: string;
  level: InsightLevel;
  text: string;
};

export type InsightContext = {
  mode: Mode;
  profile: Profile;
  backend: boolean;
  hasControl: boolean;
  controlHeld: boolean;
  /** Pad's switch over the diagram's valves is off its lock. */
  manualUnlocked: boolean;
  oxSafety: boolean;
  bands: Record<Program, FillBand>;
  /** Seconds cortex has been in its present state, on the history's clock. */
  stateForS: number;
};

const RANK: Record<InsightLevel, number> = { crit: 0, warn: 1, info: 2, ok: 3 };

/**
 * The slope of a channel over the last `windowS` seconds, per second, by least
 * squares; null with too little to tell (under half the window, or five
 * samples). A fit, not a difference of two readings: one noisy sample must not
 * swing it.
 */
export function rateOf(
  history: Sample[],
  pick: (h: Sample) => number | null,
  windowS = 20
): number | null {
  if (!history.length) return null;
  const end = history[history.length - 1].t;
  let n = 0;
  let sx = 0;
  let sy = 0;
  let sxx = 0;
  let sxy = 0;
  let first = 0;
  for (let i = history.length - 1; i >= 0; i--) {
    const x = (history[i].t - end) / 1000;
    if (-x > windowS) break;
    const y = pick(history[i]);
    if (y === null) continue;
    n++;
    sx += x;
    sy += y;
    sxx += x * x;
    sxy += x * y;
    first = x;
  }
  if (n < 5 || -first < windowS / 2) return null;
  const d = n * sxx - sx * sx;
  return d === 0 ? null : (n * sxy - sx * sy) / d;
}

/** Seconds until `now` reaches `target` at `rate`, or null if it never will soon. */
export function etaS(
  now: number | null,
  target: number,
  rate: number | null
): number | null {
  if (now === null || rate === null) return null;
  const left = target - now;
  if (left === 0) return 0;
  // Moving away, or so slowly that a time would be a guess.
  if (rate === 0 || Math.sign(left) !== Math.sign(rate)) return null;
  const s = left / rate;
  return s > 3600 ? null : s;
}

export function fmtDuration(s: number): string {
  if (s < 60) return `${Math.max(1, Math.round(s))} s`;
  const m = Math.floor(s / 60);
  const rest = Math.round((s - m * 60) / 10) * 10;
  return rest === 0 || m >= 10
    ? `${m} min`
    : rest === 60
      ? `${m + 1} min`
      : `${m} min ${rest} s`;
}

/** A rate per second as the operator reads it: per minute, signed. */
export function fmtRate(perS: number, unit = 'bar'): string {
  const perMin = perS * 60;
  const digits = Math.abs(perMin) >= 10 ? 0 : 1;
  const text = Math.abs(perMin).toFixed(digits);
  const sign = Number(text) === 0 ? '' : perMin > 0 ? '+' : '−';
  return `${sign}${text} ${unit}/min`;
}

/** The page of the journey the rocket's own state belongs to, if any. */
export function stageOfState(state: MissionState): string | null {
  if (state >= MissionState.FillN2 && state <= MissionState.PostPressurize) {
    return '/fill';
  }
  if (state === MissionState.Armed || state === MissionState.Ignition) {
    return '/arm';
  }
  if (state >= MissionState.Launch && state <= MissionState.MainDescent) {
    return '/flight';
  }
  return state === MissionState.Recovery ? '/recovery' : null;
}

/** The radio link as cortex hears mission control, in a word. */
export function linkWord(
  rssiDbm: number | null | undefined,
  snrDb: number | null | undefined
): 'Strong' | 'Good' | 'Weak' | null {
  if (rssiDbm === null || rssiDbm === undefined) return null;
  if (rssiDbm < -110 || (snrDb ?? 0) < -7) return 'Weak';
  return rssiDbm < -90 ? 'Good' : 'Strong';
}

// Below these a slope is noise and warming, not news.
const RISE_BAR_S = 0.5 / 60;
const STALL_BAR_S = 0.3 / 60;
const STALL_AFTER_S = 20;
/** The N2 tank and the N2 line count as equal within this (two 250 bar transducers). */
export const EQUAL_BAR = 2.5;

const isOpen = (s: ValveState) =>
  s === ValveState.Opened || s === ValveState.Opening;

export function insightsFor(
  t: Telemetry,
  history: Sample[],
  c: InsightContext
): Insight[] {
  const out: Insight[] = [];
  const add = (id: string, level: InsightLevel, text: string) =>
    out.push({ id, level, text });
  const s = t.status;
  const state = s.obc.state;
  const heard = cortexHeard(t);

  if (!c.backend) {
    add(
      'backend',
      'crit',
      'The ARX backend is not answering. Nothing on this page is live.'
    );
    return out;
  }
  if (c.mode === 'live' && !t.currentPort.state) {
    add(
      'port',
      'crit',
      t.availablePorts.length
        ? 'Mission control is not answering. Pick its port, or press Search.'
        : 'No board on USB. Plug mission control in.'
    );
    return out;
  }
  if (!heard) {
    add('cortex', 'crit', 'Waiting for cortex to answer. No reading is known.');
    return out;
  }

  const tank = s.hydraLf.tankBottomPressure;
  const copv = s.hydraUf.copvPressure ?? s.hydraFs.n2.pressure;
  const program = FILL_ORDER.find((p) => ProgramState[p] === state);
  const busy = state !== MissionState.Idle && state !== MissionState.Abort;

  if (state === MissionState.Abort) {
    add(
      'abort',
      'crit',
      tank !== null && tank > 2
        ? `Abort: the tank is emptying, ${tank.toFixed(1)} bar left. Exit abort once it is empty.`
        : 'Abort: the tank is empty. Exit abort closes the abort valve.'
    );
  }

  const down = (s.boards ?? []).filter((b) => !b.live);
  if (down.length) {
    const names = down
      .map((b) => b.board.replace(/^Hydra\s*/, 'Hydra '))
      .join(', ');
    add(
      'boards',
      'crit',
      `${names} ${down.length > 1 ? 'are' : 'is'} not answering cortex: ${down.length > 1 ? 'their' : 'its'} valves and readings are unknown.`
    );
  } else {
    const unknown = Object.values(ValveID).filter(
      (v) => valveState(t, v) === ValveState.Unknown
    );
    if (unknown.length) {
      add(
        'unknown',
        'warn',
        `Position unknown: ${unknown.map((v) => ValveNames[v]).join(', ')}.`
      );
    }
  }

  if (c.oxSafety && isOpen(s.hydraUf.ventValve)) {
    add(
      'ox',
      'warn',
      `Ox safety: the tank passed its limit and cortex is venting it down to ${OX_SAFETY_RELEASE_BAR} bar.`
    );
  }

  if (c.mode !== 'replay' && busy && !t.recording) {
    add(
      'recording',
      state >= MissionState.Armed ? 'crit' : 'warn',
      'ARX is not recording. Press Record, or this run is lost.'
    );
  }

  // A program that is running and getting nowhere: the usual cause is a hand
  // valve nobody opened, which ARX cannot see.
  if (program !== undefined && c.stateForS >= STALL_AFTER_S) {
    const band = c.bands[program];
    if (program === Program.FillN2) {
      const rate = rateOf(history, (h) => h.copv ?? h.n2Line);
      if (
        copv !== null &&
        copv < band.targetP - 1 &&
        rate !== null &&
        rate < STALL_BAR_S
      ) {
        add(
          'stall',
          'warn',
          'Fill N2 is running and the N2 tank is not rising. Is the N2 bottle open?'
        );
      }
    }
    if (program === Program.FillN2O && s.liftFs.n2oLoadcell) {
      const rate = rateOf(history, (h) => h.bottleWeight || null);
      const tankRate = rateOf(history, (h) => h.tankBottom);
      if (
        rate !== null &&
        rate > -0.2 / 60 &&
        tankRate !== null &&
        Math.abs(tankRate) < STALL_BAR_S &&
        tank !== null &&
        tank < band.targetP
      ) {
        add(
          'stall',
          'warn',
          'Fill N2O is running and the bottle is not getting lighter. Is the N2O bottle open?'
        );
      }
    }
  }

  // Post Pressurize holds N2 Fill open so the bottle tops the N2 tank up; a
  // stop before the two are equal sends the tank to the pad short.
  if (state === MissionState.PostPressurize) {
    const line = s.hydraFs.n2.pressure;
    const tankN2 = s.hydraUf.copvPressure;
    if (
      line !== null &&
      tankN2 !== null &&
      Math.abs(line - tankN2) > EQUAL_BAR
    ) {
      add(
        'equalize',
        'warn',
        `Do not stop Post Pressurize yet: the N2 tank is at ${tankN2.toFixed(1)} bar and the N2 line at ${line.toFixed(1)} bar.`
      );
    }
  }

  // What the running program is doing, as a number and a time.
  if (program !== undefined && !out.some((i) => i.id === 'stall')) {
    const band = c.bands[program];
    const n2 = program === Program.FillN2;
    const now = n2 ? copv : tank;
    const rate = rateOf(history, (h) =>
      n2 ? (h.copv ?? h.n2Line) : h.tankBottom
    );
    const vessel = n2 ? 'N2 tank' : 'N2O tank';
    if (now !== null && rate !== null) {
      const eta = now < band.targetP ? etaS(now, band.targetP, rate) : null;
      add(
        'progress',
        'info',
        eta !== null && eta > 0
          ? `${ProgramNames[program]}: ${vessel} ${fmtRate(rate)}, at ${band.targetP} bar in about ${fmtDuration(eta)}.`
          : now >= band.targetP
            ? `${ProgramNames[program]}: ${vessel} is holding at ${now.toFixed(1)} bar.`
            : `${ProgramNames[program]}: ${vessel} ${fmtRate(rate)}.`
      );
    }
  }

  if (state === MissionState.Idle) {
    const open = Object.values(ValveID).filter((v) => isOpen(valveState(t, v)));
    const tankShut = [
      ValveID.Vent,
      ValveID.Abort,
      ValveID.Main,
      ValveID.N2OFill,
      ValveID.Pressurizing,
    ].every((v) => valveState(t, v) === ValveState.Closed);
    const tankRate = rateOf(history, (h) => h.tankBottom, 60);
    if (
      tankShut &&
      tank !== null &&
      tank > 5 &&
      tankRate !== null &&
      tankRate > RISE_BAR_S
    ) {
      add(
        'warming',
        'warn',
        `The N2O tank is closed and rising ${fmtRate(tankRate)}: it is warming up.`
      );
    }
    if (open.length) {
      add(
        'open',
        'info',
        `Open in Idle: ${open.map((v) => ValveNames[v]).join(', ')}.`
      );
    }
  }

  if (linkWord(s.link?.rssiDbm, s.link?.snrDb) === 'Weak') {
    add(
      'link',
      'warn',
      `The radio link is weak: ${s.link?.rssiDbm?.toFixed(0)} dBm. Commands may need repeating.`
    );
  }

  if (c.mode !== 'replay' && c.profile === 'pad' && c.manualUnlocked) {
    add(
      'manual',
      'warn',
      'Manual control is unlocked: a click on a valve in the diagram moves it.'
    );
  }

  if (c.mode === 'live' && !c.hasControl) {
    add(
      'control',
      'info',
      c.controlHeld
        ? 'Another page holds control. This one is watching.'
        : 'Watching only. Take control to command.'
    );
  }

  if (!out.length) {
    add('quiet', 'ok', 'Nothing needs your attention.');
  }
  // Stable: the worst first, and within a level the order the rules ran in.
  return out
    .map((insight, i) => ({ insight, i }))
    .sort((a, b) => RANK[a.insight.level] - RANK[b.insight.level] || a.i - b.i)
    .map((x) => x.insight);
}

/**
 * The page's insights, worked out once a second: a slope does not change
 * faster than that, and telemetry arrives twenty times as often.
 */
export function useInsights(): Insight[] {
  const [insights, setInsights] = useState<Insight[]>([]);

  useEffect(() => {
    let state: MissionState | null = null;
    let since = 0;
    const tick = () => {
      const m = useMissionControl.getState();
      const last = m.history[m.history.length - 1]?.t ?? 0;
      const now = m.telemetry.status.obc.state;
      if (now !== state || last < since) {
        state = now;
        since = last;
      }
      setInsights(
        insightsFor(m.telemetry, m.history, {
          mode: MODE,
          profile: useProfile.getState().profile,
          backend: m.isConnected,
          hasControl: m.hasControl,
          controlHeld: m.controlHeld,
          manualUnlocked: useDiagramLock.getState().unlocked,
          oxSafety: useOxSafety.getState().latched,
          bands: useFillProgress.getState().bands,
          stateForS: (last - since) / 1000,
        })
      );
    };
    tick();
    const id = window.setInterval(tick, 1000);
    return () => window.clearInterval(id);
  }, []);

  return insights;
}
