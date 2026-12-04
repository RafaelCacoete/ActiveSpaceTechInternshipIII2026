import { create } from 'zustand';

import { append, type Sample, sampleFrom } from './history';
import { MODE, simScenario } from './mode';
import { LogCommand, ReplayAction } from './models/command';
import { MissionState, Substate } from './models/missionstate';
import { idleMusic, type MusicStatus } from './models/music';
import type { FillBand, Program } from './models/program';
import type { Routing } from './models/routing';
import type { Scenario, SimControl } from './models/sim';
import type { Telemetry } from './models/telemetry';
import { type ValveID, ValveOverride, ValveState } from './models/valve';
import { emptyNavigator } from './navigator';
import { sendMessage } from './webSocketManager';

const MAX_LOG_SIZE = 100;

/** A recorded STATUS before a seek, for the charts (hub/session.go backfill). */
export type BackfillFrame = { t: number; status: Telemetry['status'] };

type LogEntry = { timestamp: number; info: string; nRepeated: number };

/**
 * One stream's worth of what the panels draw: the latest frame, the charts'
 * history and the command log. A tab holds exactly one -- the live link, its
 * replay or its simulator, as utils/mode decides -- so nothing can move
 * between them.
 */
export type View = {
  telemetry: Telemetry;
  history: Sample[];
  log: LogEntry[];
};

type MissionControlState = {
  log: LogEntry[];
  isConnected: boolean;
  /**
   * Whether this page may command, which the backend decides and this only
   * mirrors: every command is refused there too, so a tampered UI gains
   * nothing. Per connection, so a reconnect comes back watching.
   */
  hasControl: boolean;
  /** Why control was refused, or the last unlock error. */
  controlError: string | null;
  /** How many pages are open on this backend, this one included. */
  viewers: number;
  /** Whether some page -- possibly this one -- holds control. */
  controlHeld: boolean;
  /** Recordings on the backend's disk, newest first. */
  availableLogs: string[];
  /** The ones the team starred: they cannot be deleted. */
  starredLogs: string[];
  /** The last few minutes of this tab's telemetry, for the charts. */
  history: Sample[];
  /** Mission control's buzzer, as the backend last said. */
  music: MusicStatus;
  playMusic: (trackId: string, fromMs: number, octave: number) => void;
  stopMusic: () => void;
  unlock: (password: string) => void;
  lock: () => void;
  reunlock: () => void;
  onControl: (granted: boolean, reason?: string, held?: boolean) => void;
  telemetry: Telemetry;
  updateTelemetry: (newTelemetry: Telemetry) => void;
  updateReplay: (newTelemetry: Telemetry) => void;
  backfillReplay: (at: number, frames: BackfillFrame[]) => void;
  openValve: (valve: ValveID) => void;
  closeValve: (valve: ValveID) => void;
  releaseValve: (valve: ValveID) => void;
  setHydraOutputs: (channels: ValveState[]) => void;
  updateSerialPort: (serialPort: string) => void;
  startLocalLog: () => void;
  stopLocalLog: () => void;
  setSdLog: (start: boolean) => void;
  runProgram: (program: Program, band: FillBand) => void;
  abort: () => void;
  stop: () => void;
  arm: () => void;
  fire: () => void;
  getRouting: () => void;
  navTare: () => void;
  setRouting: (routing: Routing) => void;
  listLogs: () => void;
  starLog: (file: string, on: boolean) => void;
  deleteLog: (file: string) => void;
  openReplay: (file: string) => void;
  playReplay: () => void;
  pauseReplay: () => void;
  seekReplay: (ms: number) => void;
  setReplaySpeed: (speed: number) => void;
  closeReplay: () => void;
  startSim: (scenario: Scenario) => void;
  simControl: (control: SimControl) => void;
};

// Held in memory for the life of the tab so a reconnect can unlock again. It
// is deliberately NOT in localStorage: a password that outlives the session
// outlives the operator's attention too.
let sessionPassword: string | null = null;

