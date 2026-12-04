import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';

import Button from '@/elements/Button';
import { useTraining } from '@/training/engine';
import { LESSONS } from '@/training/lessons';
import { loadAll, type Progress } from '@/training/progress';
import { inMode, MODE } from '@/utils/mode';

import Shell from './Shell';
import styles from './sheet.module.scss';
import { OperatorForm } from './trainingParts';

function Operators() {
  const [all, setAll] = useState<Record<string, Progress>>({});
  useEffect(() => {
    loadAll().then(setAll);
  }, []);
  const names = Object.keys(all).sort();
  if (names.length === 0) return null;
  return (
    <section className={styles.section}>
      <h2>Operators</h2>
      <table className={styles.table}>
        <thead>
          <tr>
            <th>Operator</th>
            {LESSONS.map((l) => (
              <th key={l.id} title={l.title}>
                {l.chapter}
              </th>
            ))}
            <th>Runs</th>
            <th>Best</th>
          </tr>
        </thead>
        <tbody>
          {names.map((n) => {
            const p = all[n];
            const best = Math.max(0, ...(p.runs ?? []).map((r) => r.score));
            return (
              <tr key={n}>
                <td>{n}</td>
                {LESSONS.map((l) => (
                  <td key={l.id}>{p.lessons?.[l.id]?.done ? '✓' : ''}</td>
                ))}
                <td>{p.runs?.length ?? 0}</td>
                <td>{p.runs?.length ? best : ''}</td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </section>
  );
}

/**
 * Training: the tutorial, chapter by chapter, then practice runs that are
 * marked. Lives in a sim tab; the lessons run on that tab's pad.
 */
export default function TrainingPage() {
  const navigate = useNavigate();
  const progress = useTraining((s) => s.progress);
  const startLesson = useTraining((s) => s.startLesson);
  const [all, setAll] = useState(false);

  if (MODE !== 'sim') {
    return (
      <Shell>
        <div className={styles.sheet}>
          <div className={`${styles.inner} ${styles.narrow}`}>
            <header className={styles.head}>
              <div>
                <h1>Operator training</h1>
                <p>Training runs on a simulator, in a tab of its own.</p>
              </div>
              <Button onClick={() => window.open('/sim/train', '_blank')}>
                Open the simulator
              </Button>
            </header>
          </div>
        </div>
      </Shell>
    );
  }

  const done = (id: string) => progress.lessons[id]?.done;
  // A chapter opens when the one before it is done; the first is always open.
  const open = (i: number) =>
    all || i === 0 || done(LESSONS[i - 1].id) || done(LESSONS[i].id);

  return (
    <Shell>
      <div className={styles.sheet}>
        <div className={`${styles.inner} ${styles.narrow}`}>
          <header className={styles.head}>
            <div>
              <h1>Operator training</h1>
              <p>
                Nine chapters on a simulated pad running the real flight
                firmware, then marked practice runs.
              </p>
            </div>
          </header>
          <OperatorForm />

          <section className={styles.section}>
            <div className={styles.sectionHead}>
              <h2>Chapters</h2>
              <Button variant="outline" size="xs" onClick={() => setAll(!all)}>
                {all ? 'Keep them in order' : 'Instructor: open every chapter'}
              </Button>
            </div>
            <table className={styles.table}>
              <tbody>
                {LESSONS.map((l, i) => (
                  <tr key={l.id}>
                    <td>{l.chapter}</td>
                    <td>
                      <strong>{l.title}</strong>
                      <br />
                      <span className={styles.none}>{l.summary}</span>
                    </td>
                    <td>
                      {l.scenario === 'launch' ? 'Launch' : 'Static fire'},
                      about {l.minutes} min
                    </td>
                    <td>
                      {done(l.id) ? (
                        <span className={styles.good}>Done</span>
                      ) : !open(i) ? (
                        <span className={styles.none}>Locked</span>
                      ) : null}
                    </td>
                    <td>
                      <Button
                        size="xs"
                        variant={open(i) ? 'default' : 'outline'}
                        disabled={!open(i)}
                        onClick={() => {
                          startLesson(l.id);
                          navigate(inMode(l.steps[0].page ?? '/fill'));
                        }}
                      >
                        {done(l.id) ? 'Again' : 'Start'}
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </section>

          <section className={styles.section}>
            <div className={styles.sectionHead}>
              <h2>Practice</h2>
              <Button onClick={() => navigate(inMode('/practice'))}>
                Practice runs
              </Button>
            </div>
            <p>
              Fly it without hints, with faults if you want them, and get
              marked.
            </p>
          </section>

          <Operators />
        </div>
      </div>
    </Shell>
  );
}
