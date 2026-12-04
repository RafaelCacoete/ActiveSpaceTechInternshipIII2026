import { valveState } from './commands';
import { cortexHeard } from './cortex';
import { MissionState } from './models/missionstate';
import type { Telemetry } from './models/telemetry';
import { ValveID, ValveNames, ValveState } from './models/valve';

/** A fail holds the test; a warning is the crew's call. */
export type CheckLevel = 'ok' | 'warn' | 'fail';
export type Check = { name: string; level: CheckLevel; detail: string };

export type PreflightContext = {
  backend: boolean;
  /** Seconds since cortex last answered, when that is long enough to matter. */
  stale: number | null;
  control: boolean;
  /** A sim tab's pad has no USB. */
  live: boolean;
};

const check = (
  name: string,
  ok: boolean,
  detail: string,
  bad: 'warn' | 'fail' = 'fail'
): Check => ({
  name,
  level: ok ? 'ok' : bad,
  detail,
});

export function preflightChecks(t: Telemetry, c: PreflightContext): Check[] {
  const s = t.status;
  const answering = (t.statusSeq ?? 0) > 0 && c.stale === null;
  const boards = s.boards ?? [];
  const down = boards.filter((b) => !b.live && b.board !== 'Navigator');
  const nav = s.navigator;
  const heard = cortexHeard(t);

  const pressures: [string, number | null][] = [
    ['Tank', s.hydraLf.tankBottomPressure],
    ['Regulator', s.hydraUf.regOutPressure],
    ['N2 tank', s.hydraUf.copvPressure],
    ['N2 line', s.hydraFs.n2.pressure],
    ['N2O supply', s.hydraFs.n2o.pressure],
    ['QD circuit', s.hydraFs.quickDc.pressure],
  ];
  const noPressure = pressures.filter(([, v]) => v === null).map(([n]) => n);

  const probes = [
    s.hydraUf.probeThermo1,
    s.hydraUf.probeThermo2,
    s.hydraUf.probeThermo3,
    s.hydraLf.probeThermo1,
    s.hydraLf.probeThermo2,
  ];
  const noProbe = probes.flatMap((v, i) => (v === null ? [`T${i + 1}`] : []));

  const valves = Object.values(ValveID);
  const notClosed = valves.filter(
    (v) => valveState(t, v) !== ValveState.Closed
  );

  return [
    check('Backend', c.backend, c.backend ? 'Connected' : 'Not reachable'),
    ...(c.live
      ? [
          check(
            'Mission control',
            t.currentPort.state,
            t.currentPort.state ? `On ${t.currentPort.port}` : 'Not on USB'
          ),
        ]
      : []),
    check(
      'Cortex',
      answering,
      answering
        ? 'Answering'
        : c.stale !== null
          ? `Silent ${c.stale.toFixed(0)} s`
          : 'No answer yet'
    ),
    check(
      'Cortex in Idle',
      heard && s.obc.state === MissionState.Idle,
      !heard
        ? 'Not known'
        : s.obc.state === MissionState.Idle
          ? 'Idle'
          : 'Not in Idle'
    ),
    check(
      'Boards',
      boards.length > 0 && down.length === 0,
      boards.length === 0
        ? 'None reported'
        : down.length
          ? `Not answering: ${down.map((b) => b.board.replace(/^Hydra\s*/, '')).join(', ')}`
          : 'All answering'
    ),
    check(
      'Routing',
      Boolean(t.routing),
      t.routing ? 'Reported' : 'Not reported'
    ),
    check(
      'Pressures',
      noPressure.length === 0,
      noPressure.length ? `No reading: ${noPressure.join(', ')}` : 'All reading'
    ),
    check(
      'Tank probes',
      noProbe.length === 0,
      noProbe.length ? `No reading: ${noProbe.join(', ')}` : 'All reading'
    ),
    check(
      'Valves',
      heard && notClosed.length === 0,
      !heard
        ? 'Not known'
        : notClosed.length
          ? `Not closed: ${notClosed.map((v) => ValveNames[v]).join(', ')}`
          : 'All closed'
    ),
    check(
      'Control',
      c.control,
      c.control ? 'This page holds it' : 'Unlock control'
    ),
    check(
      'Recording',
      t.recording,
      t.recording ? 'Recording' : 'Not recording'
    ),
    check(
      'SD log',
      s.obc.sdLogging && s.obc.sdWriting,
      !s.obc.sdLogging
        ? 'Off'
        : s.obc.sdWriting
          ? 'Writing'
          : 'On, not writing',
      'warn'
    ),
    check(
      'Navigator',
      nav.live && nav.tared,
      !nav.live ? 'Not answering' : nav.tared ? 'Live, tared' : 'Not tared',
      'warn'
    ),
    check('GPS', nav.gpsFix, nav.gpsFix ? 'Fix' : 'No fix', 'warn'),
  ];
}
