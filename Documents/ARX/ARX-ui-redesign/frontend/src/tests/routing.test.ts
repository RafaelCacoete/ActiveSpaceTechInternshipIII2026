import { describe, expect, it } from 'vitest';

import {
  BoardID,
  type Route,
  type Routing,
  SIGNAL_NAMES,
} from '@/utils/models/routing';
import {
  assign,
  changeCount,
  hydraIdOfRole,
  occupant,
  sameRouting,
  setHydraRole,
  unrouted,
} from '@/utils/routing';

const { HydraUF: UF, HydraLF: LF, HydraN2: N2, HydraN2O: N2O } = BoardID;
const on = (board: number, channel: number): Route => ({ board, channel });

// cortex's DEFAULT_ROUTES / DEFAULT_SENSORS / DEFAULT_LIFTS as of 2026-10-01
// (PRESSURE_COPV on HYDRA_LF input 1).
const defaults = (): Routing => ({
  valves: [
    on(UF, 3),
    on(UF, 0),
    on(LF, 1),
    on(LF, 0),
    on(N2O, 0),
    on(N2O, 1),
    on(N2, 0),
    on(N2, 1),
    on(N2O, 2),
    on(N2, 3),
  ],
  pressures: [
    on(UF, 0),
    on(UF, 1),
    on(UF, 2),
    on(N2, 0),
    on(N2O, 0),
    on(N2O, 1),
    on(LF, 0),
    on(LF, 1), // PRESSURE_MAIN, the main valve -> injector cross (2026-12-01)
  ],
  temperatures: [
    on(UF, 0),
    on(UF, 1),
    on(UF, 2),
    on(LF, 0),
    on(LF, 1),
    on(LF, 2),
    on(N2, 0),
    on(N2O, 0),
    { board: null, channel: 0 }, // TEMP_INJECTOR: unrouted by default (2026-10-02)
    { board: null, channel: 0 }, // TEMP_MAIN: unrouted by default (2026-12-01)
  ],
  weights: [
    on(BoardID.LiftTank, 0),
    on(BoardID.LiftBottle, 0),
    on(BoardID.LiftThrust, 0),
    on(BoardID.LiftThrust, 1),
    on(BoardID.LiftThrust, 2),
  ],
  hydraRoles: [UF, LF, N2, N2O],
});

describe('routing, seen by board', () => {
  it('finds what is plugged into a channel', () => {
    expect(occupant(defaults(), 'valves', UF, 0)).toBe(1); // Vent
    expect(occupant(defaults(), 'valves', UF, 4)).toBeNull(); // Servo 2 free
  });

  // A pressure and a temperature are different inputs on a hydra, so the
  // same channel number holds one of each.
  it('keeps pressures and temperatures apart', () => {
    expect(occupant(defaults(), 'pressures', UF, 0)).toBe(0);
    expect(occupant(defaults(), 'temperatures', UF, 0)).toBe(0);
  });
});

describe('assigning a channel', () => {
  it('moves a signal rather than copying it', () => {
    // Vent from UF valve 1 to UF servo 2.
    const r = assign(defaults(), 'valves', UF, 4, 1);

    expect(occupant(r, 'valves', UF, 4)).toBe(1);
    expect(occupant(r, 'valves', UF, 0)).toBeNull();
  });

  it('unplugs whatever the channel held', () => {
    // Main onto UF valve 1, where Vent was.
    const r = assign(defaults(), 'valves', UF, 0, 3);

    expect(occupant(r, 'valves', UF, 0)).toBe(3);
    expect(r.valves[1].board).toBeNull();
    expect(occupant(r, 'valves', LF, 0)).toBeNull(); // Main left LF
  });

  it('can empty a channel', () => {
    const r = assign(defaults(), 'weights', BoardID.LiftTank, 0, null);

    expect(r.weights[0].board).toBeNull();
    expect(unrouted(r)).toEqual([
      { kind: 'temperatures', signal: 8 }, // the injector, by default
      { kind: 'temperatures', signal: 9 }, // T-Main, by default
      { kind: 'weights', signal: 0 },
    ]);
  });

  it('never builds a duplicate', () => {
    let r = defaults();
    r = assign(r, 'valves', N2, 2, 0);
    r = assign(r, 'valves', N2, 2, 9);
    r = assign(r, 'valves', N2, 2, 4);

    const taken = r.valves
      .filter((s) => s.board !== null)
      .map((s) => `${s.board}:${s.channel}`);
    expect(new Set(taken).size).toBe(taken.length);
  });

  it('leaves the table it was given alone', () => {
    const before = defaults();
    assign(before, 'valves', UF, 0, 3);

    expect(sameRouting(before, defaults())).toBe(true);
  });
});

