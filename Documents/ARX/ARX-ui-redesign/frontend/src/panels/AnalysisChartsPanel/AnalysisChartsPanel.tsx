import { Download, Maximize2, ZoomIn, ZoomOut } from 'lucide-react';

import AnalysisPlot, {
  SLOTS,
  tPlus,
} from '@/components/AnalysisPlot/AnalysisPlot';
import LoadBar from '@/components/LoadBar';
import Timeline from '@/components/Timeline';
import Button from '@/elements/Button';
import Select from '@/elements/Select';
import { downloadWindowCsv } from '@/utils/analysis/data';
import {
  MAX_PER_PLOT,
  type Plot,
  useAnalysis,
  viewRange,
} from '@/utils/analysis/store';

import styles from './AnalysisChartsPanel.module.scss';

/** The channels a plot can take: the same unit as it already has. */
function PlotChannels({ plot }: { plot: Plot }) {
  const rec = useAnalysis((s) => s.rec);
  const toggle = useAnalysis((s) => s.toggleChannel);
  if (!rec) return null;
  const unit = rec.channels.find((c) => c.id === plot.channels[0])?.unit;
  const same = rec.channels.filter((c) => c.unit === unit && c.hasData);
  return (
    <div className={styles.chips}>
      {same.map((c) => {
        const at = plot.channels.indexOf(c.id);
        const on = at >= 0;
        return (
          <button
            key={c.id}
            type="button"
            className={`${styles.chip} ${on ? styles.on : ''}`}
            disabled={!on && plot.channels.length >= MAX_PER_PLOT}
            onClick={() => toggle(plot.id, c.id)}
            title={on ? 'Take it off this plot' : 'Put it on this plot'}
          >
            {on && (
              <span
                className={styles.swatch}
                style={{ background: SLOTS[at] }}
              />
            )}
            {c.label}
          </button>
        );
      })}
    </div>
  );
}

const span = (ms: number) =>
  ms < 1000 ? `${Math.round(ms)} ms` : `${(ms / 1000).toFixed(1)} s`;

/**
 * How fine the plots are where they look: every frame, or one bucket per
 * so many ms while the detail is coming or the window is wide.
 */
function Resolution() {
  const rec = useAnalysis((s) => s.rec);
  const detail = useAnalysis((s) => s.detail);
  const busy = useAnalysis((s) => s.detailLoading);
  const view = useAnalysis((s) => s.view);
  if (!rec) return null;
  const [a, b] = viewRange(rec, view);
  const w =
    detail && detail.from <= a && detail.to >= b ? detail : rec.overview;
  const text = w.raw
    ? `every frame · ${rec.rateHz} Hz`
    : `thinned · ${span(w.bucketMs)} per point`;
  return (
    <span
      className={styles.resolution}
      title="Zoom in for more: the backend sends the window you look at, at the density it needs, down to every frame. Thinned keeps each stretch's lowest and highest reading, so no peak is lost."
    >
      {text}
      {busy && ' · loading detail…'}
    </span>
  );
}

/**
 * The recording's channels against time, every plot on one shared view and
 * cursor. Phases shade the background; commands (cyan, red when refused),
 * valve moves (dashed) and notes (violet) are drawn across every plot, so a
 * pressure moving can be read against what made it move.
 */
export default function AnalysisChartsPanel() {
  const rec = useAnalysis((s) => s.rec);
  const file = useAnalysis((s) => s.file);
  const loading = useAnalysis((s) => s.loading);
  const progress = useAnalysis((s) => s.progress);
  const error = useAnalysis((s) => s.error);
  const plots = useAnalysis((s) => s.plots);
  const view = useAnalysis((s) => s.view);
  const setView = useAnalysis((s) => s.setView);
  const addPlot = useAnalysis((s) => s.addPlot);

  if (!file) {
    return (
      <div className={styles.empty}>
        Pick a recording to analyse. The plots show all of it, and every frame
        of wherever you zoom.
      </div>
    );
  }
  if (loading)
    return (
      <div className={`${styles.empty} ${styles.loading}`}>
        <span>{file}</span>
        <LoadBar progress={progress} />
      </div>
    );
  if (error)
    return (
      <div className={styles.empty}>
        Could not load {file}: {error}
      </div>
    );
  if (!rec) return null;

  const [a, b] = viewRange(rec, view);
  const zoom = (k: number) => {
    const mid = (a + b) / 2;
    setView([mid - ((b - a) / 2) * k, mid + ((b - a) / 2) * k]);
  };
  const onPlots = [...new Set(plots.flatMap((p) => p.channels))];

  return (
    <div className={styles.panel}>
      <div className={styles.toolbar}>
        <span className={styles.window}>
          {tPlus(a, true)} – {tPlus(b, true)} · {((b - a) / 1000).toFixed(1)} s
        </span>
        <Button
          variant="ghost"
          size="icon"
          onClick={() => zoom(0.5)}
          title="Zoom in"
        >
          <ZoomIn />
        </Button>
        <Button
          variant="ghost"
          size="icon"
          onClick={() => zoom(2)}
          title="Zoom out"
        >
          <ZoomOut />
        </Button>
        <Button
          variant="ghost"
          size="icon"
          onClick={() => setView(null)}
          title="The whole recording"
        >
          <Maximize2 />
        </Button>
        <Select
          label="Add plot"
          value=""
          placeholder="Pick a channel"
          onValueChange={(v) => v && addPlot(v)}
          className={styles.add}
        >
          {rec.channels
            .filter((c) => c.hasData)
            .map((c) => (
              <Select.Item key={c.id} value={c.id}>
                {c.group} · {c.label}
              </Select.Item>
            ))}
        </Select>
        <Button
          variant="ghost"
          size="icon"
          onClick={() => downloadWindowCsv(rec.file, onPlots, a, b)}
          title="Every frame of the plotted channels over this window, as CSV"
        >
          <Download />
        </Button>
      </div>
      <div className={styles.hintRow}>
        <p className={styles.hint}>
          Drag to zoom · wheel to zoom about the cursor · shift-drag to pan ·
          double-click for all of it
        </p>
        <Resolution />
      </div>
      <Timeline />
      <div className={styles.plots}>
        {plots.map((p) => (
          <div key={p.id}>
            <AnalysisPlot plot={p} />
            <PlotChannels plot={p} />
          </div>
        ))}
      </div>
    </div>
  );
}
