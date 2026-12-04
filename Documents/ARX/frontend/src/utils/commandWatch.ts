import { create } from 'zustand';

import type { Telemetry } from './models/telemetry';
import { useMissionControl } from './store';

/**
 * What became of the last command, for the bar at the foot of every new page.
 *
 * An ACK is not enough: cortex ACKs a program it then does not obey (Fill N2O
 * straight from Fill N2, say). So a command is watched until telemetry shows it
 * took effect, and said to have failed if it does not in time.
 */
export type CommandOutcome = {
  text: string;
  kind: 'pending' | 'ok' | 'error';
};

export const useCommandOutcome = create<{ last: CommandOutcome | null }>()(
  () => ({ last: null })
);

/** Long enough for a state change over the air link. */
export const STATE_WATCH_MS = 3000;
/** A servo valve takes seconds to travel. */
export const VALVE_WATCH_MS = 8000;

let cancel: (() => void) | null = null;

export function watchCommand(
  label: string,
  tookEffect: (t: Telemetry) => boolean,
  timeoutMs = STATE_WATCH_MS
) {
  cancel?.();
  const finish = (outcome: CommandOutcome) => {
    cancel?.();
    useCommandOutcome.setState({ last: outcome });
  };
  const unsubscribe = useMissionControl.subscribe((s) => {
    if (tookEffect(s.telemetry)) finish({ text: `${label}: done`, kind: 'ok' });
  });
  const timer = setTimeout(
    () =>
      finish({
        text: `${label}: no effect after ${timeoutMs / 1000} s`,
        kind: 'error',
      }),
    timeoutMs
  );
  cancel = () => {
    unsubscribe();
    clearTimeout(timer);
    cancel = null;
  };
  useCommandOutcome.setState({
    last: { text: `${label}: sent`, kind: 'pending' },
  });
}

/** A note with nothing to watch, like handing a valve back to its program. */
export function noteCommand(text: string) {
  cancel?.();
  useCommandOutcome.setState({ last: { text, kind: 'ok' } });
}

// What the backend reports as an error wins over any watch: it is the reason.
let lastError = 0;
useMissionControl.subscribe((s) => {
  const entry = s.log[s.log.length - 1];
  if (!entry || entry.timestamp === lastError) return;
  // The poll's own misses are the stale bar's to report, not a command's.
  if (entry.info.startsWith('[ERR]') && !/Status/.test(entry.info)) {
    lastError = entry.timestamp;
    cancel?.();
    useCommandOutcome.setState({
      last: { text: entry.info.replace(/^\[ERR\]:\s*/, ''), kind: 'error' },
    });
  }
});
