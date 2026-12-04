// MissionState mirrors rocket_state_t in the firmware's lib/comms/comms.h, via
// backend/models/missionstate.
//
// Corrected 2026-09-20. The list here was the PREVIOUS firmware generation's
// (Filling, SafeIdle, Ready, Flight, ...) and agreed with the current one on
// nothing but Idle: the backend already sends the firmware's numbering, so
// every state the UI displayed was shifted -- a cortex in FillN2 (2) read as
// "Safe Idle", and Abort (1) read as "Filling".
//
// The flight states are contiguous and stay last, as they do in the firmware.
export const MissionState = {
  Idle: 0,
  Abort: 1,
  FillN2: 2,
  PrePressurize: 3,
  FillN2O: 4,
  PostPressurize: 5,
  Armed: 6,
  Ignition: 7,
  Launch: 8,
  Boost: 9,
  Coast: 10,
  DrogueDescent: 11,
  MainDescent: 12,
  Recovery: 13,
} as const;

export type MissionState = (typeof MissionState)[keyof typeof MissionState];

export const MissionStateNames: Record<MissionState, string> = {
  [MissionState.Idle]: 'Idle',
  [MissionState.Abort]: 'Abort',
  [MissionState.FillN2]: 'Fill N2',
  [MissionState.PrePressurize]: 'Pre Pressurize',
  [MissionState.FillN2O]: 'Fill N2O',
  [MissionState.PostPressurize]: 'Post Pressurize',
  [MissionState.Armed]: 'Armed',
  [MissionState.Ignition]: 'Ignition',
  [MissionState.Launch]: 'Launch',
  [MissionState.Boost]: 'Boost',
  [MissionState.Coast]: 'Coast',
  [MissionState.DrogueDescent]: 'Drogue Descent',
  [MissionState.MainDescent]: 'Main Descent',
  [MissionState.Recovery]: 'Recovery',
};

// Substate mirrors rocket_substate_t. The filling states run their program
// through these; everywhere else the substate is None.
export const Substate = {
  None: 0,
  Idle: 1,
  Vent: 2,
  FillCOPV: 3,
  Pressurize: 4,
  FillOx: 5,
  VentFillOx: 6,
} as const;

export type Substate = (typeof Substate)[keyof typeof Substate];

export const SubstateNames: Record<Substate, string> = {
  [Substate.None]: 'None',
  [Substate.Idle]: 'Idle',
  [Substate.Vent]: 'Vent',
  [Substate.FillCOPV]: 'Fill COPV',
  [Substate.Pressurize]: 'Pressurize',
  [Substate.FillOx]: 'Fill Ox',
  [Substate.VentFillOx]: 'Vent + Fill Ox',
};

/** A state name that is safe to render even if the wire carries a byte we do not know. */
export function stateName(s: MissionState): string {
  return MissionStateNames[s] ?? 'Unknown';
}

export function substateName(s: Substate): string {
  return SubstateNames[s] ?? 'Unknown';
}
