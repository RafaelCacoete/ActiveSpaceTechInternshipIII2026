import {
  noteCommand,
  STATE_WATCH_MS,
  VALVE_WATCH_MS,
  watchCommand,
} from './commandWatch';
import { MissionState } from './models/missionstate';
import {
  type FillBand,
  type Program,
  ProgramNames,
  ProgramState,
} from './models/program';
import type { Telemetry } from './models/telemetry';
import { ValveID, ValveNames, ValveState } from './models/valve';
import { useMissionControl } from './store';

const store = () => useMissionControl.getState();

const inState = (state: MissionState) => (t: Telemetry) =>
  t.status.obc.state === state;

/** What telemetry says a valve is doing. */
export function valveState(t: Telemetry, id: ValveID): ValveState {
  const s = t.status;
  switch (id) {
    case ValveID.Pressurizing:
      return s.hydraUf.pressurizingValve;
    case ValveID.Vent:
      return s.hydraUf.ventValve;
    case ValveID.Abort:
      return s.hydraLf.abortValve;
    case ValveID.Main:
      return s.hydraLf.mainValve;
    case ValveID.N2OFill:
      return s.hydraFs.n2o.fillValve;
    case ValveID.N2OPurge:
      return s.hydraFs.n2o.purgeValve;
    case ValveID.N2Fill:
      return s.hydraFs.n2.fillValve;
    case ValveID.N2Purge:
      return s.hydraFs.n2.purgeValve;
    case ValveID.N2OQuickDc:
      return s.hydraFs.quickDc.n2oValve;
    default:
      return s.hydraFs.quickDc.n2Valve;
  }
}

/** Everything the new pages send, each watched until telemetry shows it worked. */
export const commands = {
  abort: () => {
    store().abort();
    watchCommand('Abort', inState(MissionState.Abort));
  },
  stop: (label = 'Stop') => {
    store().stop();
    watchCommand(label, inState(MissionState.Idle));
  },
  run: (program: Program, band: FillBand) => {
    store().runProgram(program, band);
    watchCommand(ProgramNames[program], inState(ProgramState[program]));
  },
  arm: () => {
    store().arm();
    watchCommand('Arm', inState(MissionState.Armed));
  },
  fire: () => {
    store().fire();
    watchCommand(
      'Fire',
      (t) => t.status.obc.state > MissionState.Armed,
      STATE_WATCH_MS
    );
  },
  setValve: (id: ValveID, open: boolean) => {
    const m = store();
    if (open) m.openValve(id);
    else m.closeValve(id);
    const want = open ? ValveState.Opened : ValveState.Closed;
    watchCommand(
      `${ValveNames[id]} ${open ? 'open' : 'close'}`,
      (t) => valveState(t, id) === want,
      VALVE_WATCH_MS
    );
  },
  release: (id: ValveID) => {
    store().releaseValve(id);
    noteCommand(`${ValveNames[id]}: handed to Auto`);
  },
  tare: () => {
    store().navTare();
    watchCommand('Navigator tare', (t) => t.status.navigator.tared);
  },
  releaseAll: () => {
    for (const id of Object.values(ValveID)) store().releaseValve(id);
    noteCommand('All valves: handed to Auto');
  },
};
