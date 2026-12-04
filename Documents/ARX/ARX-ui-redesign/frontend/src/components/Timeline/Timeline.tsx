import { useRef, useState } from 'react';

import { tPlus } from '@/components/AnalysisPlot/AnalysisPlot';
import { useAnalysis, viewRange } from '@/utils/analysis/store';
import { type MissionState, stateName } from '@/utils/models/missionstate';

import styles from './Timeline.module.scss';

const pct = (t: number, end: number) => `${(t / end) * 100}%`;

/**
 * The whole recording in one strip: the mission's phases, the commands sent,
 * and the window the plots are showing. Click a phase to zoom to it, drag
 * across the strip to pick a stretch.
 */
export default function Timeline() {
  const rec = useAnalysis((s) => s.rec);
  const events = useAnalysis((s) => s.events);
  const view = useAnalysis((s) => s.view);
  const setView = useAnalysis((s) => s.setView);
  const strip = useRef<HTMLDivElement>(null);
  const [drag, setDrag] = useState<{ a: number; b: number } | null>(null);

  if (!rec || rec.frames === 0) return null;
  const end = rec.endMs || 1;
  const tAt = (clientX: number) => {
    const r = strip.current?.getBoundingClientRect();
    if (!r) return 0;
    return Math.max(0, Math.min(end, ((clientX - r.left) / r.width) * end));
  };
  const [v0, v1] = viewRange(rec, view);
  const moved = drag && Math.abs(drag.b - drag.a) > end / 200;

  return (
    <div className={styles.timeline}>
      {/* biome-ignore lint/a11y/noStaticElementInteractions: a pointer gesture; the plots' zoom and the events list cover the keyboard */}
      <div
        ref={strip}
        className={styles.strip}
        onMouseDown={(e) => {
          const t = tAt(e.clientX);
          setDrag({ a: t, b: t });
        }}
        onMouseMove={(e) => drag && setDrag({ ...drag, b: tAt(e.clientX) })}
        onMouseUp={(e) => {
          if (drag && moved) {
            setView([Math.min(drag.a, drag.b), Math.max(drag.a, drag.b)]);
          } else {
            // A click: the phase under it.
            const t = tAt(e.clientX);
            const p = rec.phases.find((q) => t >= q.t0 && t <= q.t1);
            if (p) setView([p.t0, Math.max(p.t1, p.t0 + 1000)]);
          }
          setDrag(null);
        }}
        onMouseLeave={() => setDrag(null)}
      >
        {rec.phases.map((p, i) => (
          <div
            key={`${p.t0}-${p.state}`}
            className={`${styles.phase} ${i % 2 ? styles.odd : ''}`}
            style={{ left: pct(p.t0, end), width: pct(p.t1 - p.t0, end) }}
            title={`${stateName(p.state as MissionState)} · ${tPlus(p.t0)} to ${tPlus(p.t1)}`}
          >
            <span>{stateName(p.state as MissionState)}</span>
          </div>
        ))}
        {events
          .filter((e) => e.kind === 'command')
          .map((e) => (
            <div
              key={e.id}
              className={`${styles.command} ${e.severity === 'warning' ? styles.nack : ''}`}
              style={{ left: pct(e.t, end) }}
              title={`${tPlus(e.t, true)} ${e.title} · ${e.detail ?? ''}`}
            />
          ))}
        <div
          className={styles.brush}
          style={{
            left: pct(v0, end),
            width: pct(Math.max(v1 - v0, end / 500), end),
          }}
        />
        {drag && moved && (
          <div
            className={styles.dragging}
            style={{
              left: pct(Math.min(drag.a, drag.b), end),
              width: pct(Math.abs(drag.b - drag.a), end),
            }}
          />
        )}
      </div>
      <div className={styles.ticks}>
        <span>T+0:00</span>
        <span>{tPlus(end)}</span>
      </div>
    </div>
  );
}
