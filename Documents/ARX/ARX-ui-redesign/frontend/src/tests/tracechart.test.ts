import { describe, expect, it } from 'vitest';

import { SHRINK_AFTER, settle, steady } from '@/pages/console/TraceChart';

describe('steady y range', () => {
  it('holds still while noise moves the min and max', () => {
    let r = steady(19.9, 21.1, null);
    const first = r;
    // 0.05 bar of noise on a quiet 20 bar hold, frame after frame.
    for (let i = 0; i < 200; i++) {
      const n = Math.sin(i * 1.7) * 0.05;
      r = steady(19.95 + n, 21.05 - n, r);
      expect(r).toBe(first);
    }
  });

  it('snaps to whole ticks and contains the data', () => {
    const r = steady(19.93, 21.07, null);
    expect(r.lo).toBeLessThan(19.93);
    expect(r.hi).toBeGreaterThan(21.07);
    expect(Number.isInteger(Math.round(r.lo * 1e6) / 1e5)).toBe(true);
  });

  it('grows when the data leaves the range, and shrinks when it is far smaller', () => {
    const r = steady(19, 21, null);
    expect(steady(19, 25, r).hi).toBeGreaterThanOrEqual(25);
    expect(steady(19.9, 20.1, r)).not.toBe(r);
  });
});

describe('settle', () => {
  // The leak test's chart flipped between 0-200 and 35-50 bar as the sample
  // from before the hold slipped in and out of its window (Alex, 2026-11-10).
  it('does not flip when one spike comes and goes', () => {
    let st = settle(0, 160, null, 0);
    const wide = st.range;
    for (let i = 0; i < 40; i++) {
      st =
        i % 3 === 0
          ? settle(37, 160, st.range, st.pending)
          : settle(37, 46, st.range, st.pending);
      expect(st.range).toEqual(wide);
    }
  });

  it('shrinks once the smaller range has held for a while', () => {
    let st = settle(0, 160, null, 0);
    for (let i = 0; i < SHRINK_AFTER; i++)
      st = settle(37, 46, st.range, st.pending);
    expect(st.range.hi).toBeLessThan(100);
    expect(st.range.lo).toBeGreaterThan(20);
  });

  it('grows at once', () => {
    const st = settle(37, 46, null, 0);
    const grown = settle(37, 160, st.range, 0);
    expect(grown.range.hi).toBeGreaterThanOrEqual(160);
    expect(grown.pending).toBe(0);
  });
});
