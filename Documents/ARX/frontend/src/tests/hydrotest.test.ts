import { describe, expect, it } from 'vitest';

import {
  fitAt,
  fmtRate,
  type HoldFit,
  resultLabel,
  type SectionReport,
} from '@/utils/models/hydrotest';
import { parseTheme } from '@/utils/theme';

const section = (over: Partial<SectionReport> = {}): SectionReport => ({
  id: 'tank',
  name: 'N2O tank',
  sensor: 'PI-LF',
  pressure: 40,
  status: 'measured',
  finding: 'loss',
  valves: [],
  manualValves: null,
  heldS: 60,
  dropBar: 1,
  fit: null,
  settledAtS: 0,
  tempCorrectedBarS: null,
  ...over,
});

describe('fmtRate', () => {
  it('shows enough decimals for a small rate, with a real minus sign', () => {
    expect(fmtRate(-0.0138)).toBe('−0.0138');
    expect(fmtRate(-0.00017)).toBe('−0.00017');
    expect(fmtRate(0.002)).toBe('+0.0020');
  });

  it('shows no sign on a rate that rounds to zero, and a dash for none', () => {
    expect(fmtRate(0.000001)).toBe('0.00000');
    expect(fmtRate(null)).toBe('—');
  });
});

describe('resultLabel', () => {
  it('reports what was measured and never judges it', () => {
    expect(resultLabel(section())).toBe('Losing over 1 bar / 10 min');
    expect(resultLabel(section({ finding: 'stable' }))).toBe(
      'Under 1 bar / 10 min'
    );
    expect(resultLabel(section({ finding: 'rise' }))).toBe(
      'Rising over 1 bar / 10 min'
    );
    expect(resultLabel(section({ status: 'settling' }))).toBe('Settling');
  });

  // An open bottle feeds the line, so "no loss" would be false reassurance.
  it('gives no result until the hand valve is confirmed shut', () => {
    const line = section({
      finding: 'stable',
      manualValves: ['N2 bottle hand valve'],
    });
    expect(resultLabel(line)).toBe('Confirm hand valve');
    expect(resultLabel(line, ['N2 bottle hand valve'])).toBe(
      'Under 1 bar / 10 min'
    );
  });
});

describe('fitAt', () => {
  const fit: HoldFit = {
    c: 40,
    a: 2,
    tauS: 10,
    rateBarS: -0.1,
    sigmaBarS: 0.001,
    fromS: 0,
    curvBarS2: 0,
    curvSigmaBarS2: 0,
    settling: false,
  };

  it('evaluates the settling term and the rate', () => {
    expect(fitAt(fit, 0)).toBeCloseTo(42);
    expect(fitAt(fit, 10)).toBeCloseTo(40 + 2 * Math.exp(-1) - 1);
  });

  it('is a straight line with no settling', () => {
    expect(fitAt({ ...fit, tauS: 0 }, 10)).toBeCloseTo(39);
  });
});

describe('parseTheme', () => {
  it('keeps a known theme and falls back to dark otherwise', () => {
    expect(parseTheme('aero')).toBe('aero');
    expect(parseTheme('crt')).toBe('crt');
    expect(parseTheme('light')).toBe('light');
    expect(parseTheme('solarized')).toBe('dark');
    expect(parseTheme(null)).toBe('dark');
  });
});
