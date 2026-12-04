import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import {
  STATE_WATCH_MS,
  useCommandOutcome,
  watchCommand,
} from '@/utils/commandWatch';
import {
  bandAlert,
  inBand,
  nextIndex,
  purgeFinished,
  withDone,
} from '@/utils/fillProgress';
import { staleSeconds } from '@/utils/freshness';
import { MissionState } from '@/utils/models/missionstate';
import { Program } from '@/utils/models/program';
import { nextOxSafety } from '@/utils/oxSafety';
import { preflightChecks } from '@/utils/preflight';
import { shouldAutoRecord } from '@/utils/profile';
import { emptyTelemetry, useMissionControl } from '@/utils/store';

const band = { triggerP: 38, targetP: 35, triggerT: 2, targetT: 7 };

const n2Band = { triggerP: 0, targetP: 150, triggerT: 0, targetT: 0 };
const bands = {
  [Program.FillN2]: n2Band,
  [Program.PrePressurize]: { ...band, triggerP: 7, targetP: 5 },
  [Program.FillN2O]: band,
  [Program.PostPressurize]: { ...band, triggerP: 52, targetP: 50 },
};

describe('the sequence', () => {
  it('counts a program only once it reached its band', () => {
    const at = (bar: number) => () => bar;
    expect(withDone([], MissionState.PrePressurize, bands, at(3))).toEqual([]);
    expect(withDone([], MissionState.PrePressurize, bands, at(6))).toEqual([
      Program.PrePressurize,
    ]);
  });

  it('stays on a program stopped short of its band', () => {
    const done = withDone([], MissionState.PrePressurize, bands, () => 3);
    expect(nextIndex(done)).toBe(0);
  });

  it('ignores a state that is no program, and does not repeat one', () => {
    const done = [Program.FillN2];
    expect(withDone(done, MissionState.Idle, bands, () => 200)).toBe(done);
    expect(withDone(done, MissionState.FillN2, bands, () => 200)).toBe(done);
  });

  it('moves on past the furthest program done', () => {
    expect(nextIndex([])).toBe(0);
    expect(nextIndex([Program.FillN2])).toBe(1);
    expect(nextIndex([Program.FillN2O])).toBe(3);
    // The lines are purged before the QDs let go.
    expect(nextIndex([Program.PostPressurize])).toBe(4);
    expect(nextIndex([Program.PostPressurize, 'purge'])).toBe(5);
  });
});

describe('purgeFinished', () => {
  it('needs the purges to have run, all closed and the N2 line under 1 bar', () => {
    expect(purgeFinished(true, true, 0.4)).toBe(true);
    expect(purgeFinished(false, true, 0.4)).toBe(false);
    expect(purgeFinished(true, false, 0.4)).toBe(false);
    expect(purgeFinished(true, true, 1.2)).toBe(false);
    expect(purgeFinished(true, true, null)).toBe(false);
  });
});

describe('inBand', () => {
  it('holds Fill N2 to reaching its target', () => {
    expect(inBand(Program.FillN2, n2Band, 149)).toBe(false);
    expect(inBand(Program.FillN2, n2Band, 151)).toBe(true);
  });

  it('wants the others between target and trigger', () => {
    expect(inBand(Program.FillN2O, band, 34)).toBe(false);
    expect(inBand(Program.FillN2O, band, 36)).toBe(true);
    expect(inBand(Program.FillN2O, band, 43)).toBe(false);
  });

  it('never counts a missing reading', () => {
    expect(inBand(Program.FillN2, n2Band, null)).toBe(false);
  });
});

describe('bandAlert', () => {
  it('flags a pressure above the trigger, by how much', () => {
    expect(bandAlert(Program.FillN2O, band, 43.1, false)).toBe(
      'Above trigger by 5.1 bar'
    );
  });

  it('accepts being above the trigger while the vent is open', () => {
    expect(bandAlert(Program.FillN2O, band, 43.1, true)).toBeNull();
  });

  it('says nothing in the band, under it, or with no reading', () => {
    expect(bandAlert(Program.FillN2O, band, 36, false)).toBeNull();
    expect(bandAlert(Program.FillN2O, band, 1, false)).toBeNull();
    expect(bandAlert(Program.FillN2O, band, null, false)).toBeNull();
  });

  it('holds Fill N2 to its target, the only number it has', () => {
    const n2 = { triggerP: 0, targetP: 150, triggerT: 0, targetT: 0 };
    expect(bandAlert(Program.FillN2, n2, 100, false)).toBeNull();
    expect(bandAlert(Program.FillN2, n2, 152, true)).toBe(
      'Above target by 2.0 bar'
    );
  });
});

