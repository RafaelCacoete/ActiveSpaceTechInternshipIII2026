import { describe, expect, it } from 'vitest';

import {
  BAND_LIMITS,
  bandError,
  bandForWire,
  DEFAULT_BANDS,
  Program,
  ProgramFields,
} from '@/utils/models/program';

// DEFAULT_BANDS is empty (NaN) on purpose, so a usable band is spelled out.
const band = () => ({
  triggerP: 10,
  targetP: 45,
  triggerT: -10,
  targetT: 25,
});

describe('bandError', () => {
  it('accepts a plain band', () => {
    expect(bandError(Program.FillN2O, band())).toBeNull();
  });

  // Empty fields, not zeros: a band that has not been typed cannot be run.
  it('refuses the empty default', () => {
    expect(
      bandError(Program.FillN2, DEFAULT_BANDS[Program.FillN2])
    ).not.toBeNull();
  });

  // The limits exist because the wire cannot carry more: a pressure past
  // 655.34 bar wraps into a different, plausible number rather than clamping,
  // and 655.35 is PRESSURE_NO_READING.
  it('rejects a pressure past what the wire carries', () => {
    expect(
      bandError(Program.FillN2O, {
        ...band(),
        targetP: BAND_LIMITS.maxP + 0.01,
      })
    ).not.toBeNull();
  });

  // Ox safety vents the N2O tank at 52 bar; Fill N2 is the N2 tank's.
  it('holds the tank programs to 52 bar, and not Fill N2', () => {
    for (const p of [
      Program.PrePressurize,
      Program.FillN2O,
      Program.PostPressurize,
    ]) {
      expect(bandError(p, { ...band(), triggerP: 52, targetP: 52 })).toBeNull();
      expect(bandError(p, { ...band(), triggerP: 52.01 })).not.toBeNull();
      expect(bandError(p, { ...band(), targetP: 52.01 })).not.toBeNull();
    }
    expect(bandError(Program.FillN2, { ...band(), targetP: 200 })).toBeNull();
  });

  it('rejects a negative pressure', () => {
    expect(
      bandError(Program.FillN2O, { ...band(), triggerP: -0.01 })
    ).not.toBeNull();
  });

  it('rejects a temperature past int16 deci-degC', () => {
    expect(
      bandError(Program.FillN2O, { ...band(), targetT: BAND_LIMITS.maxT + 1 })
    ).not.toBeNull();
  });

  // An empty input box is NaN, not 0. Sending it would encode as garbage.
  it('rejects an empty field', () => {
    expect(
      bandError(Program.FillN2O, { ...band(), triggerT: Number.NaN })
    ).not.toBeNull();
  });

  // Whether a band makes physical sense is cortex's business, not the UI's.
  it('accepts an inverted band', () => {
    expect(
      bandError(Program.FillN2O, { ...band(), triggerP: 45, targetP: 10 })
    ).toBeNull();
  });
});

// Cortex reads a different set of numbers per program (its next_substate is
// the source): Fill N2 looks only at target_p, the pressurisations at the
// pressure band, and only the ox fill at the temperatures too.
describe('per-program fields', () => {
  it('asks Fill N2 for a target pressure alone', () => {
    expect(ProgramFields[Program.FillN2]).toEqual(['targetP']);
  });

  it('asks the pressurisations for the pressure band and no temperature', () => {
    for (const p of [Program.PrePressurize, Program.PostPressurize]) {
      expect(ProgramFields[p]).toEqual(['triggerP', 'targetP']);
    }
  });

  it('asks the ox fill for all four', () => {
    expect(ProgramFields[Program.FillN2O]).toHaveLength(4);
  });

  // A field the program never reads must not hold the run up.
  it('ignores the fields a program does not use', () => {
    const onlyTarget = {
      triggerP: Number.NaN,
      targetP: 45,
      triggerT: Number.NaN,
      targetT: Number.NaN,
    };

    expect(bandError(Program.FillN2, onlyTarget)).toBeNull();
    expect(bandError(Program.FillN2O, onlyTarget)).not.toBeNull();
  });

  // The payload is a fixed four numbers, so an unused one goes out as 0
  // rather than as a NaN that would encode as garbage.
  it('sends an unused field as zero, never NaN', () => {
    const wire = bandForWire(Program.FillN2, {
      triggerP: Number.NaN,
      targetP: 45,
      triggerT: Number.NaN,
      targetT: Number.NaN,
    });

    expect(wire).toEqual({
      triggerP: 0,
      targetP: 45,
      triggerT: 0,
      targetT: 0,
    });
  });
});
