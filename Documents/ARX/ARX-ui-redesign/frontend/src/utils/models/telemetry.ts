import type { HydrotestReport } from './hydrotest';
import type { MissionState, Substate } from './missionstate';
import type { Routing } from './routing';
import type { SimStatus } from './sim';
import type { ValveState } from './valve';

export type Telemetry = {
  // On a sim tab only: the simulator's own state (utils/models/sim).
  sim?: SimStatus;
  // How fast each shut-in N2 section is losing pressure. Absent on a replay.
  hydrotest?: HydrotestReport;
  // Counts cortex's STATUS answers: what says a reading is old (utils/freshness).
  statusSeq?: number;
  packetLoss: number;
  latency: number;
  dataRate: number;
  // Per-board raw reports, keyed by board name. Present only when a board
  // answers the poll itself -- which the bench does and a flight does not,
  // because in flight cortex aggregates and `status` below is the real path.
  hydras?: Record<string, HydraReport>;
  status: {
    obc: OBC;
    hydraUf: HydraUF;
    hydraLf: HydraLF;
    hydraFs: HydraFS;
    navigator: Navigator;
    // The ground link as cortex hears it (2026-10-02). Absent on recordings
    // made before then; nulls until cortex has heard a frame.
    link?: Link;
    elytra: Elytra;
    liftR: LiftR;
    liftFs: LiftFS;
    // One entry per hydra, in board-id order: UF, LF, N2, N2O. The only part
    // of `status` that is about the link rather than the rocket. May be absent
    // on a recording made before 2026-09-22.
    boards?: BoardHealth[];
  };
  // Which board and channel cortex has each signal on, as it last said. Null
  // until it answers a get_routing, which a cortex built before routing
  // existed never does.
  routing?: Routing | null;
  // The ignition board's own report, polled between cortex's polls
  // (2026-10-02). Null until it answers once.
  ignition?: IgnitionReport | null;
  // Whether ARX polls ignition at all: only while the page holding control
  // is on the launch page. Absent from older backends, which always polled.
  ignitionPolled?: boolean;
  commandLog: string;
  availablePorts: AvailablePort[];
  currentPort: AvailablePort;
  // Where the playhead is when a recording is loaded. `active` false is a live
  // link, and the page has to make the difference obvious: every number on it
  // means something else in the two modes.
  replay: ReplayStatus;
  // Whether ARX is writing a recording right now. Not cortex's SD card.
  recording: boolean;
};

export type ReplayStatus = {
  active: boolean;
  file: string;
  playing: boolean;
  speed: number;
  positionMs: number;
  durationMs: number;
};

/**
 * A sensor value, or null when the board reported it has none -- an unplugged
 * or faulted thermocouple, a transducer whose ADC did not answer. Render with
 * fmtReading(); never arithmetic on it without a null check.
 */
export type Reading = number | null;

/**
 * How long ago cortex last heard from one board, and whether it still counts
 * it as live. When `live` is false cortex has already blanked that board's
 * readings, so the dashes on the page and this flag have the same cause.
 */
export type BoardHealth = {
  board: string;
  // Seconds since it last answered, or null when it never has since cortex
  // booted -- a wiring fault, not a board that died, and they read differently.
  ageS: Reading;
  // Whether `ageS` is a floor rather than a measurement: the wire saturates at
  // 25.4 s, so anything quieter reports the same number.
  saturated: boolean;
  live: boolean;
};

export type HydraReport = {
  board: string;
  // ADS1115 counts as the hydra sent them, null = no reading. Not bar: since
  // 2026-10-01 only cortex knows which transducer is on an input.
  pressureCounts: Reading[];
  temperatures: Reading[]; // degC
  channels: boolean[]; // valve_1..3, servo_1..2, commanded not sensed
};

type AvailablePort = {
  port: string;
  state: boolean;
};

type OBC = {
  state: MissionState;
  // Which step of a fill program cortex is on. The backend has always sent it;
  // the frontend type was missing it until 2026-09-20.
  substate: Substate;
  // Cortex's SD log (rocket_data_t.cortex_flags, 2026-10-21): sdLogging is
  // "the ground started it", sdWriting "a file is open". Logging without
  // writing is a missing or failed card.
  sdLogging: boolean;
  sdWriting: boolean;
};

