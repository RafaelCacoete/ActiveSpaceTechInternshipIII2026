import type { FillBand, Program } from './program';
import type { Routing } from './routing';
import type { Scenario, SimControl } from './sim';
import type { ValveID, ValveOverride, ValveState } from './valve';

export type UpdateValveCommand = {
  type: 'update_valve';
  data: {
    valve: ValveID;
    override: ValveOverride;
  };
};

// Drives one hydra's five raw channels directly. Bring-up only: in flight
// cortex builds these itself from its reconciler, and the ground has no
// business knowing which channel drives which valve.
export type SetOutputsCommand = {
  type: 'set_outputs';
  data: {
    channels: ValveState[];
  };
};

export type UpdateSerialPortCommand = {
  type: 'update_serial_port';
  data: {
    serial_port: string;
  };
};

export const LogCommand = {
  Start: 0,
  Stop: 1,
} as const;

export type LogCommand = (typeof LogCommand)[keyof typeof LogCommand];

export type LocalLogCommand = {
  type: 'local_log';
  data: {
    command: LogCommand;
  };
};

// Starts a fill program with its band. The band is in bar and degC; the
// backend converts to the wire's centi-bar and deci-degC.
export type FillExecCommand = {
  type: 'fill_exec';
  data: { program: Program } & FillBand;
};

// The four commands that carry no payload. Abort and Stop are the filling
// page's; Arm and Fire belong to the launch page.
// Cortex's own SD logging. Distinct from local_log, which is ARX writing a
// recording on this machine: two logs, two buttons.
export type SdLogCommand = {
  type: 'sd_log';
  data: { start: boolean };
};

export type AbortCommand = {
  type: 'abort';
  data: Record<string, never>;
};

export type StopCommand = {
  type: 'stop';
  data: Record<string, never>;
};

export type ArmCommand = {
  type: 'arm';
  data: Record<string, never>;
};

export type FireCommand = {
  type: 'fire';
  data: Record<string, never>;
};

// MAN_CMD_NAV_TARE, relayed by cortex to the navigator.
export type NavTareCommand = {
  type: 'nav_tare';
  data: Record<string, never>;
};

// Cortex's routing table: read it, or replace it whole. Cortex answers both
// with the table it is running, which arrives as telemetry.routing.
export type GetRoutingCommand = {
  type: 'get_routing';
  data: Record<string, never>;
};

export type SetRoutingCommand = {
  type: 'set_routing';
  data: { routing: Routing };
};

// Analysis mode. All local: nothing here reaches a board, and while a
// recording is loaded the backend refuses everything that would.
export const ReplayAction = {
  Play: 0,
  Pause: 1,
  Seek: 2,
  Speed: 3,
  Close: 4,
} as const;

export type ReplayAction = (typeof ReplayAction)[keyof typeof ReplayAction];

export type OpenReplayCommand = {
  type: 'open_replay';
  data: { file: string };
};

export type ReplayControlCommand = {
  type: 'replay_control';
  data: { action: ReplayAction; value: number };
};

// The charts' history before a seek (hub/session.go backfill).
export type ReplayBackfillCommand = {
  type: 'replay_backfill';
  data: { at: number };
};

// A sim tab's pad (backend hub/simsession.go).
export type StartSimCommand = {
  type: 'start_sim';
  data: { scenario: Scenario };
};

export type SimControlCommand = {
  type: 'sim_control';
  data: SimControl;
};

export type StarLogCommand = {
  type: 'star_log';
  data: { file: string; on: boolean };
};

export type DeleteLogCommand = {
  type: 'delete_log';
  data: { file: string };
};

export type ListLogsCommand = {
  type: 'list_logs';
  data: Record<string, never>;
};

// Control is exclusive and per connection: unlock asks for it, release hands
// it back. Everything that reaches the rocket is refused until unlock has been
// accepted; replay and listing recordings are not, because they are private to
// the page that asks.
export type UnlockCommand = {
  type: 'unlock';
  data: { password: string };
};

export type ReleaseCommand = {
  type: 'release';
  data: Record<string, never>;
};

// Which route this page is showing. ARX polls ignition only while the page
// holding control is on /launch.
export type PageCommand = {
  type: 'page';
  data: { path: string; mode?: 'live' | 'replay' | 'sim' };
};

// The Extras page's buzzer music. Tracks are loaded over HTTP
// (/api/music/load); these play one on mission control's buzzer or stop it.
export type MusicPlayCommand = {
  type: 'music_play';
  data: { trackId: string; fromMs: number; octave: number };
};

export type MusicStopCommand = {
  type: 'music_stop';
  data: Record<string, never>;
};

export type WebCommand =
  | MusicPlayCommand
  | MusicStopCommand
  | UpdateValveCommand
  | SetOutputsCommand
  | UpdateSerialPortCommand
  | LocalLogCommand
  | SdLogCommand
  | FillExecCommand
  | AbortCommand
  | StopCommand
  | ArmCommand
  | FireCommand
  | NavTareCommand
  | GetRoutingCommand
  | SetRoutingCommand
  | OpenReplayCommand
  | ReplayControlCommand
  | ReplayBackfillCommand
  | StarLogCommand
  | DeleteLogCommand
  | StartSimCommand
  | SimControlCommand
  | ListLogsCommand
  | UnlockCommand
  | ReleaseCommand
  | PageCommand;
