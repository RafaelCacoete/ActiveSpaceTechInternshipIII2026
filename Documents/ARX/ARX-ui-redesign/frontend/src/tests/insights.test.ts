import { describe, expect, it } from 'vitest';

import { type Sample, sampleFrom } from '@/utils/history';
import {
  etaS,
  fmtDuration,
  fmtRate,
  type InsightContext,
  insightsFor,
  linkWord,
  rateOf,
  stageOfState,
} from '@/utils/insights';
import { MissionState } from '@/utils/models/missionstate';
import { Program } from '@/utils/models/program';
import { ValveState } from '@/utils/models/valve';
import { emptyTelemetry } from '@/utils/store';

const band = { triggerP: 0, targetP: 150, triggerT: 0, targetT: 0 };
const ctx: InsightContext = {
  mode: 'live',
  profile: 'pad',
  backend: true,
  hasControl: true,
  controlHeld: false,
  manualUnlocked: false,
  oxSafety: false,
  bands: {
    [Program.FillN2]: band,
    [Program.PrePressurize]: { ...band, triggerP: 7, targetP: 5 },
    [Program.FillN2O]: { ...band, triggerP: 38, targetP: 35 },
    [Program.PostPressurize]: { ...band, triggerP: 52, targetP: 50 },
  },
  stateForS: 60,
};

/** Cortex answering on a port, every valve closed. */
function answering() {
  const t = emptyTelemetry();
  t.statusSeq = 1;
  t.currentPort = { port: '/dev/ttyACM0', state: true };
  t.recording = true;
  const s = t.status;
  for (const v of ['ventValve', 'pressurizingValve'] as const) {
    s.hydraUf[v] = ValveState.Closed;
  }
  s.hydraLf.mainValve = ValveState.Closed;
  s.hydraLf.abortValve = ValveState.Closed;
  for (const line of [s.hydraFs.n2, s.hydraFs.n2o]) {
    line.fillValve = ValveState.Closed;
    line.purgeValve = ValveState.Closed;
  }
  s.hydraFs.quickDc.n2Valve = ValveState.Closed;
  s.hydraFs.quickDc.n2oValve = ValveState.Closed;
  return t;
}

/** A minute of history at 2 Hz, one channel a line. */
function ramp(key: 'copv' | 'tankBottom', from: number, perS: number) {
  const base = sampleFrom(0, emptyTelemetry());
  const out: Sample[] = [];
  for (let i = 0; i <= 120; i++) {
    out.push({ ...base, t: i * 500, [key]: from + (perS * i) / 2 });
  }
  return out;
}

const ids = (
  t = answering(),
  h: Sample[] = [],
  c: Partial<InsightContext> = {}
) => insightsFor(t, h, { ...ctx, ...c }).map((i) => i.id);

describe('rateOf', () => {
  it('fits the slope of a line', () => {
    expect(rateOf(ramp('copv', 10, 0.5), (h) => h.copv)).toBeCloseTo(0.5, 6);
  });

  it('says nothing with too little history', () => {
    expect(rateOf(ramp('copv', 10, 1).slice(0, 4), (h) => h.copv)).toBeNull();
    expect(rateOf([], (h) => h.copv)).toBeNull();
  });

  it('skips missing readings', () => {
    const h = ramp('copv', 10, 1).map((s, i) =>
      i % 3 ? s : { ...s, copv: null }
    );
    expect(rateOf(h, (s) => s.copv)).toBeCloseTo(1, 6);
  });
});

describe('etaS', () => {
  it('is the time to the target at this rate', () => {
    expect(etaS(100, 150, 0.5)).toBe(100);
  });

  it('gives no time when moving away or too slowly', () => {
    expect(etaS(100, 150, -1)).toBeNull();
    expect(etaS(100, 150, 0)).toBeNull();
    expect(etaS(100, 150, 0.001)).toBeNull();
    expect(etaS(null, 150, 1)).toBeNull();
  });
});

