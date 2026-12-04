import type { LoadProgress } from '@/utils/analysis/store';

import styles from './LoadBar.module.scss';

const MB = 1024 * 1024;

function label(p: LoadProgress, pct: number | null): string {
  if (!p.done && !p.total) return p.label;
  const got = (p.done / MB).toFixed(1);
  if (pct === null) return `${p.label} ${got} MB`;
  return `${p.label} ${got} / ${(p.total / MB).toFixed(1)} MB · ${Math.floor(pct)}%`;
}

/**
 * How far something long has got: a load of a recording, an import. With a
 * total it fills; without one it sweeps, so a stage with nothing to count
 * still shows it is working. Compact is the bare bar, for the edge of a row;
 * wide spans its container instead of sitting centred.
 */
export default function LoadBar({
  progress: p,
  compact = false,
  wide = false,
}: {
  progress: LoadProgress | null;
  compact?: boolean;
  wide?: boolean;
}) {
  if (!p) return null;
  const pct = p.total > 0 ? Math.min(100, (100 * p.done) / p.total) : null;
  const text = label(p, pct);
  return (
    <div
      className={`${styles.loadBar} ${compact || wide ? styles.full : ''}`}
      role="progressbar"
      aria-label={text}
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={pct === null ? undefined : Math.round(pct)}
    >
      <div className={styles.track}>
        <div
          className={pct === null ? styles.sweep : styles.fill}
          style={pct === null ? undefined : { width: `${pct}%` }}
        />
      </div>
      {!compact && <span className={styles.label}>{text}</span>}
    </div>
  );
}
