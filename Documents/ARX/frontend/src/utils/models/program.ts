import { MissionState } from './missionstate';

// Program mirrors programm_id_t in the firmware's lib/comms/comms.h.
//
// Sending one is a REQUEST: cortex turns the id into an event and its state
// machine decides whether that event is legal from where it already is. None
// is the absence of a program, not one that can be run.
export const Program = {
  FillN2: 1,
  PrePressurize: 2,
  FillN2O: 3,
  PostPressurize: 4,
} as const;

export type Program = (typeof Program)[keyof typeof Program];

export const ProgramNames: Record<Program, string> = {
  [Program.FillN2]: 'Fill N2',
  [Program.PrePressurize]: 'Pre Pressurize',
  [Program.FillN2O]: 'Fill N2O',
  [Program.PostPressurize]: 'Post Pressurize',
};

/** The state each program puts cortex into, for showing which one is running. */
export const ProgramState: Record<Program, MissionState> = {
  [Program.FillN2]: MissionState.FillN2,
  [Program.PrePressurize]: MissionState.PrePressurize,
  [Program.FillN2O]: MissionState.FillN2O,
  [Program.PostPressurize]: MissionState.PostPressurize,
};

/**
 * The band a program runs against, in the units an operator types: bar and
 * degrees C. The backend converts to the wire's centi-bar and deci-degC --
 * nothing in the frontend should ever hold a centi-bar.
 */
export type FillBand = {
  triggerP: number;
  targetP: number;
  triggerT: number;
  targetT: number;
};

// What the wire can carry at all, mirrored from FillExecCommand.Validate in the
// backend so the operator is told before the command is sent rather than after
// it is dropped. 655.35 bar is PRESSURE_NO_READING and may not be reached.
export const BAND_LIMITS = {
  minP: 0,
  maxP: 655.34,
  // The programs on the N2O tank: cortex's ox safety vents it at 52 bar
  // whatever the program asks (Alex, 2026-11-24). Fill N2 is not held to it.
  maxTankP: 52,
  minT: -3276.7,
  maxT: 3276.7,
} as const;

/**
 * Which of the four numbers each program actually reads, taken from cortex's
 * own next_substate (src/cortex/src/state_machine.cpp):
 *
 * - FILL_N2 compares n2_pressure against target_p and nothing else.
 * - PRE_PRESSURIZE and POST_PRESSURIZE use target_p and trigger_p on
 *   tank_bottom_pressure (the tank's one transducer); neither looks at a
 *   temperature.
 * - FILL_N2O is the only one that uses all four -- it gates on n2o_temp
 *   against target_t and trigger_t as well as the pressure band.
 *
 * Fields a program does not read are not shown and go on the wire as 0. The
 * payload is a fixed four numbers whatever the program, so there is nothing
 * to leave out; cortex simply never reads them.
 */
export const ProgramFields: Record<Program, readonly (keyof FillBand)[]> = {
  [Program.FillN2]: ['targetP'],
  [Program.PrePressurize]: ['triggerP', 'targetP'],
  [Program.FillN2O]: ['triggerP', 'targetP', 'triggerT', 'targetT'],
  [Program.PostPressurize]: ['triggerP', 'targetP'],
};

const FIELD_NAMES: Record<keyof FillBand, string> = {
  triggerP: 'Trigger pressure',
  targetP: 'Target pressure',
  triggerT: 'Trigger temperature',
  targetT: 'Target temperature',
};

/**
 * The reason a band cannot be sent, or null when it can.
 *
 * Only the fields the program reads are checked: an unused one is left empty
 * on purpose and must not block the run.
 */
export function bandError(program: Program, band: FillBand): string | null {
  const { minP, minT, maxT } = BAND_LIMITS;
  const maxP =
    program === Program.FillN2 ? BAND_LIMITS.maxP : BAND_LIMITS.maxTankP;

  for (const key of ProgramFields[program]) {
    const v = band[key];
    const isTemp = key === 'triggerT' || key === 'targetT';

    if (Number.isNaN(v)) return 'Enter the whole band before running';

    const [min, max, unit] = isTemp ? [minT, maxT, 'ºC'] : [minP, maxP, 'bar'];

    if (!Number.isFinite(v) || v < min || v > max) {
      return `${FIELD_NAMES[key]} must be between ${min} and ${max} ${unit}`;
    }
  }

  return null;
}

/** The band as it goes on the wire: unread fields are 0, not NaN. */
export function bandForWire(program: Program, band: FillBand): FillBand {
  const used = ProgramFields[program];

  return {
    triggerP: used.includes('triggerP') ? band.triggerP : 0,
    targetP: used.includes('targetP') ? band.targetP : 0,
    triggerT: used.includes('triggerT') ? band.triggerT : 0,
    targetT: used.includes('targetT') ? band.targetT : 0,
  };
}

export { FIELD_NAMES as FieldNames };

// Empty, not zero. The real bands come off the fill procedure and are the
// operator's to type; a field pre-filled with 0 is a number that could be sent
// by accident, and "0 bar" is a legal trigger. NaN renders as an empty box and
// bandError refuses it, so the run button stays disabled until all four have
// been entered.
const EMPTY: FillBand = {
  triggerP: Number.NaN,
  targetP: Number.NaN,
  triggerT: Number.NaN,
  targetT: Number.NaN,
};

export const DEFAULT_BANDS: Record<Program, FillBand> = {
  [Program.FillN2]: { ...EMPTY },
  [Program.PrePressurize]: { ...EMPTY },
  [Program.FillN2O]: { ...EMPTY },
  [Program.PostPressurize]: { ...EMPTY },
};
