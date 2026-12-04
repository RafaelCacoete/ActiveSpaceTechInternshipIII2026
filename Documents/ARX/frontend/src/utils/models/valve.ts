// ValveOverride mirrors valve_override_t in the firmware's lib/comms/comms.h.
//
// This is what an update_valve command carries. It is NOT ValveState below:
// ValveState is what telemetry reports (including the transient Opening /
// Closing the UI invents while waiting for an ack), while ValveOverride is who
// is driving the valve. Auto hands it back to the fill program and had no wire
// representation at all before 2026-09-14 -- seizing a valve used to be one-way.
export const ValveOverride = {
  Auto: 0,
  Open: 1,
  Closed: 2,
} as const;

export type ValveOverride = (typeof ValveOverride)[keyof typeof ValveOverride];

export const ValveOverrideNames: Record<ValveOverride, string> = {
  [ValveOverride.Auto]: 'Auto',
  [ValveOverride.Open]: 'Open',
  [ValveOverride.Closed]: 'Closed',
};

export const ValveState = {
  Closed: 0,
  Opened: 1,
  Closing: 2,
  Opening: 3,
  ClosingNotAcked: 4,
  OpeningNotAcked: 5,
  Unknown: 6,
} as const;

export type ValveState = (typeof ValveState)[keyof typeof ValveState];

export const ValveStateNames: Record<ValveState, string> = {
  [ValveState.Closed]: 'Closed',
  [ValveState.Opened]: 'Opened',
  [ValveState.Closing]: 'Closing',
  [ValveState.Opening]: 'Opening',
  [ValveState.ClosingNotAcked]: 'Closing Not Acked',
  [ValveState.OpeningNotAcked]: 'Opening Not Acked',
  [ValveState.Unknown]: 'Unknown',
};

export const ValveID = {
  Pressurizing: 0,
  Vent: 1,
  Abort: 2,
  Main: 3,
  N2OFill: 4,
  N2OPurge: 5,
  N2Fill: 6,
  N2Purge: 7,
  N2OQuickDc: 8,
  N2QuickDc: 9,
} as const;

export type ValveID = (typeof ValveID)[keyof typeof ValveID];

export const ValveNames: Record<ValveID, string> = {
  [ValveID.Pressurizing]: 'Pressurizing',
  [ValveID.Vent]: 'Vent',
  [ValveID.Abort]: 'Abort',
  [ValveID.Main]: 'Main',
  [ValveID.N2OFill]: 'N2O Fill',
  [ValveID.N2OPurge]: 'N2O Purge',
  [ValveID.N2Fill]: 'N2 Fill',
  [ValveID.N2Purge]: 'N2 Purge',
  [ValveID.N2OQuickDc]: 'N2O Quick Disconnect',
  [ValveID.N2QuickDc]: 'N2 Quick Disconnect',
};
