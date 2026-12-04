import { create } from 'zustand';

import { useMissionControl } from './store';

/** Cortex's ox safety band on PI-LF (OX_SAFETY_TRIGGER_P, OX_SAFETY_TARGET_P). */
export const OX_SAFETY_TRIGGER_BAR = 52;
export const OX_SAFETY_RELEASE_BAR = 50;

/**
 * The same hysteresis cortex runs. Cortex does not report its latch, so this is
 * worked out from the same reading: it can only say why the vent is open, not
 * that the vent is open because of it for certain.
 */
export function nextOxSafety(latched: boolean, bar: number | null): boolean {
  if (bar === null) return latched;
  if (bar >= OX_SAFETY_TRIGGER_BAR) return true;
  return bar <= OX_SAFETY_RELEASE_BAR ? false : latched;
}

export const useOxSafety = create<{ latched: boolean }>()(() => ({
  latched: false,
}));

useMissionControl.subscribe((s) => {
  const { latched } = useOxSafety.getState();
  const next = nextOxSafety(
    latched,
    s.telemetry.status.hydraLf.tankBottomPressure
  );
  if (next !== latched) useOxSafety.setState({ latched: next });
});
