import { MissionState, stateName } from '@/utils/models/missionstate';
import { OX_SAFETY_TRIGGER_BAR } from '@/utils/oxSafety';

import { inState, tank } from './ctx';
import type { Ctx } from './types';

export type Mistake = {
  t: number; // sim s
  rule: string;
  text: string;
  points: number;
};

/**
 * What a practice run is marked against. One table, so the propulsion team
 * can argue with the numbers in one place. Each rule looks at every tick and
 * may report once (or once per occurrence, for the ones that can recur).
 */
export const LIMITS = {
  /** bar: the tank should never reach this: ox safety vents at 52. */
  tankMax: 53,
  /** bar: the COPV's rating. The firmware fills it to 200 (SUB_FILL_COPV). */
  copvMax: 300,
  /** kg: fired with less than this, the motor runs short. */
  minOxAtFire: 5,
  /** bar: fired below this, the injector is underfed. */
  minTankAtFire: 38,
  /** sim s to react to an injected fault with STOP, ABORT or a valve. */
  faultReactS: 60,
  /** sim s after burnout to get the tank under 2 bar on a static fire. */
  safeAfterS: 180,
  /** sim s the fill may stay open after the vent blows white. */
  afterWhiteS: 30,
  /** bar in a fill line when its connector lets go. */
  lineAtDisconnect: 5,
};

type Rule = {
  id: string;
  points: number;
  repeat?: boolean;
  check: (c: Ctx, g: GraderState) => string | null;
};

export type GraderState = {
  fired: boolean;
  firedAt: number | null;
  burnoutAt: number | null;
  faultAt: number | null;
  reacted: boolean;
  logSeen: number;
  connectedBefore: { n2: boolean; n2o: boolean };
  reported: Set<string>;
  mistakes: Mistake[];
  nacks: number;
  /** A command cortex ACKed, and the state it should have moved to. */
  expecting: { state: number; name: string; at: number } | null;
  /** When the vent started blowing white with the fill still open. */
  whiteSince: number | null;
};

export const newGrader = (): GraderState => ({
  fired: false,
  firedAt: null,
  burnoutAt: null,
  faultAt: null,
  reacted: false,
  logSeen: 0,
  connectedBefore: { n2: true, n2o: true },
  reported: new Set(),
  mistakes: [],
  nacks: 0,
  expecting: null,
  whiteSince: null,
});

