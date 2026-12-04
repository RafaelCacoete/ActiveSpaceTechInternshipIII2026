// The simulator's own state, on a sim tab's telemetry (backend sim.Status).

export type Scenario = 'test' | 'launch';

export const ScenarioNames: Record<Scenario, string> = {
  test: 'Static fire',
  launch: 'Launch',
};

export type SimEvent = { t: number; kind: string; text: string };

export type SimFaults = {
  StuckValve: boolean[];
  LeakyValve: boolean[];
  SensorDead: boolean[];
  SensorOffset: number[];
  ThermoDead: boolean[];
  TankLeakCdA: number;
  HydraOffline: boolean[];
  LinkLoss: boolean;
  EmatchDud: boolean;
  RegulatorWeak: boolean;
  QDStuck: boolean;
};

/** The plant as it really is: for the instructor and the debrief only. */
export type SimTruth = {
  oxKg: number;
  liquidLevel: number;
  tankBar: number;
  tankC: number;
  copvBar: number;
  bottleKg: number;
  n2LineBar: number;
  n2oLineBar: number;
  n2Connected: boolean;
  n2oConnected: boolean;
  thrustN: number;
  burning: boolean;
  ignited: boolean;
  altitudeM: number;
  velocityMs: number;
  liftedOff: boolean;
  landed: boolean;
  valveOpen: number[];
  /** What the vent is blowing, as the pad sees it: white is liquid at the
   *  dip tube, the tank full. */
  ventPlume: 'none' | 'clear' | 'white';
  /** The N2 in the COPV: hot after a fast fill, cold after a burn. */
  copvC: number;
  chamberBar: number;
  /** The main valve -> injector cross, gauge. */
  mainLineBar: number;
  oxFlowKgS: number;
  /** Oxidiser to fuel while burning; 0 otherwise. */
  of: number;
  fuelKg: number;
  reliefOpen: boolean;
  burstDisk: boolean;
  /** Speed at the end of the rail, 0 before. */
  offRailMs: number;
  /** Where this run's burst disk would go. */
  burstAtBar: number;
  regulatorOk: boolean;
};

export type SimStatus = {
  scenario: Scenario;
  timeS: number;
  speed: number;
  paused: boolean;
  sparkyKey: boolean;
  faults: SimFaults;
  firmware: string;
  truth: SimTruth;
  events: SimEvent[] | null;
  /** The recording this run is going to. */
  recording: string;
};

export type FaultName =
  | 'stuck_valve'
  | 'leaky_valve'
  | 'sensor_dead'
  | 'sensor_offset'
  | 'tank_leak'
  | 'hydra_offline'
  | 'link_loss'
  | 'ematch_dud'
  | 'thermo_dead'
  | 'regulator_weak'
  | 'qd_stuck';

export type SimControl =
  | { action: 'speed'; value: number }
  | {
      action:
        | 'pause'
        | 'resume'
        | 'clear_faults'
        | 'reconnect_qd'
        | 'replace_disk';
    }
  | {
      action: 'reset';
      scenario: Scenario;
      preset?: 'empty' | 'n2_filled' | 'n2o_filled';
    }
  | { action: 'key'; on: boolean }
  | {
      action: 'fault';
      fault: FaultName;
      target?: number;
      on: boolean;
      value?: number;
    };

/** Pressure signals in pressure_id_t order, as the fault picker names them. */
export const PressureSignals = [
  'Regulator out (PI-UF)',
  'Tank bottom (PI-LF)',
  'Chamber (PI-CC)',
  'N2 supply (P1 N2)',
  'Quick disconnect (P2 N2)',
  'N2O supply (P2 N2O)',
  'N2 tank (COPV)',
  'Pressure Main (main valve → injector)',
];

export const HydraNames = ['Hydra UF', 'Hydra LF', 'Hydra N2', 'Hydra N2O'];

/** Thermocouples in temperature_id_t order, as the fault picker names them.
 *  The N2 line has an id but no thermocouple (Alex, 2026-11-07): see NO_SENSOR. */
export const TempSignals = [
  'Probe T1 (top)',
  'Probe T2',
  'Probe T3',
  'Probe T4',
  'Probe T5 (bottom)',
  'Chamber',
  'N2 line (T1 N2)',
  'N2O line (T2 N2O)',
  'Injector',
  'T-Main (main valve → injector)',
];

/** temperature_id_t entries with nothing fitted, left out of the fault picker. */
export const NO_SENSOR = new Set(['N2 line (T1 N2)']);
