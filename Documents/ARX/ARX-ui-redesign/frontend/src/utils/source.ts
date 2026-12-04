import { createContext, useContext, useEffect, useState } from 'react';

import type { Sample } from './history';
import { MODE, type Mode } from './mode';
import type { Telemetry } from './models/telemetry';
import { useMissionControl, type View } from './store';

/**
 * Which world a page draws. Each tab is one (utils/mode): the store holds only
 * that tab's stream, so every hook below reads the same place whatever the
 * mode. The context is kept for what must behave differently -- a recorded
 * valve commands nothing -- and defaults to the tab's mode, so a test can
 * still put a component under another one.
 */
export type Source = Mode;

const SourceContext = createContext<Source>(MODE);

export const TelemetrySource = SourceContext.Provider;

export const useSource = (): Source => useContext(SourceContext);

/** This tab's view, from outside React (a render loop, say). */
export function viewOf(): View {
  const s = useMissionControl.getState();
  return { telemetry: s.telemetry, history: s.history, log: s.log };
}

export function useTelemetry<T>(select: (t: Telemetry) => T): T {
  return useMissionControl((s) => select(s.telemetry));
}

export function useHistory(): Sample[] {
  return useMissionControl((s) => s.history);
}

/**
 * How often a chart redraws. Ten minutes across a few hundred pixels is
 * about two seconds a pixel, so a frame at 20 Hz moves a line by a thirtieth
 * of one: redrawing every chart on every frame bought nothing and cost the
 * whole frame budget once the history was full. The page then fell behind
 * the socket, the frames it had not handled piled up in memory, and after an
 * hour the tab froze at 8 GB (2026-10-05).
 */
export const CHART_REDRAW_MS = 250;

/** The history, as the charts draw it: at most once per CHART_REDRAW_MS. */
export function useChartHistory(): Sample[] {
  const [history, setHistory] = useState(() => viewOf().history);

  useEffect(() => {
    const pick = () => viewOf().history;
    let timer: ReturnType<typeof setTimeout> | null = null;

    setHistory(pick());

    const unsubscribe = useMissionControl.subscribe(() => {
      if (timer) return;
      timer = setTimeout(() => {
        timer = null;
        setHistory(pick());
      }, CHART_REDRAW_MS);
    });

    return () => {
      unsubscribe();
      if (timer) clearTimeout(timer);
    };
  }, []);

  return history;
}

export function useCommandLog(): View['log'] {
  return useMissionControl((s) => s.log);
}