// What this page was watching, so a dropped link does not lose the operator's
// place. The replay session belongs to the CONNECTION -- the backend gives
// each one its own player -- so a reconnect starts with nothing loaded.
let openRecording: { file: string; positionMs: number } | null = null;

const pageOpened = Date.now();

// The scenario this sim tab is on: the URL's at first, then whatever a reset
// chose, so a reconnect brings back the same kind of pad.
let simScenarioNow: Scenario = simScenario(window.location.search);
export const currentSimScenario = () => simScenarioNow;

const BACKFILL_SETTLE_MS = 300;
let backfillTimer: ReturnType<typeof setTimeout> | null = null;

/** What the page shows before a stream has said anything. */
export function emptyTelemetry(): Telemetry {
  return {
    packetLoss: 0,
    latency: 0,
    dataRate: 0,
    commandLog: '',
    availablePorts: [],
    recording: false,
    currentPort: {
      port: '',
      state: false,
    },
    replay: {
      active: false,
      file: '',
      playing: false,
      speed: 1,
      positionMs: 0,
      durationMs: 0,
    },
    status: {
      obc: {
        state: MissionState.Idle,
        substate: Substate.None,
        sdLogging: false,
        sdWriting: false,
      },
      hydraUf: {
        ventValve: ValveState.Unknown,
        pressurizingValve: ValveState.Unknown,
        probeThermo1: null,
        probeThermo2: null,
        probeThermo3: null,
        regOutPressure: null,
        copvPressure: null,
      },
      hydraLf: {
        mainValve: ValveState.Unknown,
        abortValve: ValveState.Unknown,
        probeThermo1: null,
        probeThermo2: null,
        chamberTemperature: null,
        injectorTemperature: null,
        tankBottomPressure: null,
        chamberPressure: null,
        mainPressure: null,
        mainTemperature: null,
      },
      hydraFs: {
        n2: {
          fillValve: ValveState.Unknown,
          purgeValve: ValveState.Unknown,
          pressure: null,
          temperature: null,
        },
        n2o: {
          fillValve: ValveState.Unknown,
          purgeValve: ValveState.Unknown,
          pressure: null,
          temperature: null,
        },
        quickDc: {
          n2Valve: ValveState.Unknown,
          n2oValve: ValveState.Unknown,
          pressure: null,
        },
      },
      // Null, not zero, for everything the boards have not said yet: before
      // the first status there is no altitude, no weight and no ematch state,
      // and a 0 on the screen is a number an operator can act on.
      navigator: emptyNavigator(),
      link: { rssiDbm: null, snrDb: null },
      elytra: {
        mainChuteEmatch: null,
        drogueChuteEmatch: null,
      },
      liftR: {
        loadcell1: null,
        loadcell2: null,
        loadcell3: null,
        mainEmatch: null,
      },
      liftFs: {
        n2oLoadcell: null,
      },
      // Empty until cortex answers a poll. Not four boards at age 0: before
      // the first ACK nothing has been heard from, and drawing them live would
      // be a claim the page has no basis for.
      boards: [],
    },
  };
}

const emptyView = (): View => ({
  telemetry: emptyTelemetry(),
  history: [],
  log: [],
});

/**
 * Folds one frame into a view. The same for both streams; only the clock
 * differs.
 */
