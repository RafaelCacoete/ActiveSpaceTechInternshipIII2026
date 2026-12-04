import { create } from 'zustand';

import { detailRequest, fetchWindow, needsDetail } from './data';
import type { AnalysisEvent, EventKind, Recording, Window } from './types';

export type Plot = { id: string; title: string; channels: string[] };

export type Note = { id: string; t: number; t2?: number; text: string };

/**
 * How far something long has got, for LoadBar: done of total bytes, total 0
 * when there is nothing to count against yet. A load says Decoding (the
 * backend reading the .arxlog and finding its events, silent until done),
 * then Downloading, then Preparing plots.
 */
export type LoadProgress = { label: string; done: number; total: number };

/** A view of the recording's time axis, ms. Null is the whole of it. */
export type View = [number, number] | null;

/** At most this many series on one plot: the categorical slots there are. */
export const MAX_PER_PLOT = 5;

/** How long the view must hold still before its detail is asked for. */
const DETAIL_SETTLE_MS = 120;

type AnalysisState = {
  file: string | null;
  rec: Recording | null;
  events: AnalysisEvent[];
  /**
   * The plots' window at the density it needs, when the overview is too
   * coarse there; null otherwise. The plots splice it into the overview.
   */
  detail: Window | null;
  detailLoading: boolean;
  loading: boolean;
  progress: LoadProgress | null;
  error: string | null;
  view: View;
  /** The moment under the cursor on any chart, ms, for the readouts. */
  cursor: number | null;
  selected: string | null;
  plots: Plot[];
  showKinds: Record<EventKind, boolean>;
  notes: Note[];

  load: (file: string) => Promise<void>;
  setView: (v: View) => void;
  setCursor: (t: number | null) => void;
  focus: (e: AnalysisEvent) => void;
  addPlot: (channel: string) => void;
  removePlot: (id: string) => void;
  toggleChannel: (plot: string, channel: string) => void;
  toggleKind: (k: EventKind) => void;
  addNote: (text: string) => void;
  removeNote: (id: string) => void;
};

const DEFAULT_PLOTS: Plot[] = [
  {
    id: 'p-tank',
    title: 'N2O tank pressure',
    channels: ['regOut', 'tankBottom'],
  },
  {
    id: 'p-probes',
    title: 'N2O tank temperatures',
    channels: ['probe1', 'probe2', 'probe3', 'probe4', 'probe5'],
  },
  { id: 'p-copv', title: 'N2 tank (COPV)', channels: ['copv'] },
  {
    id: 'p-supply',
    title: 'Supply lines',
    channels: ['n2Supply', 'n2oSupply', 'qd'],
  },
  { id: 'p-bottle', title: 'N2O bottle', channels: ['bottleWeight'] },
  { id: 'p-chamber', title: 'Chamber pressure', channels: ['chamber'] },
  {
    id: 'p-thrust',
    title: 'Thrust',
    channels: ['thrust1', 'thrust2', 'thrust3', 'thrust'],
  },
  { id: 'p-alt', title: 'Altitude', channels: ['altitude'] },
  { id: 'p-vz', title: 'Vertical velocity', channels: ['velocityZ'] },
];

/** The default plots, keeping only channels that say something. */
function defaultPlots(r: Recording): Plot[] {
  const live = new Set(r.channels.filter((c) => c.hasData).map((c) => c.id));
  return DEFAULT_PLOTS.map((p) => ({
    ...p,
    channels: p.channels.filter((c) => live.has(c)),
  })).filter((p) => p.channels.length > 0);
}

const ALL_KINDS: Record<EventKind, boolean> = {
  state: true,
  command: true,
  valve: true,
  response: true,
  dropout: true,
  note: true,
};

let seq = 0;

/**
 * Reads a response's body to the end, telling onBytes as it comes. The
 * browser hands over the body ungzipped, so X-Body-Length (the size before
 * gzip) is the total to count against.
 */
async function readCounting(
  r: Response,
  onBytes: (done: number, total: number) => void
): Promise<string> {
  const total = Number(r.headers.get('X-Body-Length')) || 0;
  if (!r.body) return r.text();
  const reader = r.body.getReader();
  const chunks: Uint8Array[] = [];
  let done = 0;
  for (;;) {
    const { done: end, value } = await reader.read();
    if (end) break;
    chunks.push(value);
    done += value.length;
    onBytes(done, total);
  }
  const all = new Uint8Array(done);
  let at = 0;
  for (const c of chunks) {
    all.set(c, at);
    at += c.length;
  }
  return new TextDecoder().decode(all);
}

async function fetchNotes(file: string): Promise<Note[]> {
  try {
    const r = await fetch(`/api/logs/notes?file=${encodeURIComponent(file)}`);
    return r.ok ? ((await r.json()) ?? []) : [];
  } catch {
    return [];
  }
}

