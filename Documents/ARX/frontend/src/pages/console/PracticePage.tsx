import { useState } from 'react';
import { useNavigate } from 'react-router-dom';

import Button from '@/elements/Button';
import {
  type Difficulty,
  DifficultyNames,
  MarkedDifficulties,
  useTraining,
} from '@/training/engine';
import { inMode } from '@/utils/mode';
import type { Scenario } from '@/utils/models/sim';

import Shell from './Shell';
import styles from './sheet.module.scss';
import { OperatorForm, RunList } from './trainingParts';

const MISSIONS: { id: Scenario; name: string }[] = [
  { id: 'test', name: 'Static fire' },
  { id: 'launch', name: 'Launch' },
];

/**
 * Practice: the pad with nobody in the way. A free simulation is just the
 * pad -- try anything, break it from the instructor drawer. A marked run is
 * the whole mission without hints, graded, with a debrief.
 */
export default function PracticePage() {
  const navigate = useNavigate();
  const progress = useTraining((s) => s.progress);
  const startPractice = useTraining((s) => s.startPractice);
  const [scenario, setScenario] = useState<Scenario>('test');
  const [difficulty, setDifficulty] = useState<Difficulty>('calm');

  const go = (s: Scenario, d: Difficulty) => {
    startPractice(s, d);
    navigate(inMode('/preflight'));
  };

  return (
    <Shell>
      <div className={styles.sheet}>
        <div className={`${styles.inner} ${styles.narrow}`}>
          <header className={styles.head}>
            <div>
              <h1>Practice</h1>
              <p>An empty rocket and a full pad.</p>
            </div>
          </header>
          <OperatorForm />

          <section className={styles.section}>
            <h2>Free simulation</h2>
            <p>
              No coach and no marks. Instructor, on the simulation strip, shows
              the truth behind the sensors and breaks things on purpose.
            </p>
            <div className={styles.actions}>
              {MISSIONS.map((m) => (
                <Button
                  key={m.id}
                  variant="outline"
                  onClick={() => go(m.id, 'free')}
                >
                  {m.name}
                </Button>
              ))}
            </div>
          </section>

          <section className={styles.section}>
            <h2>Marked run</h2>
            <p>
              The whole mission on your own. Faults turn up when they like; the
              run is graded as you go and ends in a debrief.
            </p>
            <div
              className={styles.actions}
              role="radiogroup"
              aria-label="Mission"
            >
              {MISSIONS.map((m) => (
                <Button
                  key={m.id}
                  size="xs"
                  variant={scenario === m.id ? 'default' : 'outline'}
                  aria-pressed={scenario === m.id}
                  onClick={() => setScenario(m.id)}
                >
                  {m.name}
                </Button>
              ))}
            </div>
            <div
              className={styles.actions}
              role="radiogroup"
              aria-label="Difficulty"
            >
              {MarkedDifficulties.map((d) => (
                <Button
                  key={d}
                  size="xs"
                  variant={difficulty === d ? 'default' : 'outline'}
                  aria-pressed={difficulty === d}
                  onClick={() => setDifficulty(d)}
                >
                  {DifficultyNames[d]}
                </Button>
              ))}
            </div>
            <div>
              <Button onClick={() => go(scenario, difficulty)}>
                Start the run
              </Button>
            </div>
          </section>

          {progress.runs.length > 0 && (
            <section className={styles.section}>
              <h2>Your runs</h2>
              <RunList
                runs={progress.runs}
                onOpen={(at) => navigate(inMode(`/train/report?run=${at}`))}
              />
            </section>
          )}
        </div>
      </div>
    </Shell>
  );
}
