import { useEffect } from 'react';

import AnalysisChartsPanel from '@/panels/AnalysisChartsPanel';
import EventsPanel from '@/panels/EventsPanel';
import InsightsPanel from '@/panels/InsightsPanel';
import RecordingsPanel from '@/panels/RecordingsPanel';
import { useAnalysis } from '@/utils/analysis/store';

import styles from './review.module.scss';
import Shell from './Shell';

// Opened on a recording (a training report's "Analyse the run"): load it once.
let autoloaded = false;

/**
 * Review: a recording, whole, for after the test.
 *
 * Picking a recording loads every frame of it at once (backend/analysis) --
 * not the playhead's ten minutes -- so the plots zoom anywhere, the events are
 * found across the whole file, and statistics and correlations run over any
 * window. Replay opens a tab of its own that is the whole console on the
 * recording (utils/mode).
 */
export default function ReviewPage() {
  useEffect(() => {
    const file = new URLSearchParams(window.location.search).get('file');
    if (file && !autoloaded) {
      autoloaded = true;
      useAnalysis.getState().load(file);
    }
  }, []);

  return (
    <Shell>
      <div className={styles.page}>
        <section className={`${styles.box} ${styles.recordings}`}>
          <h2>Recordings</h2>
          <RecordingsPanel />
        </section>
        <section className={`${styles.box} ${styles.events}`}>
          <h2>Events</h2>
          <EventsPanel />
        </section>
        <section className={`${styles.box} ${styles.charts}`}>
          <AnalysisChartsPanel />
        </section>
        <section className={`${styles.box} ${styles.insights}`}>
          <InsightsPanel />
        </section>
      </div>
    </Shell>
  );
}
