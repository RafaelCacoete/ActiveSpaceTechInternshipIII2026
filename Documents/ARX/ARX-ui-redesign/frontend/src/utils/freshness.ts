import { useEffect, useState } from 'react';

import { MODE } from './mode';
import { useMissionControl } from './store';

/**
 * Past this with no STATUS answer the readings are old. Cortex is polled at
 * 20 Hz, and the longest a poll waits is a FIRE's second.
 */
export const STALE_AFTER_S = 1.5;

export const staleSeconds = (quietMs: number): number | null =>
  quietMs / 1000 > STALE_AFTER_S ? quietMs / 1000 : null;

/**
 * Seconds since cortex last answered, once that is long enough to matter, else
 * null. Telemetry keeps arriving with the last status when cortex goes quiet, so
 * this watches the count of answers, on this page's clock. A recording has no
 * link to lose.
 */
export function useStaleSeconds(): number | null {
  const [stale, setStale] = useState<number | null>(null);

  useEffect(() => {
    if (MODE === 'replay') return;
    let seq = useMissionControl.getState().telemetry.statusSeq;
    let changed = performance.now();
    const id = window.setInterval(() => {
      const now = useMissionControl.getState().telemetry.statusSeq;
      if (now !== seq) {
        seq = now;
        changed = performance.now();
      }
      // Before the first answer there is nothing to be old: "No data" says so.
      setStale(seq ? staleSeconds(performance.now() - changed) : null);
    }, 500);
    return () => window.clearInterval(id);
  }, []);

  return stale;
}