function fold(view: View, next: Telemetry, t: number): View {
  // A frame without a status (a replay before its first STATUS) keeps this
  // view's own last one -- never the other stream's.
  const status = next.status ?? view.telemetry.status;

  const newCommand = next.commandLog;
  let log = view.log;

  if (newCommand) {
    log = [...log];
    const lastEntry = log[log.length - 1];
    if (lastEntry && lastEntry.info === newCommand) {
      log[log.length - 1] = {
        ...lastEntry,
        nRepeated: lastEntry.nRepeated + 1,
      };
    } else {
      log.push({ timestamp: Date.now(), info: newCommand, nRepeated: 1 });
    }

    if (log.length > MAX_LOG_SIZE) {
      log = log.slice(-MAX_LOG_SIZE);
    }
  }

  // A session's frames leave out what only the live link knows (its ports,
  // say): Go sends those as null, and a panel reading them would throw.
  const telemetry = {
    ...next,
    availablePorts: next.availablePorts ?? [],
    currentPort: next.currentPort ?? { port: '', state: false },
    replay: next.replay ?? view.telemetry.replay,
    status,
  };

  return {
    telemetry,
    log,
    history: append(view.history, sampleFrom(t, telemetry)),
  };
}

const LOCKED = 'This page is watching. Unlock control to send commands.';

