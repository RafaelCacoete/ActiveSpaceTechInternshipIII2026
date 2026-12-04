import { ValveNames } from './valve';

// The routing table: which board and channel each named signal is wired to.
// Mirrors backend/models/command/routing.go, which mirrors the PROPOSED
// routing_config_t (docs/routing-config.md). Every list is in its firmware
// enum's order; the index IS the signal id.

/** One signal's wiring. `board` null: wired to nothing. */
export type Route = { board: number | null; channel: number };

export type Routing = {
  valves: Route[];
  pressures: Route[];
  temperatures: Route[];
  weights: Route[];
  /**
   * The role each hydra plays, as the board id of that role, by fixed ID: index
   * 0 is Hydra 1, the board flashed as hydra_1. Every route above names a role.
   */
  hydraRoles: number[];
};

export type SignalKind = Exclude<keyof Routing, 'hydraRoles'>;

// board_id_t values. Only the boards that carry signals are here: hydras and
// lifts. The numbers are wire values and must not be renumbered.
export const BoardID = {
  HydraUF: 2,
  HydraLF: 3,
  HydraN2: 4,
  HydraN2O: 5,
  LiftThrust: 6,
  LiftBottle: 7,
  LiftTank: 8,
} as const;

export type BoardInfo = {
  id: number;
  name: string;
  /** Where it sits, for someone who has not memorised the abbreviations. */
  place: string;
  /** The name cortex's board_health_t uses, to find this board's chip. */
  healthName: string;
};

export const HYDRAS: BoardInfo[] = [
  {
    id: BoardID.HydraUF,
    name: 'Hydra UF',
    place: 'Upper feed',
    healthName: 'HydraUF',
  },
  {
    id: BoardID.HydraLF,
    name: 'Hydra LF',
    place: 'Lower feed',
    healthName: 'HydraLF',
  },
  {
    id: BoardID.HydraN2,
    name: 'Hydra N2',
    place: 'Filling station, N2',
    healthName: 'HydraN2',
  },
  {
    id: BoardID.HydraN2O,
    name: 'Hydra N2O',
    place: 'Filling station, N2O',
    healthName: 'HydraN2O',
  },
];

export const LIFTS: BoardInfo[] = [
  {
    id: BoardID.LiftThrust,
    name: 'Lift Thrust',
    place: 'Thrust stand',
    healthName: 'LiftThrust',
  },
  {
    id: BoardID.LiftBottle,
    name: 'Lift Bottle',
    place: 'N2O supply bottle',
    healthName: 'LiftBottle',
  },
  {
    id: BoardID.LiftTank,
    name: 'Lift Tank',
    place: 'Rocket tank',
    healthName: 'LiftTank',
  },
];

export const isHydra = (board: number) =>
  board >= BoardID.HydraUF && board <= BoardID.HydraN2O;

// Channel names, index = hydra_valve_id_t / hydra_sensor_id_t /
// lift_loadcell_id_t.
export const HYDRA_OUTPUTS = [
  'Valve 1',
  'Valve 2',
  'Valve 3',
  'Servo 1',
  'Servo 2',
];
export const HYDRA_INPUTS = ['Input 1', 'Input 2', 'Input 3'];
export const LOADCELLS = ['Loadcell 1', 'Loadcell 2', 'Loadcell 3'];

/**
 * What each signal is called, index = its firmware id: valve_id_t,
 * pressure_id_t, temperature_id_t, weight_id_t. The last three are cortex's
 * (aggregator.h). Names follow the filling page's cards where one exists.
 */
export const SIGNAL_NAMES: Record<SignalKind, string[]> = {
  valves: Object.values(ValveNames),
  pressures: [
    'Regulator Out',
    'Tank Bottom',
    'Chamber',
    'N2 Supply',
    'QD Circuit',
    'N2O Supply',
    'COPV',
    'Pressure Main',
  ],
  temperatures: [
    'Probe 1',
    'Probe 2',
    'Probe 3',
    'Probe 4',
    'Probe 5',
    'Chamber',
    'N2 Supply',
    'N2O Supply',
    'Injector',
    'T-Main',
  ],
  weights: ['Tank', 'Bottle', 'Thrust 1', 'Thrust 2', 'Thrust 3'],
};

export const KIND_NAMES: Record<SignalKind, string> = {
  valves: 'Valves',
  pressures: 'Pressures',
  temperatures: 'Temperatures',
  weights: 'Weights',
};
