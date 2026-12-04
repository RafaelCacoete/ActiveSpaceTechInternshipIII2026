// A recording as the backend serves it to the analysis page
// (backend/analysis/handler.go). The frames stay on the backend: the page gets
// an overview thinned to what a plot can show, asks for a window of it when it
// zooms in, and asks the backend for anything computed over every frame --
// events, the summary, window statistics, correlation.

export type ChannelInfo = {
  id: string;
  label: string;
  unit: string;
  group: string;
  /** Computed by the backend rather than recorded (a rate, a flow). */
  derived?: boolean;
  /** Whether it says anything at all in this recording. */
  hasData: boolean;
};

/**
 * A stretch of some channels. Raw: every frame in [from, to]. Otherwise each
 * bucket of bucketMs is two rows, the lowest and the highest reading of each
 * channel in the order they happened, so a plot of it is the plot of every
 * frame at that width.
 */
export type Window = {
  from: number;
  to: number;
  raw: boolean;
  bucketMs: number;
  t: number[];
  /** By channel id, one per t; null is no reading. */
  channels: Record<string, (number | null)[]>;
};

export type Command = {
  t: number;
  kind:
    | 'fill'
    | 'valve'
    | 'arm'
    | 'fire'
    | 'abort'
    | 'stop'
    | 'routing'
    | 'tare';
  text: string;
  valve?: number;
  open?: boolean;
  answer?: 'ack' | 'nack';
  from?: string;
  answerT?: number;
};

export type Phase = { state: number; t0: number; t1: number };

export type Metric = {
  label: string;
  value: string;
  /** What it is computed from, for whoever doubts it. */
  how: string;
};

export type Recording = {
  file: string;
  startUnixMs: number;
  durationMs: number;
  /** The last STATUS frame, ms: where the plots end. */
  endMs: number;
  frames: number;
  rateHz: number;
  channels: ChannelInfo[];
  phases: Phase[];
  commands: Command[];
  events: AnalysisEvent[];
  summary: Metric[];
  /** The whole recording, every channel, thinned. */
  overview: Window;
};

export type EventKind =
  | 'state'
  | 'command'
  | 'valve'
  | 'response'
  | 'dropout'
  | 'note';

/**
 * Something that happened at a moment of the recording, found in it rather
 * than recorded as such: a state change, a valve moving, what a channel did
 * in answer to it.
 */
export type AnalysisEvent = {
  id: string;
  t: number; // ms
  t2?: number; // the end, for an event with a duration
  kind: EventKind;
  title: string;
  detail?: string;
  /** For a response: the channel it is on, and how big. */
  channel?: string;
  delta?: number;
  severity?: 'info' | 'notable' | 'warning';
};

/** A channel's numbers over a window, from every frame. */
export type WindowStats = {
  n: number;
  min: number;
  max: number;
  mean: number;
  sd: number;
  first: number;
  last: number;
  delta: number;
  /** Least-squares slope, per second. */
  slope: number;
  tMin: number;
  tMax: number;
};

export type CrossCorrelation = {
  /** ms: how far b lags behind a at the best match (positive: b follows a). */
  lag: number;
  r: number;
  curve: { lag: number; r: number | null }[];
  step: number;
};

export type Correlation = {
  result: CrossCorrelation | null;
  at0: number | null;
  /** A and B on one grid, for the scatter. */
  xs: (number | null)[];
  ys: (number | null)[];
};