type HydraUF = {
  ventValve: ValveState;
  pressurizingValve: ValveState;
  probeThermo1: Reading;
  probeThermo2: Reading;
  probeThermo3: Reading;
  regOutPressure: Reading;
  // The rocket's pressurizing tank (copv_pressure, 2026-10-01).
  copvPressure: Reading;
};

type HydraLF = {
  mainValve: ValveState;
  abortValve: ValveState;
  probeThermo1: Reading;
  probeThermo2: Reading;
  chamberTemperature: Reading;
  /** The injector thermocouple; cortex launches when it reaches 300 ºC. */
  injectorTemperature: Reading;
  tankBottomPressure: Reading;
  chamberPressure: Reading;
  /** Pressure Main: the cross between the main valve and the injector
   *  (2026-12-01). Telemetry only. */
  mainPressure: Reading;
  /** T-Main, on the same cross. Telemetry only; null until routed. */
  mainTemperature: Reading;
};

type HydraFS = {
  n2: N2;
  n2o: N2O;
  quickDc: QuickDC;
};

type N2 = {
  fillValve: ValveState;
  purgeValve: ValveState;
  pressure: Reading;
  temperature: Reading;
};

// The filling-station N2O line: P2 N2O and T2 N2O on the hydraulic P&ID.
type N2O = {
  fillValve: ValveState;
  purgeValve: ValveState;
  pressure: Reading;
  temperature: Reading;
};

type QuickDC = {
  n2Valve: ValveState;
  n2oValve: ValveState;
  pressure: Reading;
};

// navigator_data_t as cortex relays it (2026-09-27), in display units. Every
// number is a Reading: null when cortex never heard the navigator, when the
// navigator's flags do not vouch for that sensor, or when the field held the
// wire's no-reading value -- drawn as a dash, never as a zero.
export type Navigator = {
  /** Seconds since cortex last heard the navigator; null if never. */
  ageS: Reading;
  live: boolean;
  imuOk: boolean;
  baro1Ok: boolean;
  baro2Ok: boolean;
  gpsTalking: boolean;
  gpsFix: boolean;
  filterValid: boolean;
  tared: boolean;
  imu: IMU;
  baro1: Baro; // BMP280
  baro2: Baro; // BMP388, the one the filter prefers
  gps: GPS;
  kalman: Kalman;
  /**
   * Rocket frame -> earth frame (z up), from the navigator's Madgwick filter;
   * null until it runs. Yaw has no magnetometer behind it and drifts.
   */
  orientation: Quaternion | null;
};

export type Quaternion = { w: number; x: number; y: number; z: number };

export type IMU = {
  accelX: Reading; // g
  accelY: Reading;
  accelZ: Reading;
  gyroX: Reading; // deg/s
  gyroY: Reading;
  gyroZ: Reading;
};

export type Baro = {
  pressure: Reading; // hPa
  temperature: Reading; // degC
};

export type GPS = {
  latitude: Reading;
  longitude: Reading;
  altitude: Reading; // m above MSL
  horizontalVelocity: Reading; // m/s
  satCount: Reading;
  hdop: Reading;
  time: Reading; // unix s
};

export type Kalman = {
  altitude: Reading; // m above the pad
  velocityZ: Reading; // m/s, up
  accelerationZ: Reading; // g, up, gravity removed
};

type Elytra = {
  mainChuteEmatch: boolean | null;
  drogueChuteEmatch: boolean | null;
};

// The loadcells do come off the wire, so they are numbers once a status has
// arrived; null is "we have never heard". What cortex reports for a lift board
// it has never heard from is 0, which ARX cannot tell from an empty cell --
// that is the firmware's staleness policy, not something to guess at here.
type LiftR = {
  loadcell1: Reading;
  loadcell2: Reading;
  loadcell3: Reading;
  mainEmatch: boolean | null;
};

type LiftFS = {
  n2oLoadcell: Reading;
};

/** ignition_data_t in display units, plus mission control's liveness. */
export type IgnitionReport = {
  key: boolean;
  primed: boolean;
  fired: boolean;
  // GP11 high right now; drops after the 5 s burn while fired stays latched.
  output: boolean;
  rssiDbm: number | null;
  snrDb: number | null;
  uptimeS: number;
  vsysV: number;
  mcuTempC: number;
  live: boolean;
  ageS: number | null;
};

/** RSSI and SNR of the last frame cortex received from mission control. */
export type Link = {
  rssiDbm: Reading;
  snrDb: Reading;
};
