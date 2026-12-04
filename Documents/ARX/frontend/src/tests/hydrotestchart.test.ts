import { describe, expect, it } from 'vitest';

import { perSecond } from '@/pages/console/HydroTestPage';

describe('leak test chart bins', () => {
  // Cut from "now", each redraw regrouped the readings and the line shivered
  // (Alex, 2026-11-10). Bins on the clock keep their readings.
  it('keeps each bin the same as time moves on', () => {
    const samples = Array.from({ length: 200 }, (_, i) => ({
      t: 1_000_000 + i * 50,
      v: Math.sin(i),
    }));
    const at = (endMs: number) =>
      perSecond(
        samples.filter((s) => s.t <= endMs),
        (ms) => 120 - (endMs - ms) / 1000
      ).map((p) => p.v);
    const a = at(1_000_000 + 150 * 50);
    const b = at(1_000_000 + 163 * 50);
    // Every whole second bin of the earlier frame is unchanged in the later.
    expect(b.slice(0, a.length - 1)).toEqual(a.slice(0, -1));
  });
});