function saveNotes(file: string, notes: Note[]) {
  fetch(`/api/logs/notes?file=${encodeURIComponent(file)}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(notes),
  }).catch(() => {});
}

// The detail being waited for: one timer while the view settles, one request
// in flight, each replaced by the next.
let detailTimer: ReturnType<typeof setTimeout> | undefined;
let detailAbort: AbortController | undefined;

/**
 * The analysis page's state, apart from the live store: a recording is
 * thousands of rows even thinned, and it must never ride along with 20 Hz
 * telemetry or be handed down as props (ARX CLAUDE.md, "The frozen tab").
 */
export const useAnalysis = create<AnalysisState>()((set, get) => {
  /** Ask for the plots' window at the density it needs, once it settles. */
  const scheduleDetail = () => {
    clearTimeout(detailTimer);
    detailTimer = setTimeout(refreshDetail, DETAIL_SETTLE_MS);
  };

  const refreshDetail = () => {
    const { rec, file, view, plots, detail } = get();
    if (!rec || !file) return;
    const ids = [...new Set(plots.flatMap((p) => p.channels))];
    const [a, b] = viewRange(rec, view);
    if (ids.length === 0 || !needsDetail(rec.overview, detail, a, b, ids)) {
      // The overview is fine enough: drop a detail for a window long gone,
      // which only costs memory and splicing.
      if (detail && (detail.to < a || detail.from > b || view === null)) {
        detailAbort?.abort();
        set({ detail: null, detailLoading: false });
      }
      return;
    }
    const { from, to, points } = detailRequest(a, b, rec.endMs);
    detailAbort?.abort();
    const ctl = new AbortController();
    detailAbort = ctl;
    set({ detailLoading: true });
    fetchWindow(file, from, to, points, ids, ctl.signal)
      .then((w) => {
        if (ctl.signal.aborted || get().file !== file) return;
        set({ detail: w, detailLoading: false });
      })
      .catch(() => {
        // Aborted for a newer one, or the backend went away: the overview
        // still draws, coarser.
        if (!ctl.signal.aborted) set({ detailLoading: false });
      });
  };

  return {
    file: null,
    rec: null,
    events: [],
    detail: null,
    detailLoading: false,
    loading: false,
    progress: null,
    error: null,
    view: null,
    cursor: null,
    selected: null,
    plots: [],
    showKinds: ALL_KINDS,
    notes: [],

    load: async (file) => {
      clearTimeout(detailTimer);
      detailAbort?.abort();
      set({
        file,
        loading: true,
        progress: { label: 'Decoding', done: 0, total: 0 },
        error: null,
        selected: null,
        view: null,
        detail: null,
        detailLoading: false,
      });
      try {
        const r = await fetch(
          `/api/logs/series?file=${encodeURIComponent(file)}`
        );
        if (!r.ok) throw new Error((await r.text()) || r.statusText);
        // A chunk is tens of kilobytes; a whole percent is enough to redraw on.
        let shown = -1;
        const text = await readCounting(r, (done, total) => {
          if (get().file !== file) return;
          const pct = total ? Math.floor((100 * done) / total) : -1;
          if (total && pct === shown) return;
          shown = pct;
          set({ progress: { label: 'Downloading', done, total } });
        });
        if (get().file !== file) return; // another one was picked meanwhile
        set({ progress: { label: 'Preparing plots', done: 0, total: 0 } });
        // Let the bar say so before the page goes busy parsing.
        await new Promise((ok) => setTimeout(ok, 0));
        const rec = JSON.parse(text) as Recording;
        const notes = await fetchNotes(file);
        if (get().file !== file) return;
        set({
          rec,
          events: rec.events,
          plots: defaultPlots(rec),
          notes,
          loading: false,
          progress: null,
        });
      } catch (e) {
        if (get().file === file) {
          set({
            loading: false,
            progress: null,
            error: e instanceof Error ? e.message : String(e),
          });
        }
      }
    },

    setView: (v) => {
      const r = get().rec;
      if (v && r) {
        const end = r.endMs;
        let [a, b] = v;
        // Never narrower than a quarter second, never off the recording.
        if (b - a < 250) b = a + 250;
        if (a < 0) [a, b] = [0, b - a];
        if (b > end) [a, b] = [Math.max(0, a - (b - end)), end];
        v = a <= 0 && b >= end ? null : [a, b];
      }
      const cur = get().view;
      if (cur === v || (cur && v && cur[0] === v[0] && cur[1] === v[1])) return;
      set({ view: v });
      scheduleDetail();
    },

    setCursor: (t) => {
      if (get().cursor !== t) set({ cursor: t });
    },

    focus: (e) => {
      const end = e.t2 ?? e.t;
      const span = Math.max(8000, (end - e.t) * 2);
      set({ selected: e.id });
      get().setView([e.t - span * 0.3, end + span * 0.7]);
    },

    addPlot: (channel) => {
      const c = get().rec?.channels.find((x) => x.id === channel);
      if (!c) return;
      seq++;
      set({
        plots: [
          ...get().plots,
          { id: `p-${seq}-${channel}`, title: c.label, channels: [channel] },
        ],
      });
      scheduleDetail();
    },

    removePlot: (id) => set({ plots: get().plots.filter((p) => p.id !== id) }),

    toggleChannel: (plot, channel) => {
      set({
        plots: get().plots.map((p) => {
          if (p.id !== plot) return p;
          if (p.channels.includes(channel)) {
            return { ...p, channels: p.channels.filter((c) => c !== channel) };
          }
          if (p.channels.length >= MAX_PER_PLOT) return p;
          return { ...p, channels: [...p.channels, channel] };
        }),
      });
      scheduleDetail();
    },

    toggleKind: (k) =>
      set({ showKinds: { ...get().showKinds, [k]: !get().showKinds[k] } }),

    addNote: (text) => {
      const { file, cursor, view, notes } = get();
      if (!file || !text.trim()) return;
      const t = cursor ?? view?.[0] ?? 0;
      const note: Note = {
        id: `n-${Date.now()}`,
        t,
        t2: cursor === null && view ? view[1] : undefined,
        text: text.trim(),
      };
      const next = [...notes, note].sort((a, b) => a.t - b.t);
      set({ notes: next });
      saveNotes(file, next);
    },

    removeNote: (id) => {
      const { file, notes } = get();
      const next = notes.filter((n) => n.id !== id);
      set({ notes: next });
      if (file) saveNotes(file, next);
    },
  };
});

/** The view as a concrete range: the whole recording when it is null. */
export function viewRange(r: Recording | null, v: View): [number, number] {
  if (v) return v;
  return [0, r ? r.endMs : 0];
}
