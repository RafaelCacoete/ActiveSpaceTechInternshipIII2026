import type { Telemetry } from './models/telemetry';

/**
 * Whether cortex has answered on this stream at all. Until it has, the state
 * in telemetry is the empty default, which happens to be Idle: nothing may
 * claim Idle, closed valves or anything else from it (2026-11-07).
 */
export const cortexHeard = (t: Telemetry): boolean =>
  (t.statusSeq ?? 0) > 0 || (t.status.boards?.length ?? 0) > 0;

/** Cortex's state in words, or that there is none to tell. */
export const NO_DATA = 'No data';