describe('words', () => {
  it('formats durations and rates', () => {
    expect(fmtDuration(42)).toBe('42 s');
    expect(fmtDuration(80)).toBe('1 min 20 s');
    expect(fmtDuration(118)).toBe('2 min');
    expect(fmtRate(0.5)).toBe('+30 bar/min');
    expect(fmtRate(-0.01)).toBe('−0.6 bar/min');
    expect(fmtRate(0)).toBe('0.0 bar/min');
  });

  it('puts each state on its page of the journey', () => {
    expect(stageOfState(MissionState.Idle)).toBeNull();
    expect(stageOfState(MissionState.FillN2O)).toBe('/fill');
    expect(stageOfState(MissionState.Armed)).toBe('/arm');
    expect(stageOfState(MissionState.Coast)).toBe('/flight');
    expect(stageOfState(MissionState.Recovery)).toBe('/recovery');
  });

  it('names the link', () => {
    expect(linkWord(null, null)).toBeNull();
    expect(linkWord(-60, 10)).toBe('Strong');
    expect(linkWord(-100, 5)).toBe('Good');
    expect(linkWord(-115, 5)).toBe('Weak');
    expect(linkWord(-80, -10)).toBe('Weak');
  });
});

describe('insightsFor', () => {
  it('says only what is missing until cortex answers', () => {
    expect(ids(answering(), [], { backend: false })).toEqual(['backend']);
    expect(ids(emptyTelemetry())).toEqual(['port']);
    const t = emptyTelemetry();
    t.currentPort = { port: 'x', state: true };
    expect(ids(t)).toEqual(['cortex']);
  });

  it('is quiet when nothing is wrong', () => {
    expect(ids()).toEqual(['quiet']);
  });

  it('tells a watcher how to command', () => {
    const got = insightsFor(answering(), [], { ...ctx, hasControl: false });
    expect(got[0]).toMatchObject({ id: 'control', level: 'info' });
    // A simulator has no lock.
    expect(ids(answering(), [], { hasControl: false, mode: 'sim' })).toEqual([
      'quiet',
    ]);
  });

  it('puts the worst first', () => {
    const t = answering();
    t.status.obc.state = MissionState.Armed;
    t.recording = false;
    const got = insightsFor(t, [], { ...ctx, hasControl: false });
    expect(got.map((i) => i.level)).toEqual(['crit', 'info']);
    expect(got[0].id).toBe('recording');
  });

  it('gives a running fill its rate and time left', () => {
    const t = answering();
    t.status.obc.state = MissionState.FillN2;
    t.status.hydraUf.copvPressure = 70;
    const got = insightsFor(t, ramp('copv', 10, 1), ctx);
    expect(got[0].id).toBe('progress');
    expect(got[0].text).toContain('+60 bar/min');
    expect(got[0].text).toContain('1 min 20 s');
  });

  it('asks about the bottle when Fill N2 gets nowhere', () => {
    const t = answering();
    t.status.obc.state = MissionState.FillN2;
    t.status.hydraUf.copvPressure = 10;
    expect(ids(t, ramp('copv', 10, 0))).toEqual(['stall']);
    // Not in its first seconds, while the valve is still opening.
    expect(ids(t, ramp('copv', 10, 0), { stateForS: 5 })).toEqual(['progress']);
  });

  it('warns not to stop Post Pressurize before the N2 tank equals the line', () => {
    const t = answering();
    t.status.obc.state = MissionState.PostPressurize;
    t.status.hydraLf.tankBottomPressure = 50;
    t.status.hydraUf.copvPressure = 170;
    t.status.hydraFs.n2.pressure = 190;
    expect(ids(t)).toContain('equalize');
    t.status.hydraUf.copvPressure = 188;
    expect(ids(t)).not.toContain('equalize');
  });

  it('names a closed tank that is warming', () => {
    const t = answering();
    t.status.hydraLf.tankBottomPressure = 40;
    expect(ids(t, ramp('tankBottom', 39, 0.02))).toEqual(['warming']);
    // With the vent open a change is the vent's doing.
    t.status.hydraUf.ventValve = ValveState.Opened;
    expect(ids(t, ramp('tankBottom', 39, 0.02))).toEqual(['open']);
  });

  it('names a board that went quiet, not its valves one by one', () => {
    const t = answering();
    t.status.boards = [
      { board: 'Hydra LF', ageS: 3, saturated: false, live: false },
    ];
    t.status.hydraLf.mainValve = ValveState.Unknown;
    const got = insightsFor(t, [], ctx);
    expect(got.map((i) => i.id)).toEqual(['boards']);
    expect(got[0].level).toBe('crit');
  });

  it('warns that Pad has its valves unlocked', () => {
    expect(ids(answering(), [], { manualUnlocked: true })).toEqual(['manual']);
    expect(
      ids(answering(), [], { manualUnlocked: true, profile: 'bench' })
    ).toEqual(['quiet']);
  });
});
