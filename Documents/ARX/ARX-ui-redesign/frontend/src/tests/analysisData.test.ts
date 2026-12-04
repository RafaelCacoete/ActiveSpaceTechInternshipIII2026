import { describe, expect, it } from 'vitest';

import {
  DETAIL_BUCKETS,
  detailRequest,
  needsDetail,
  splice,
} from '@/utils/analysis/data';
import type { Window } from '@/utils/analysis/types';
import { recordingLabel, recordingsFor } from '@/utils/recordings';

// The analysis itself (events, summary, statistics) is the backend's now and
// is tested there (backend/analysis/analysis_test.go). This is what the page
// still does: put the zoomed window into the overview, and know when to ask.

const win = (over: Partial<Window>): Window => ({
  from: 0,
  to: 0,
  raw: false,
  bucketMs: 0,
  t: [],
  channels: {},
  ...over,
});

// An hour, thinned to a point every 2 s.
const overview = win({
  from: 0,
  to: 3_600_000,
  bucketMs: 2000,
  t: Array.from({ length: 1801 }, (_, i) => i * 2000),
  channels: { p: Array.from({ length: 1801 }, () => 1) },
});

describe('splicing the detail into the overview', () => {
  it('puts every frame of the window in place of the overview there', () => {
    const detail = win({
      from: 10_000,
      to: 12_000,
      raw: true,
      t: Array.from({ length: 201 }, (_, i) => 10_000 + i * 10),
      channels: { p: Array.from({ length: 201 }, () => 2) },
    });
    const { t, cols } = splice(overview, detail, ['p']);
    // The overview's frames at 10 s and 12 s are the detail's now.
    expect(t.length).toBe(1801 - 2 + 201);
    expect(t.slice(4, 6)).toEqual([8000, 10_000]);
    expect(t[205]).toBe(12_000);
    expect(t[206]).toBe(14_000);
    expect(cols[0][5]).toBe(2);
    expect(cols[0][206]).toBe(1);
    for (let i = 1; i < t.length; i++) expect(t[i]).toBeGreaterThan(t[i - 1]);
  });

  it('draws the overview alone while the detail lacks a channel', () => {
    const detail = win({ from: 0, to: 10, raw: true, t: [0], channels: {} });
    const { t, cols } = splice(overview, detail, ['p']);
    expect(t).toBe(overview.t);
    expect(cols[0]).toBe(overview.channels.p);
  });

  it('a channel the window does not have is a gap, not a zero', () => {
    const { cols } = splice(overview, null, ['nope']);
    expect(cols[0].every((v) => v === null)).toBe(true);
  });
});

describe('when to ask for detail', () => {
  it('not for the whole recording, which the overview already is', () => {
    expect(needsDetail(overview, null, 0, 3_600_000, ['p'])).toBe(false);
  });

  it('for a minute of it, and not again while the detail covers it', () => {
    expect(needsDetail(overview, null, 60_000, 120_000, ['p'])).toBe(true);
    const r = detailRequest(60_000, 120_000, 3_600_000);
    expect(r).toEqual({
      from: 30_000,
      to: 150_000,
      points: 2 * DETAIL_BUCKETS,
    });
    const held = win({
      from: r.from,
      to: r.to,
      bucketMs: (r.to - r.from) / r.points,
      channels: { p: [] },
    });
    // A small pan stays inside it; a channel added, or a deep zoom, does not.
    expect(needsDetail(overview, held, 70_000, 130_000, ['p'])).toBe(false);
    expect(needsDetail(overview, held, 70_000, 130_000, ['p', 'q'])).toBe(true);
    expect(needsDetail(overview, held, 90_000, 92_000, ['p'])).toBe(true);
  });

  it('never for a recording short enough to come whole', () => {
    const whole = win({ ...overview, raw: true, bucketMs: 0 });
    expect(needsDetail(whole, null, 1000, 2000, ['p'])).toBe(false);
  });
});

describe('recordingLabel', () => {
  it('reads the backend names as dates', () => {
    expect(recordingLabel('sim_07_11_2026_094913.arxlog')).toEqual({
      kind: 'Sim',
      when: '7 Nov 2026, 09:49:13',
    });
    expect(recordingLabel('log_28_10_2026_163026_csv.arxlog').kind).toBe('CSV');
    expect(recordingLabel('cortex_066_31_12_2025_230253.arxlog').kind).toBe(
      'SD card'
    );
    expect(recordingLabel('sim_06_11_2026_182810-1.arxlog').when).toBe(
      '6 Nov 2026, 18:28:10 #1'
    );
  });

  it('keeps any other name as it is', () => {
    expect(recordingLabel('demo_fill_and_launch.arxlog')).toEqual({
      kind: '',
      when: 'demo_fill_and_launch',
    });
  });
});

describe('recordingsFor', () => {
  const files = [
    'sim_07_11_2026_094913.arxlog',
    'log_28_10_2026_163026.arxlog',
  ];
  it('keeps the simulator runs to a sim tab', () => {
    expect(recordingsFor('sim', files)).toEqual([
      'sim_07_11_2026_094913.arxlog',
    ]);
    expect(recordingsFor('live', files)).toEqual([
      'log_28_10_2026_163026.arxlog',
    ]);
    expect(recordingsFor('replay', files)).toEqual(files);
  });
});