// What an ACKed command should move cortex to, by its log line. Cortex ACKs a
// program it will not run (state_machine.cpp next_state): Fill N2 does not go
// straight to Fill N2O, and nothing but Post Pressurize goes to Armed.
const EXPECT: { re: RegExp; state: number; name: string }[] = [
  {
    re: /\[RCV\]: Fill N2 \[.*Ack/,
    state: MissionState.FillN2,
    name: 'Fill N2',
  },
  {
    re: /\[RCV\]: Pre Pressurize \[.*Ack/,
    state: MissionState.PrePressurize,
    name: 'Pre Pressurize',
  },
  {
    re: /\[RCV\]: Fill N2O \[.*Ack/,
    state: MissionState.FillN2O,
    name: 'Fill N2O',
  },
  {
    re: /\[RCV\]: Post Pressurize \[.*Ack/,
    state: MissionState.PostPressurize,
    name: 'Post Pressurize',
  },
  { re: /\[RCV\]: Arm Ack/, state: MissionState.Armed, name: 'ARM' },
];

const RULES: Rule[] = [
  {
    // The white plume is liquid going overboard: the fill is done.
    id: 'overfill',
    points: 5,
    check: (c, g) => {
      const white = c.sim.truth.ventPlume === 'white';
      const filling = c.t.status.hydraFs.n2o.fillValve === 1; // Opened
      if (!white || !filling) {
        g.whiteSince = null;
        return null;
      }
      g.whiteSince ??= c.sim.timeS;
      return c.sim.timeS - g.whiteSince > LIMITS.afterWhiteS
        ? `The fill stayed open ${LIMITS.afterWhiteS} s after the vent blew white: liquid N2O went overboard.`
        : null;
    },
  },
  {
    id: 'overpressure',
    points: 15,
    check: (c) =>
      tank(c) > LIMITS.tankMax
        ? `The tank reached ${tank(c).toFixed(1)} bar (limit ${LIMITS.tankMax}).`
        : null,
  },
  {
    id: 'ox-safety',
    points: 20,
    check: (c) =>
      tank(c) >= OX_SAFETY_TRIGGER_BAR
        ? `Ox safety had to vent the tank: it passed ${OX_SAFETY_TRIGGER_BAR} bar.`
        : null,
  },
  {
    id: 'copv',
    points: 10,
    // The truth, not the transducer: that reads to 250 bar, under the rating.
    check: (c) =>
      c.sim.truth.copvBar > LIMITS.copvMax
        ? `The N2 tank reached ${c.sim.truth.copvBar.toFixed(0)} bar, over its ${LIMITS.copvMax} bar rating.`
        : null,
  },
  {
    id: 'disconnect-pressurised',
    points: 10,
    repeat: true,
    check: (c, g) => {
      const tr = c.sim.truth;
      let msg: string | null = null;
      if (
        g.connectedBefore.n2o &&
        !tr.n2oConnected &&
        tr.n2oLineBar > LIMITS.lineAtDisconnect
      ) {
        msg = `The N2O connector let go with ${tr.n2oLineBar.toFixed(0)} bar in the line: purge it first.`;
      }
      if (
        g.connectedBefore.n2 &&
        !tr.n2Connected &&
        tr.n2LineBar > LIMITS.lineAtDisconnect
      ) {
        msg = `The N2 connector let go with ${tr.n2LineBar.toFixed(0)} bar in the line: purge it first.`;
      }
      g.connectedBefore = { n2: tr.n2Connected, n2o: tr.n2oConnected };
      return msg;
    },
  },
  {
    id: 'umbilical',
    points: 25,
    check: (c) =>
      c.sim.truth.liftedOff &&
      (c.sim.truth.n2Connected || c.sim.truth.n2oConnected)
        ? 'The rocket left with a quick connector still on.'
        : null,
  },
  {
    id: 'low-ox',
    points: 10,
    check: (c, g) =>
      g.fired &&
      g.firedAt === c.sim.timeS &&
      c.sim.truth.oxKg < LIMITS.minOxAtFire
        ? `Fired with ${c.sim.truth.oxKg.toFixed(1)} kg of N2O (want ${LIMITS.minOxAtFire}+).`
        : null,
  },
  {
    id: 'low-tank',
    points: 8,
    check: (c, g) =>
      g.fired && g.firedAt === c.sim.timeS && tank(c) < LIMITS.minTankAtFire
        ? `Fired at ${tank(c).toFixed(1)} bar: post-pressurise first (want ${LIMITS.minTankAtFire}+).`
        : null,
  },
  {
    id: 'fault-reaction',
    points: 15,
    check: (c, g) =>
      g.faultAt !== null &&
      !g.reacted &&
      c.sim.timeS - g.faultAt > LIMITS.faultReactS
        ? `No reaction ${LIMITS.faultReactS} s after the fault: stop, abort, or take the valve.`
        : null,
  },
  {
    id: 'unsafe-stand',
    points: 10,
    check: (c, g) =>
      c.sim.scenario === 'test' &&
      g.burnoutAt !== null &&
      c.sim.timeS - g.burnoutAt > LIMITS.safeAfterS &&
      tank(c) >= 2
        ? `The stand was still at ${tank(c).toFixed(1)} bar ${LIMITS.safeAfterS} s after burnout.`
        : null,
  },
];

/** Looks at one tick, and records what went wrong in it. */
export function grade(c: Ctx, g: GraderState) {
  const now = c.sim.timeS;

  // Commands since the last tick: refusals, and reactions to a fault.
  for (const line of c.log.slice(g.logSeen)) {
    if (
      /NACK|refused|\[ERR\]/i.test(line) &&
      !/No answer to Status/i.test(line)
    ) {
      g.nacks++;
      g.mistakes.push({
        t: now,
        rule: 'refused',
        text: `Refused: ${line.replace(/^\[\w+\]:\s*/, '')}`,
        points: 3,
      });
    }
    if (g.faultAt !== null && /Abort|Stop|valve ->/i.test(line))
      g.reacted = true;
    const want = EXPECT.find((x) => x.re.test(line));
    if (want) g.expecting = { state: want.state, name: want.name, at: now };
  }
  g.logSeen = c.log.length;

  // Acknowledged is not obeyed: three seconds on, is cortex where it was sent?
  if (g.expecting && now - g.expecting.at > 3) {
    const e = g.expecting;
    g.expecting = null;
    if (c.t.status.obc.state !== e.state) {
      g.mistakes.push({
        t: now,
        rule: 'ignored',
        text: `${e.name} was acknowledged but cortex stayed in ${stateName(c.t.status.obc.state)}: it moves Fill N2 → Pre Pressurize → Fill N2O → Post Pressurize → Armed one step at a time, or from Idle to any of them.`,
        points: 5,
      });
    }
  }

  for (const e of c.sim.events ?? []) {
    if (e.kind === 'fault' && e.text.includes('injected') && g.faultAt === null)
      g.faultAt = e.t;
    if (e.kind === 'fire' && e.text.includes('lit') && !g.fired) {
      g.fired = true;
      g.firedAt = now;
    }
    if (e.kind === 'burnout' && g.burnoutAt === null) g.burnoutAt = e.t;
  }

  for (const r of RULES) {
    if (!r.repeat && g.reported.has(r.id)) continue;
    const msg = r.check(c, g);
    if (msg) {
      g.reported.add(r.id);
      g.mistakes.push({ t: now, rule: r.id, text: msg, points: r.points });
    }
  }
}

export type Report = {
  scenario: 'test' | 'launch';
  difficulty: string;
  score: number;
  grade: string;
  outcome: string;
  durationS: number;
  mistakes: Mistake[];
  phases: { state: number; s: number }[];
  recording: string;
  at: number;
};

/** Whether the run has come to an end, and how. */
export function outcome(c: Ctx, g: GraderState): string | null {
  if (inState(c, MissionState.Abort) && c.stepS > 5) return 'Aborted';
  if (c.sim.scenario === 'launch' && c.sim.truth.landed) return 'Recovered';
  if (
    c.sim.scenario === 'test' &&
    g.burnoutAt !== null &&
    inState(c, MissionState.Idle) &&
    tank(c) < 2
  ) {
    return 'Fired and made safe';
  }
  return null;
}

/** What the way a run ended costs, as mistakes the debrief can list. */
export function endPenalties(g: GraderState, result: string, t = 0): Mistake[] {
  if (result === 'Aborted' && g.faultAt === null)
    return [
      {
        t,
        rule: 'needless-abort',
        text: 'Aborted with nothing wrong.',
        points: 30,
      },
    ];
  if (result === 'Ended early')
    return [
      {
        t,
        rule: 'ended-early',
        text: 'Ended before the mission was done.',
        points: 40,
      },
    ];
  return [];
}

/** The mark: 100 less every penalty, and nothing for a mission not flown. */
export function score(
  g: GraderState,
  result: string
): { score: number; grade: string } {
  const all = [...g.mistakes, ...endPenalties(g, result)];
  let s = 100 - all.reduce((a, m) => a + m.points, 0);
  s = Math.max(0, Math.min(100, s));
  const grade =
    s >= 90 ? 'A' : s >= 75 ? 'B' : s >= 60 ? 'C' : s >= 40 ? 'D' : 'F';
  return { score: s, grade };
}
