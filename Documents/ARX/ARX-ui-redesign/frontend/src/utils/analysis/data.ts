import type { Correlation, Window, WindowStats } from './types';

/**
 * Buckets across the plots' window: about one per pixel of a wide plot, so
 * a thinned window draws exactly as every frame would. Zooming in until a
 * bucket would hold one frame gets every frame.
 */
export const DETAIL_BUCKETS = 1500;

/** Index of the first t at or after x (binary search). */
export function lowerBound(t: number[], x: number): number {
  let lo = 0;
  let hi = t.length;
  while (lo < hi) {
    const mid = (lo + hi) >> 1;
    if (t[mid] < x) lo = mid + 1;
    else hi = mid;
  }
  return lo;
}

const q = (file: string, p: Record<string, string | number>) =>
  new URLSearchParams({
    file,
    ...Object.fromEntries(Object.entries(p).map(([k, v]) => [k, String(v)])),
  });

async function getJson<T>(url: string, signal?: AbortSignal): Promise<T> {
  const r = await fetch(url, { signal });
  if (!r.ok) throw new Error((await r.text()) || r.statusText);
  return r.json();
}

/** Channels ids over [from, to] ms, in about `points` buckets. */
export function fetchWindow(
  file: string,
  from: number,
  to: number,
  points: number,
  ids: string[],
  signal?: AbortSignal
): Promise<Window> {
  const p = q(file, {
    from: Math.floor(from),
    to: Math.ceil(to),
    points,
    ids: ids.join(','),
  });
  return getJson(`/api/logs/window?${p}`, signal);
}

/** Each channel's statistics over [from, to], from every frame. */
export function fetchStats(
  file: string,
  from: number,
  to: number,
  ids: string[],
  signal?: AbortSignal
): Promise<Record<string, WindowStats | null>> {
  const p = q(file, {
    from: Math.floor(from),
    to: Math.ceil(to),
    ids: ids.join(','),
  });
  return getJson(`/api/logs/stats?${p}`, signal);
}

/** How a and b move together over [from, to], from every frame. */
export function fetchCorrelation(
  file: string,
  a: string,
  b: string,
  from: number,
  to: number,
  signal?: AbortSignal
): Promise<Correlation> {
  const p = q(file, {
    a,
    b,
    from: Math.floor(from),
    to: Math.ceil(to),
    maxLag: Math.round(Math.min(20000, (to - from) / 3)),
  });
  return getJson(`/api/logs/correlate?${p}`, signal);
}

/** Every frame of the channels over [from, to] as CSV, downloaded. */
export function downloadWindowCsv(
  file: string,
  ids: string[],
  from: number,
  to: number
) {
  const p = q(file, {
    from: Math.floor(from),
    to: Math.ceil(to),
    ids: ids.join(','),
    format: 'csv',
  });
  const a = document.createElement('a');
  a.href = `/api/logs/window?${p}`;
  a.click();
}

/**
 * What one plot draws: the overview, with the detail window put in its place
 * over the stretch it covers. Null when the detail lacks one of the plot's
 * channels (asked for before the channel was added): the overview alone then,
 * until the detail that has it arrives.
 */
export function splice(
  overview: Window,
  detail: Window | null,
  ids: string[]
): { t: number[]; cols: (number | null)[][] } {
  const col = (w: Window, id: string) =>
    w.channels[id] ?? new Array(w.t.length).fill(null);
  if (!detail || !ids.every((id) => id in detail.channels)) {
    return { t: overview.t, cols: ids.map((id) => col(overview, id)) };
  }
  const i0 = lowerBound(overview.t, detail.from);
  const i1 = lowerBound(overview.t, detail.to + 1);
  return {
    t: [...overview.t.slice(0, i0), ...detail.t, ...overview.t.slice(i1)],
    cols: ids.map((id) => {
      const o = col(overview, id);
      return [...o.slice(0, i0), ...col(detail, id), ...o.slice(i1)];
    }),
  };
}

/**
 * Whether the plots' window [a, b] of ids needs a window of its own: not
 * when the overview is already fine enough there, nor when the detail held
 * covers it, finely enough, with every channel.
 */
export function needsDetail(
  overview: Window,
  detail: Window | null,
  a: number,
  b: number,
  ids: string[]
): boolean {
  const fine = (b - a) / DETAIL_BUCKETS;
  if (overview.raw || overview.bucketMs <= fine) return false;
  if (!detail) return true;
  return !(
    detail.from <= a &&
    detail.to >= b &&
    (detail.raw || detail.bucketMs <= fine * 1.5) &&
    ids.every((id) => id in detail.channels)
  );
}

/**
 * The stretch and density to ask for, for [a, b]: half a window either side,
 * so a pan does not ask again at once, at the density the window needs.
 */
export function detailRequest(
  a: number,
  b: number,
  end: number
): { from: number; to: number; points: number } {
  const span = b - a;
  const from = Math.max(0, a - span / 2);
  const to = Math.min(end, b + span / 2);
  return {
    from,
    to,
    points: Math.max(1, Math.round(((to - from) / span) * DETAIL_BUCKETS)),
  };
}
