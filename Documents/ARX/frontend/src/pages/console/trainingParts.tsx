import { useState } from 'react';

import Button from '@/elements/Button';
import { DifficultyNames, useTraining } from '@/training/engine';
import type { Report } from '@/training/grader';
import { openAnalysisTab, openReplayTab } from '@/utils/recordings';

import styles from './sheet.module.scss';

export const mmss = (s: number) =>
  `${Math.floor(s / 60)}:${Math.floor(s % 60)
    .toString()
    .padStart(2, '0')}`;

export const missionName = (scenario: string) =>
  scenario === 'launch' ? 'Launch' : 'Static fire';

export const difficultyName = (d: string) =>
  DifficultyNames[d as keyof typeof DifficultyNames] ?? d;

/** Who is training: lessons and marked runs are saved under this name. */
export function OperatorForm() {
  const operator = useTraining((s) => s.operator);
  const setOperator = useTraining((s) => s.setOperator);
  const [name, setName] = useState(operator);

  return (
    <form
      className={styles.actions}
      onSubmit={(e) => {
        e.preventDefault();
        setOperator(name.trim());
      }}
    >
      <input
        className={styles.input}
        value={name}
        onChange={(e) => setName(e.target.value)}
        placeholder="Your name"
        aria-label="Operator"
      />
      <Button variant="outline" type="submit">
        {operator ? 'Switch operator' : 'Sign in'}
      </Button>
      {operator && <span>Progress is saved for {operator}.</span>}
    </form>
  );
}

/**
 * An operator's runs, newest first: the mark, the mission, how it ended. A
 * row opens that run's debrief; its recording is one click from Review or a
 * replay.
 */
export function RunList({
  runs,
  current,
  onOpen,
}: {
  runs: Report[];
  /** The `at` of the run on screen, marked in the list. */
  current?: number;
  onOpen: (at: number) => void;
}) {
  return (
    <table className={styles.table}>
      <thead>
        <tr>
          <th>Mark</th>
          <th>Mission</th>
          <th>Ended</th>
          <th>Pad time</th>
          <th>Mistakes</th>
          <th>When</th>
          <th />
        </tr>
      </thead>
      <tbody>
        {[...runs].reverse().map((r) => (
          // biome-ignore lint/a11y/useSemanticElements: a table row that opens its run; a button cannot be a row
          <tr
            key={r.at}
            role="button"
            tabIndex={0}
            className={r.at === current ? styles.current : undefined}
            onClick={() => onOpen(r.at)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') onOpen(r.at);
            }}
          >
            <td>
              <span className={`${styles.grade} ${styles[`g${r.grade}`]}`}>
                {r.grade}
              </span>{' '}
              {r.score}
            </td>
            <td>
              {missionName(r.scenario)}, {difficultyName(r.difficulty)}
            </td>
            <td>{r.outcome}</td>
            <td>{mmss(r.durationS)}</td>
            <td>{r.mistakes.length}</td>
            <td>
              {new Date(r.at).toLocaleString([], {
                dateStyle: 'short',
                timeStyle: 'short',
              })}
            </td>
            <td>
              {r.recording && (
                <span className={styles.actions}>
                  <Button
                    variant="outline"
                    size="xs"
                    onClick={(e) => {
                      e.stopPropagation();
                      openAnalysisTab(r.recording);
                    }}
                  >
                    Review
                  </Button>
                  <Button
                    variant="outline"
                    size="xs"
                    onClick={(e) => {
                      e.stopPropagation();
                      openReplayTab(r.recording);
                    }}
                  >
                    Replay
                  </Button>
                </span>
              )}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