describe('staleSeconds', () => {
  it('is null while cortex is answering', () => {
    expect(staleSeconds(100)).toBeNull();
    expect(staleSeconds(1500)).toBeNull();
  });

  it('counts once the quiet is long enough to matter', () => {
    expect(staleSeconds(6000)).toBe(6);
  });
});

describe('shouldAutoRecord', () => {
  const pad = {
    profile: 'pad' as const,
    live: true,
    hasControl: true,
    portUp: true,
    recording: false,
    alreadyStarted: false,
  };

  it('starts in Pad on the live link, once it can', () => {
    expect(shouldAutoRecord(pad)).toBe(true);
    expect(shouldAutoRecord({ ...pad, hasControl: false })).toBe(false);
    expect(shouldAutoRecord({ ...pad, portUp: false })).toBe(false);
  });

  it('leaves Bench, a sim tab and a running recording alone', () => {
    expect(shouldAutoRecord({ ...pad, profile: 'bench' })).toBe(false);
    expect(shouldAutoRecord({ ...pad, live: false })).toBe(false);
    expect(shouldAutoRecord({ ...pad, recording: true })).toBe(false);
  });

  it('stays stopped once an operator stopped it', () => {
    expect(shouldAutoRecord({ ...pad, alreadyStarted: true })).toBe(false);
  });
});

describe('nextOxSafety', () => {
  it('latches at 52 and releases at 50, as cortex does', () => {
    expect(nextOxSafety(false, 51.9)).toBe(false);
    expect(nextOxSafety(false, 52)).toBe(true);
    expect(nextOxSafety(true, 51)).toBe(true);
    expect(nextOxSafety(true, 50)).toBe(false);
  });

  it('holds its memory through a missing reading', () => {
    expect(nextOxSafety(true, null)).toBe(true);
  });
});

describe('watchCommand', () => {
  const setState = (state: number) =>
    useMissionControl.setState((m) => ({
      telemetry: {
        ...m.telemetry,
        status: {
          ...m.telemetry.status,
          obc: { ...m.telemetry.status.obc, state: state as MissionState },
        },
      },
    }));

  beforeEach(() => {
    vi.useFakeTimers();
    setState(MissionState.Idle);
  });
  afterEach(() => vi.useRealTimers());

  it('says done once telemetry shows it', () => {
    watchCommand('Abort', (t) => t.status.obc.state === MissionState.Abort);
    expect(useCommandOutcome.getState().last?.kind).toBe('pending');
    setState(MissionState.Abort);
    expect(useCommandOutcome.getState().last).toEqual({
      text: 'Abort: done',
      kind: 'ok',
    });
  });

  it('calls an acknowledged command that did nothing a failure', () => {
    watchCommand(
      'Fill N2O',
      (t) => t.status.obc.state === MissionState.FillN2O
    );
    vi.advanceTimersByTime(STATE_WATCH_MS);
    expect(useCommandOutcome.getState().last?.kind).toBe('error');
  });

  it('reports the backend error as the reason', () => {
    watchCommand('Fire', () => false);
    useMissionControl.setState({
      log: [{ timestamp: 1, info: '[ERR]: Cortex refused Fire', nRepeated: 1 }],
    });
    expect(useCommandOutcome.getState().last).toEqual({
      text: 'Cortex refused Fire',
      kind: 'error',
    });
  });
});

describe('preflightChecks', () => {
  const ctx = { backend: true, stale: null, control: true, live: false };

  it('holds on what a fresh page cannot vouch for', () => {
    const checks = preflightChecks(emptyTelemetry(), ctx);
    const level = (n: string) => checks.find((c) => c.name === n)?.level;
    expect(level('Cortex')).toBe('fail');
    expect(level('Pressures')).toBe('fail');
    expect(level('Valves')).toBe('fail');
    expect(level('GPS')).toBe('warn');
  });
});
