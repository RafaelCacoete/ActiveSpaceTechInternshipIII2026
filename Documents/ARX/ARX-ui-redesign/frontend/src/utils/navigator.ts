import { MissionState } from './models/missionstate';
import type { Navigator, Reading } from './models/telemetry';

/**
 * The navigator before cortex has said anything about it: every reading null
 * and every flag clear. Not a navigator reading zero -- one that has not
 * spoken.
 */
export function emptyNavigator(): Navigator {
  return {
    ageS: null,
    live: false,
    imuOk: false,
    baro1Ok: false,
    baro2Ok: false,
    gpsTalking: false,
    gpsFix: false,
    filterValid: false,
    tared: false,
    imu: {
      accelX: null,
      accelY: null,
      accelZ: null,
      gyroX: null,
      gyroY: null,
      gyroZ: null,
    },
    baro1: { pressure: null, temperature: null },
    baro2: { pressure: null, temperature: null },
    gps: {
      latitude: null,
      longitude: null,
      altitude: null,
      horizontalVelocity: null,
      satCount: null,
      hdop: null,
      time: null,
    },
    kalman: { altitude: null, velocityZ: null, accelerationZ: null },
    orientation: null,
  };
}

/**
 * Whether the page offers a tare. Cortex takes MAN_CMD_NAV_TARE only before
 * arming -- it re-zeroes the altitude and redefines "up" -- and NACKs it from
 * Armed on, so the button follows the same line.
 */
export function tareAllowed(state: MissionState): boolean {
  return state < MissionState.Armed;
}

/**
 * One line about the navigator, the most serious thing first: not heard,
 * gone quiet, no pad reference yet, no tare. `ok` only when none apply.
 */
export function navigatorStatus(nav: Navigator): {
  label: string;
  ok: boolean;
} {
  if (nav.ageS === null) return { label: 'never heard', ok: false };
  if (!nav.live) return { label: `quiet ${nav.ageS.toFixed(1)} s`, ok: false };
  if (!nav.filterValid) return { label: 'waiting for pad', ok: false };
  if (!nav.tared) return { label: 'not tared', ok: false };
  return { label: 'live', ok: true };
}

/** The GPS's unix time as a UTC clock, or a dash while it has none. */
export function gpsClock(t: Reading): string {
  if (t === null) return '—';
  return `${new Date(t * 1000).toISOString().slice(11, 19)} UTC`;
}