describe('comparing tables', () => {
  it('counts each signal that moved', () => {
    const r = assign(defaults(), 'valves', UF, 0, 3); // Main moves, Vent drops

    expect(changeCount(r, defaults())).toBe(2);
    expect(sameRouting(r, defaults())).toBe(false);
  });

  it('ignores the channel of an unrouted signal', () => {
    const a = defaults();
    const b = defaults();
    a.valves[9] = { board: null, channel: 0 };
    b.valves[9] = { board: null, channel: 3 };

    expect(sameRouting(a, b)).toBe(true);
  });
});

// The names are indexed by pressure_id_t, so they must match the firmware's
// order one for one: PRESSURE_N2O_QD became PRESSURE_N2O (the N2O supply) and
// PRESSURE_COPV was appended, both 2026-10-01.
describe('pressure names', () => {
  it('names every pressure the firmware routes', () => {
    expect(SIGNAL_NAMES.pressures).toHaveLength(defaults().pressures.length);
  });

  it('puts the COPV last and the N2O supply before it', () => {
    expect(SIGNAL_NAMES.pressures[5]).toBe('N2O Supply');
    expect(SIGNAL_NAMES.pressures[6]).toBe('COPV');
  });

  it('finds the COPV on its default input', () => {
    expect(occupant(defaults(), 'pressures', LF, 0)).toBe(6);
  });

  // pressure_id_t order: PRESSURE_MAIN was appended 2026-12-01.
  it('puts Pressure Main last, on the lower feed beside the COPV', () => {
    expect(SIGNAL_NAMES.pressures[7]).toBe('Pressure Main');
    expect(occupant(defaults(), 'pressures', LF, 1)).toBe(7);
  });
});

describe('the injector thermocouple', () => {
  // temperature_id_t order: TEMP_INJECTOR was appended 2026-10-02.
  it('is the ninth temperature', () => {
    expect(SIGNAL_NAMES.temperatures[8]).toBe('Injector');
  });
});

describe('T-Main', () => {
  // temperature_id_t order: TEMP_MAIN was appended 2026-12-01.
  it('is the tenth and last temperature', () => {
    expect(SIGNAL_NAMES.temperatures).toHaveLength(10);
    expect(SIGNAL_NAMES.temperatures[9]).toBe('T-Main');
  });
});

describe('hydra roles', () => {
  it('gives a hydra the role, and the old holder the role it gave up', () => {
    // Index is the fixed ID less one: Hydra 1 becomes N2, so Hydra 3 becomes UF.
    expect(setHydraRole(defaults(), 0, N2).hydraRoles).toEqual([
      N2,
      LF,
      UF,
      N2O,
    ]);
  });

  it('changes nothing when a hydra is given the role it has', () => {
    expect(setHydraRole(defaults(), 1, LF).hydraRoles).toEqual([
      UF,
      LF,
      N2,
      N2O,
    ]);
  });

  it('leaves the signals on their roles and the original table alone', () => {
    const before = defaults();
    const after = setHydraRole(before, 0, N2);
    expect(after.valves).toEqual(before.valves);
    expect(before.hydraRoles).toEqual([UF, LF, N2, N2O]);
  });

  it('says which ID plays a role', () => {
    const r = setHydraRole(defaults(), 0, N2);
    expect(hydraIdOfRole(r, N2)).toBe(1);
    expect(hydraIdOfRole(r, UF)).toBe(3);
    expect(hydraIdOfRole(r, N2O)).toBe(4);
  });

  it('counts a swap as a change to two hydras', () => {
    const base = defaults();
    const draft = setHydraRole(base, 0, N2);
    expect(sameRouting(draft, base)).toBe(false);
    expect(changeCount(draft, base)).toBe(2);
  });
});