export const useMissionControl = create<MissionControlState>()((set, get) => ({
  log: [],
  isConnected: false,
  hasControl: false,
  controlError: null,
  viewers: 0,
  controlHeld: false,
  availableLogs: [],
  starredLogs: [],
  history: [],
  telemetry: emptyTelemetry(),
  music: idleMusic,
  playMusic: (trackId: string, fromMs: number, octave: number) => {
    if (!get().hasControl) return set({ controlError: LOCKED });

    sendMessage({ type: 'music_play', data: { trackId, fromMs, octave } });
  },
  // Behind control like everything else that reaches a board.
  stopMusic: () => {
    if (!get().hasControl) return set({ controlError: LOCKED });

    sendMessage({ type: 'music_stop', data: {} });
  },
  unlock: (password: string) => {
    sessionPassword = password;
    // A closed socket drops the message with only a console warning, which
    // left the prompt sitting there as if the password were being checked.
    if (!sendMessage({ type: 'unlock', data: { password } })) {
      set({ controlError: 'Not connected to the backend' });
    }
  },
  // Hands control back so somebody else can take it. Control is exclusive,
  // so holding it while walking away would lock the pad out until the tab
  // closed.
  lock: () => {
    sessionPassword = null;
    sendMessage({ type: 'release', data: {} });
    set({ hasControl: false, controlError: null });
  },
  reunlock: () => {
    if (sessionPassword) {
      sendMessage({ type: 'unlock', data: { password: sessionPassword } });
    }

    // Reopen what this page was watching, paused where it was left. The new
    // connection has no session at all until it is asked for one.
    if (openRecording) {
      const { file, positionMs } = openRecording;

      sendMessage({ type: 'open_replay', data: { file } });
      sendMessage({
        type: 'replay_control',
        data: { action: ReplayAction.Seek, value: positionMs },
      });
    }
  },
  onControl: (granted: boolean, reason?: string) => {
    if (!granted && reason) sessionPassword = null;
    set({
      hasControl: granted,
      controlError: granted ? null : (reason ?? null),
    });
  },
  // The live link or the simulator. Time on its charts is time since the
  // page opened.
  updateTelemetry: (newTelemetry: Telemetry) =>
    set((state) => {
      // A simulator's charts run on its own clock, which a speed-up
      // stretches and a reset sends back to zero.
      const t =
        MODE === 'sim' && newTelemetry.sim
          ? newTelemetry.sim.timeS * 1000
          : Date.now() - pageOpened;
      const view = fold(
        { telemetry: state.telemetry, history: state.history, log: state.log },
        newTelemetry,
        t
      );
      return {
        telemetry: view.telemetry,
        history: view.history,
        log: view.log,
      };
    }),
  // This tab's replay. Time on its charts is time in the recording, so a
  // seek moves the line rather than stretching it.
  updateReplay: (newTelemetry: Telemetry) =>
    set((state) => {
      // Remember where the playhead is, so a reconnect can put it back.
      if (newTelemetry.replay?.active && openRecording) {
        openRecording.positionMs = newTelemetry.replay.positionMs;
      }

      const view = fold(
        { telemetry: state.telemetry, history: state.history, log: state.log },
        newTelemetry,
        newTelemetry.replay?.positionMs ?? 0
      );
      return {
        telemetry: view.telemetry,
        history: view.history,
        log: view.log,
      };
    }),
  // The stretch of recording before a seek, so the charts are not empty after
  // one. It may arrive after the first frames from the new position; those
  // are kept after it.
  backfillReplay: (at: number, frames: BackfillFrame[]) =>
    set((state) => {
      const before = frames.map((f) =>
        sampleFrom(f.t, { ...state.telemetry, status: f.status })
      );
      const after = state.history.filter((h) => h.t >= at);
      // Paused, nothing plays after a seek: the last frame before it is the
      // state at the playhead, and the panels should show it.
      const last = frames[frames.length - 1];
      const telemetry =
        after.length === 0 && last
          ? { ...state.telemetry, status: last.status }
          : state.telemetry;
      return { history: [...before, ...after], telemetry };
    }),
  openValve: (valve: ValveID) => {
    if (!get().hasControl) return set({ controlError: LOCKED });

    sendMessage({
      type: 'update_valve',
      data: { valve: valve, override: ValveOverride.Open },
    });
  },
  closeValve: (valve: ValveID) => {
    if (!get().hasControl) return set({ controlError: LOCKED });

    sendMessage({
      type: 'update_valve',
      data: { valve: valve, override: ValveOverride.Closed },
    });
  },
  // Hands the valve back to the fill program. The counterpart to open/close
  // that the protocol could not express until 2026-09-14.
  releaseValve: (valve: ValveID) => {
    if (!get().hasControl) return set({ controlError: LOCKED });

    sendMessage({
      type: 'update_valve',
      data: { valve: valve, override: ValveOverride.Auto },
    });
  },
  // Bring-up path -- see SetOutputsCommand.
  setHydraOutputs: (channels: ValveState[]) => {
    if (!get().hasControl) return set({ controlError: LOCKED });

    sendMessage({
      type: 'set_outputs',
      data: { channels: channels },
    });
  },
  updateSerialPort: (serialPort: string) => {
    if (!get().hasControl) return set({ controlError: LOCKED });

    sendMessage({
      type: 'update_serial_port',
      data: {
        serial_port: serialPort,
      },
    });
  },
  startLocalLog: () => {
    if (!get().hasControl) return set({ controlError: LOCKED });

    sendMessage({
      type: 'local_log',
      data: {
        command: LogCommand.Start,
      },
    });
  },
  stopLocalLog: () => {
    if (!get().hasControl) return set({ controlError: LOCKED });

    sendMessage({
      type: 'local_log',
      data: {
        command: LogCommand.Stop,
      },
    });
  },
  // Cortex's SD card, not this machine's recording. No board implements the
  // command yet, so nothing comes back to confirm it.
  setSdLog: (start: boolean) => {
    if (!get().hasControl) return set({ controlError: LOCKED });

    sendMessage({ type: 'sd_log', data: { start } });
  },
  // Starts a fill program. The band is in bar and degC -- the backend turns it
  // into centi-bar and deci-degC, and rejects it there if it is out of range.
  runProgram: (program: Program, band: FillBand) => {
    if (!get().hasControl) return set({ controlError: LOCKED });

    sendMessage({
      type: 'fill_exec',
      data: { program, ...band },
    });
  },
  abort: () => {
    if (!get().hasControl) return set({ controlError: LOCKED });

    sendMessage({
      type: 'abort',
      data: {},
    });
  },
  stop: () => {
    if (!get().hasControl) return set({ controlError: LOCKED });

    sendMessage({
      type: 'stop',
      data: {},
    });
  },
  arm: () => {
    if (!get().hasControl) return set({ controlError: LOCKED });

    sendMessage({
      type: 'arm',
      data: {},
    });
  },
  fire: () => {
    if (!get().hasControl) return set({ controlError: LOCKED });

    sendMessage({
      type: 'fire',
      data: {},
    });
  },
  // Has the navigator take "up", "1 g" and the pad from the next second of
  // stillness. Cortex refuses it once armed; the panel does not offer it then.
  navTare: () => {
    if (!get().hasControl) return set({ controlError: LOCKED });

    sendMessage({ type: 'nav_tare', data: {} });
  },
  // Asks cortex for its routing again. The backend already asks once after
  // the link comes up; this is for a cortex that was reflashed or rebooted.
  getRouting: () => {
    if (!get().hasControl) return set({ controlError: LOCKED });

    sendMessage({ type: 'get_routing', data: {} });
  },
  // Replaces cortex's routing whole. Cortex refuses it outside IDLE; what it
  // answers with is the table it is now running, and that is what the page
  // shows afterwards -- not what was sent.
  setRouting: (routing: Routing) => {
    if (!get().hasControl) return set({ controlError: LOCKED });

    sendMessage({ type: 'set_routing', data: { routing } });
  },
  listLogs: () => {
    sendMessage({ type: 'list_logs', data: {} });
  },
  // The library is anyone's, like replay; a star is what protects a
  // recording, and the backend refuses to delete a starred one.
  starLog: (file: string, on: boolean) => {
    sendMessage({ type: 'star_log', data: { file, on } });
  },
  deleteLog: (file: string) => {
    sendMessage({ type: 'delete_log', data: { file } });
  },
  // Replay needs no control: the backend gives each page its own player and
  // parser, so walking a recording takes nothing away from whoever is running
  // the fill.
  openReplay: (file: string) => {
    openRecording = { file, positionMs: 0 };
    // Nothing from the last recording survives into the next one.
    set(emptyView());
    sendMessage({ type: 'open_replay', data: { file } });
  },
  playReplay: () => {
    sendMessage({
      type: 'replay_control',
      data: { action: ReplayAction.Play, value: 0 },
    });
  },
  pauseReplay: () => {
    sendMessage({
      type: 'replay_control',
      data: { action: ReplayAction.Pause, value: 0 },
    });
  },
  // A seek is a discontinuity: the samples either side of it are minutes
  // apart in the recording and drawing a line between them would invent a
  // ramp that never happened. The chart rebuilds from the new position.
  seekReplay: (ms: number) => {
    set({ history: [] });

    sendMessage({
      type: 'replay_control',
      data: { action: ReplayAction.Seek, value: ms },
    });

    // Then the charts before it, once the scrubber has settled: a drag is
    // dozens of seeks and each backfill is megabytes.
    if (backfillTimer) clearTimeout(backfillTimer);
    backfillTimer = setTimeout(() => {
      backfillTimer = null;
      sendMessage({ type: 'replay_backfill', data: { at: ms } });
    }, BACKFILL_SETTLE_MS);
  },
  setReplaySpeed: (speed: number) => {
    sendMessage({
      type: 'replay_control',
      data: { action: ReplayAction.Speed, value: speed },
    });
  },
  // A fresh pad for this tab. The backend gives it control at once: a sim
  // commands only its own rocket.
  startSim: (scenario: Scenario) => {
    simScenarioNow = scenario;
    set(emptyView());
    sendMessage({ type: 'start_sim', data: { scenario } });
  },
  simControl: (control: SimControl) => {
    if (control.action === 'reset') {
      simScenarioNow = control.scenario;
      set(emptyView());
    }
    sendMessage({ type: 'sim_control', data: control });
  },
  closeReplay: () => {
    openRecording = null;
    set(emptyView());
    sendMessage({
      type: 'replay_control',
      data: { action: ReplayAction.Close, value: 0 },
    });
  },
}));

// In dev only: a handle on the store from the browser console, and from a
// headless browser driving the page over the DevTools protocol. Bugs that only
// happen in a real page are otherwise argued about rather than reproduced.
if (import.meta.env.DEV) {
  (window as unknown as { arx: typeof useMissionControl }).arx =
    useMissionControl;
}
