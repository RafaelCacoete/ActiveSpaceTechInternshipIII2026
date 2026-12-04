import { describe, expect, it } from 'vitest';

import { grade, newGrader, outcome, score } from '@/training/grader';
import { LESSONS } from '@/training/lessons';
import type { Ctx } from '@/training/types';
import { MissionState } from '@/utils/models/missionstate';
import type { SimStatus } from '@/utils/models/sim';
import { emptyTelemetry } from '@/utils/store';

const truth: SimStatus['truth'] = {
  oxKg: 0,
  liquidLevel: 0,
  tankBar: 0,
  tankC: 20,
  copvBar: 0,
  bottleKg: 20,
  n2LineBar: 0,
  n2oLineBar: 0,
  n2Connected: true,
  n2oConnected: true,
  thrustN: 0,
  burning: false,
  ignited: false,
  altitudeM: 0,
  velocityMs: 0,
  liftedOff: false,
  landed: false,
  valveOpen: [],
  ventPlume: 'none',
  copvC: 20,
  chamberBar: 0,
  mainLineBar: 0,
  oxFlowKgS: 0,
  of: 0,
  fuelKg: 2.18,
  reliefOpen: false,
  burstDisk: false,
  offRailMs: 0,
  burstAtBar: 59.5,
  regulatorOk: true,
};

function ctx(edit: (c: Ctx) => void = () => {}): Ctx {
  const t = emptyTelemetry();
  const c: Ctx = {
    t,
    sim: {
      scenario: 'test',
      timeS: 10,
      speed: 1,
      paused: false,
      sparkyKey: false,
      faults: {
        StuckValve: [],
        LeakyValve: [],
        SensorDead: [],
        SensorOffset: [],
        ThermoDead: [],
        TankLeakCdA: 0,
        HydraOffline: [],
        LinkLoss: false,
        EmatchDud: false,
        RegulatorWeak: false,
        QDStuck: false,
      },
      firmware: 'x',
      truth: { ...truth },
      events: [],
      recording: 'sim_x.arxlog',
    },
    path: '/fill',
    diagramOpen: false,
    log: [],
    stepS: 0,
    lessonS: 0,
  };
  edit(c);
  return c;
}

describe('the curriculum', () => {
  it('nine chapters in order, every step either checked or manual', () => {
    expect(LESSONS.map((l) => l.chapter)).toEqual([1, 2, 3, 4, 5, 6, 7, 8, 9]);
    for (const l of LESSONS) {
      expect(new Set(l.steps.map((s) => s.id)).size).toBe(l.steps.length);
      for (const s of l.steps)
        expect(Boolean(s.manual) || typeof s.done === 'function').toBe(true);
    }
  });

  it('names only pages the console has', () => {
    const pages = ['/preflight', '/fill', '/arm', '/flight', '/recovery'];
    for (const l of LESSONS)
      for (const s of l.steps) if (s.page) expect(pages).toContain(s.page);
  });

  it('waits for the diagram to be unlocked before a valve by hand', () => {
    const unlock = LESSONS.find((l) => l.id === 'valves')?.steps[0];
    expect(unlock?.done?.(ctx())).toBe(false);
    expect(
      unlock?.done?.(
        ctx((c) => {
          c.diagramOpen = true;
        })
      )
    ).toBe(true);
  });

  it('ends on a static fire before the launch', () => {
    expect(LESSONS.find((l) => l.id === 'static-fire')?.chapter).toBeLessThan(
      LESSONS.find((l) => l.id === 'launch')?.chapter ?? 0
    );
  });

  it('a step is done when the pad says so', () => {
    const fill = LESSONS.find((l) => l.id === 'fill-n2');
    const watch = fill?.steps.find((s) => s.id === 'watch');
    const filling = ctx((c) => {
      c.t.status.obc.state = MissionState.FillN2;
      c.t.status.obc.substate = 3; // SUB_FILL_COPV
      c.t.status.hydraUf.copvPressure = 90;
    });
    expect(watch?.done?.(filling)).toBe(false);
    filling.t.status.obc.substate = 1; // SUB_IDLE
    filling.t.status.hydraUf.copvPressure = 150;
    expect(watch?.done?.(filling)).toBe(true);
  });
});

describe('the grader', () => {
  it('marks an overpressure once', () => {
    const g = newGrader();
    const c = ctx((x) => {
      x.t.status.hydraLf.tankBottomPressure = 53.5;
    });
    grade(c, g);
    grade(c, g);
    // Past the limit (53) it is also past ox safety's trigger (52).
    expect(g.mistakes.map((m) => m.rule)).toEqual([
      'overpressure',
      'ox-safety',
    ]);
  });

  it('catches a program cortex acknowledged and did not run', () => {
    const g = newGrader();
    const c = ctx((x) => {
      x.t.status.obc.state = MissionState.FillN2;
      x.log = ['[RCV]: Fill N2O [P 32.00->28.00 bar, T -5.0->0.0 C] Ack'];
    });
    grade(c, g);
    c.sim.timeS += 4;
    grade(c, g);
    expect(g.mistakes[0]?.rule).toBe('ignored');
    expect(g.mistakes[0]?.text).toContain('stayed in Fill N2');
  });

  it('keeping the fill open long after the vent blows white costs marks', () => {
    const g = newGrader();
    const c = ctx((x) => {
      x.sim.truth.ventPlume = 'white';
      x.t.status.hydraFs.n2o.fillValve = 1; // Opened
    });
    grade(c, g);
    c.sim.timeS += 20;
    grade(c, g);
    expect(g.mistakes).toHaveLength(0);
    c.sim.timeS += 15;
    grade(c, g);
    expect(g.mistakes.map((m) => m.rule)).toEqual(['overfill']);
  });

  it('a refused command costs three marks', () => {
    const g = newGrader();
    grade(
      ctx((x) => {
        x.log = ['[ERR]: Cortex refused Fire -- it only fires from Armed'];
      }),
      g
    );
    expect(g.mistakes).toHaveLength(1);
    expect(g.mistakes[0].points).toBe(3);
  });

  it('a static fire ends when the stand is safe; the mark is 100 less the penalties', () => {
    const g = newGrader();
    const c = ctx((x) => {
      x.sim.events = [{ t: 5, kind: 'burnout', text: 'Burnout' }];
      x.t.status.obc.state = MissionState.Idle;
      x.t.status.hydraLf.tankBottomPressure = 1.2;
    });
    grade(c, g);
    expect(outcome(c, g)).toBe('Fired and made safe');
    expect(score(g, 'Fired and made safe')).toEqual({ score: 100, grade: 'A' });
    expect(score(newGrader(), 'Ended early').score).toBe(60);
  });
});
