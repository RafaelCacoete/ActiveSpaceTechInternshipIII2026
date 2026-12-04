import { MissionState } from '@/utils/models/missionstate';
import type { Telemetry } from '@/utils/models/telemetry';
import { type ValveID, ValveState } from '@/utils/models/valve';

import type { Ctx } from './types';

/** A valve's state as the operator's screens show it. */
export function valve(t: Telemetry, id: ValveID): number {
  const s = t.status;
  switch (id) {
    case 0:
      return s.hydraUf.pressurizingValve;
    case 1:
      return s.hydraUf.ventValve;
    case 2:
      return s.hydraLf.abortValve;
    case 3:
      return s.hydraLf.mainValve;
    case 4:
      return s.hydraFs.n2o.fillValve;
    case 5:
      return s.hydraFs.n2o.purgeValve;
    case 6:
      return s.hydraFs.n2.fillValve;
    case 7:
      return s.hydraFs.n2.purgeValve;
    case 8:
      return s.hydraFs.quickDc.n2oValve;
    case 9:
      return s.hydraFs.quickDc.n2Valve;
  }
  return ValveState.Unknown;
}

export const isOpen = (c: Ctx, id: ValveID) =>
  valve(c.t, id) === ValveState.Opened;
export const isClosed = (c: Ctx, id: ValveID) =>
  valve(c.t, id) === ValveState.Closed;
export const state = (c: Ctx) => c.t.status.obc.state;
export const substate = (c: Ctx) => c.t.status.obc.substate;
export const inState = (c: Ctx, s: MissionState) => state(c) === s;
// The tank's one transducer is PI-LF at the bottom; PI-UF is the regulator
// outlet, above the pressurizing valve, and not the tank (2026-10-22).
export const tank = (c: Ctx) => c.t.status.hydraLf.tankBottomPressure ?? 0;
export const copv = (c: Ctx) => c.t.status.hydraUf.copvPressure ?? 0;
export const sent = (c: Ctx, text: string) =>
  c.log.some((l) => l.toLowerCase().includes(text.toLowerCase()));
export const happened = (c: Ctx, kind: string, text = '') =>
  (c.sim.events ?? []).some((e) => e.kind === kind && e.text.includes(text));
export { MissionState };
