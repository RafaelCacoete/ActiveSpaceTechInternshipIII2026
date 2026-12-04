import { ExternalLink } from 'lucide-react';
import { useState } from 'react';

import { tPlus } from '@/components/AnalysisPlot/AnalysisPlot';
import Button from '@/elements/Button';
import { useAnalysis } from '@/utils/analysis/store';
import type { AnalysisEvent, EventKind } from '@/utils/analysis/types';
import { openReplayTab } from '@/utils/recordings';

import styles from './EventsPanel.module.scss';

const KINDS: { kind: EventKind; label: string }[] = [
  { kind: 'response', label: 'Responses' },
  { kind: 'command', label: 'Commands' },
  { kind: 'valve', label: 'Valves' },
  { kind: 'state', label: 'States' },
  { kind: 'dropout', label: 'Dropouts' },
  { kind: 'note', label: 'Notes' },
];

/**
 * What happened, found in the recording: every state change, every command
 * and its answer, every valve the feedback saw move -- and, under each move,
 * what the channels it should touch did about it (a vent opening and the tank
 * dropping 3 bar over 1.4 s). Click one to zoom the plots to it.
 */
export default function EventsPanel() {
  const events = useAnalysis((s) => s.events);
  const notes = useAnalysis((s) => s.notes);
  const show = useAnalysis((s) => s.showKinds);
  const toggle = useAnalysis((s) => s.toggleKind);
  const focus = useAnalysis((s) => s.focus);
  const selected = useAnalysis((s) => s.selected);
  const file = useAnalysis((s) => s.file);
  const [q, setQ] = useState('');

  const all: AnalysisEvent[] = [
    ...events,
    ...notes.map(
      (n): AnalysisEvent => ({
        id: n.id,
        t: n.t,
        t2: n.t2,
        kind: 'note',
        title: n.text,
        severity: 'info',
      })
    ),
  ]
    .filter((e) => show[e.kind])
    .filter(
      (e) =>
        !q ||
        `${e.title} ${e.detail ?? ''}`.toLowerCase().includes(q.toLowerCase())
    )
    .sort((a, b) => a.t - b.t);

  return (
    <div className={styles.panel}>
      <div className={styles.filters}>
        {KINDS.map((k) => (
          <button
            key={k.kind}
            type="button"
            className={`${styles.kind} ${styles[k.kind]} ${show[k.kind] ? styles.on : ''}`}
            onClick={() => toggle(k.kind)}
          >
            {k.label}
          </button>
        ))}
        <input
          className={styles.search}
          placeholder="Search"
          value={q}
          onChange={(e) => setQ(e.target.value)}
          aria-label="Search the events"
        />
      </div>

      {all.length === 0 ? (
        <p className={styles.empty}>
          {file ? 'Nothing to show.' : 'No recording loaded.'}
        </p>
      ) : (
        <ol className={styles.list}>
          {all.map((e) => (
            <li
              key={e.id}
              className={`${styles.event} ${styles[e.kind]} ${e.severity === 'warning' ? styles.warning : ''} ${selected === e.id ? styles.selected : ''}`}
            >
              <button
                type="button"
                className={styles.body}
                onClick={() => focus(e)}
              >
                <span className={styles.time}>{tPlus(e.t, true)}</span>
                <span className={styles.title}>{e.title}</span>
                {e.detail && <span className={styles.detail}>{e.detail}</span>}
              </button>
              {file && (
                <Button
                  variant="ghost"
                  size="icon"
                  onClick={() =>
                    openReplayTab(file, '/fill', Math.max(0, e.t / 1000 - 5))
                  }
                  title="Replay from 5 s before this, in a new tab"
                >
                  <ExternalLink />
                </Button>
              )}
            </li>
          ))}
        </ol>
      )}
    </div>
  );
}
