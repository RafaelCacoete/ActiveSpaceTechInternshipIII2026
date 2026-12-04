import { describe, expect, it } from 'vitest';

import { MissionState } from '@/utils/models/missionstate';
import type { Navigator } from '@/utils/models/telemetry';
import {
  emptyNavigator,
  navigatorStatus,
  tareAllowed,
} from '@/utils/navigator';

const live = (over: Partial<Navigator> = {}): Navigator => ({
  ...emptyNavigator(),
  ageS: 0,
  live: true,
  imuOk: true,
  baro1Ok: true,
  baro2Ok: true,
  gpsTalking: true,
  gpsFix: true,
  filterValid: true,
  tared: true,
  kalman: { altitude: 1234.56, velocityZ: -7.89, accelerationZ: 4.321 },
  ...over,
});

// A tare re-zeroes the altitude and redefines "up": fine on the pad, fatal in
// flight. Cortex refuses it from Armed on; the page does not offer it either.
describe('tareAllowed', () => {
  it('allows a tare on the ground before arming', () => {
    for (const s of [
      MissionState.Idle,
      MissionState.Abort,
      MissionState.FillN2,
      MissionState.PrePressurize,
      MissionState.FillN2O,
      MissionState.PostPressurize,
    ]) {
      expect(tareAllowed(s)).toBe(true);
    }
  });

  it('refuses a tare from Armed on', () => {
    for (const s of [
      MissionState.Armed,
      MissionState.Ignition,
      MissionState.Launch,
      MissionState.Boost,
      MissionState.Coast,
      MissionState.DrogueDescent,
      MissionState.MainDescent,
      MissionState.Recovery,
    ]) {
      expect(tareAllowed(s)).toBe(false);
    }
  });
});

// One line that says what to do about the navigator, most serious first.
describe('navigatorStatus', () => {
  it('says never for a navigator cortex has not heard', () => {
    expect(navigatorStatus(emptyNavigator()).label).toBe('never heard');
  });

  it('says how long a quiet navigator has been quiet', () => {
    expect(navigatorStatus(live({ ageS: 3.2, live: false })).label).toBe(
      'quiet 3.2 s'
    );
  });

  it('says it is waiting for the pad before the filter runs', () => {
    expect(navigatorStatus(live({ filterValid: false })).label).toBe(
      'waiting for pad'
    );
  });

  it('asks for a tare when it has none', () => {
    expect(navigatorStatus(live({ tared: false })).label).toBe('not tared');
  });

  it('is live when all of it is', () => {
    const s = navigatorStatus(live());
    expect(s.label).toBe('live');
    expect(s.ok).toBe(true);
  });
});
