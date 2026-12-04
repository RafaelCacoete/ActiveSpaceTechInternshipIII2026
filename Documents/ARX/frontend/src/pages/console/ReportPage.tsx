import { useNavigate, useSearchParams } from 'react-router-dom';

import Button from '@/elements/Button';
import { useTraining } from '@/training/engine';
import { LIMITS } from '@/training/grader';
import { inMode } from '@/utils/mode';
import { type MissionState, stateName } from '@/utils/models/missionstate';
import { OX_SAFETY_TRIGGER_BAR } from '@/utils/oxSafety';
import { openAnalysisTab, openReplayTab } from '@/utils/recordings';

import Shell from './Shell';
import styles from './sheet.module.scss';
import { difficultyName, missionName, mmss, RunList } from './trainingParts';

/**
 * The debrief of a practice run: the mark, what cost it and when, the time
 * spent in each phase, and the run itself one click away in Review or a
 * replay -- a mistake is understood on the plot, not in a list.
 */
export default function ReportPage() {
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const runs = useTraining((s) => s.progress.runs);
  const latest = useTraining((s) => s.report) ?? runs[runs.length - 1] ?? null;
  const at = Number(params.get('run'));
  // ?run=<at> is one of the operator's earlier runs; else the one just ended.
  const report = (at && runs.find((r) => r.at === at)) || latest;
  const startPractice = useTraining((s) => s.startPractice);

  if (!report) {
    return (
      <Shell>
        <div className={styles.sheet}>
          <div className={`${styles.inner} ${styles.narrow}`}>
            <header className={styles.head}>
              <div>
                <h1>No run to report yet</h1>
              </div>
              <Button onClick={() => navigate(inMode('/practice'))}>
                Practice
              </Button>
            </header>
          </div>
        </div>
      </Shell>
    );
  }

  const phases = report.phases.map((p, i) => ({
    state: p.state,
    s: (report.phases[i + 1]?.s ?? report.durationS) - p.s,
  }));
  const lost = report.mistakes.reduce((a, m) => a + m.points, 0);

  return (
    <Shell>
      <div className={styles.sheet}>
        <div className={`${styles.inner} ${styles.narrow}`}>
          <header className={styles.head}>
            <div>
              <h1>
                <span
                  className={`${styles.grade} ${styles[`g${report.grade}`]}`}
                >
                  {report.grade}
                </span>{' '}
                {report.score} of 100
              </h1>
              <p>
                {missionName(report.scenario)},{' '}
                {difficultyName(report.difficulty)}. {report.outcome} after{' '}
                {mmss(report.durationS)} of pad time.
              </p>
            </div>
            <div className={styles.actions}>
              {report.recording && (
                <>
                  <Button
                    variant="outline"
                    onClick={() => openAnalysisTab(report.recording)}
                  >
                    Review the run
                  </Button>
                  <Button
                    variant="outline"
                    onClick={() => openReplayTab(report.recording)}
                  >
                    Replay it
                  </Button>
                </>
              )}
              <Button
                onClick={() => {
                  startPractice(report.scenario, report.difficulty as never);
                  navigate(inMode('/preflight'));
                }}
              >
                Another run
              </Button>
            </div>
          </header>

          <section className={styles.section}>
            <h2>What cost marks{lost > 0 ? `, ${lost} in all` : ''}</h2>
            {report.mistakes.length === 0 ? (
              <p>Nothing. A clean run.</p>
            ) : (
              <table className={styles.table}>
                <tbody>
                  {report.mistakes.map((m, i) => (
                    <tr key={`${m.rule}-${i}`}>
                      <td>T+{mmss(m.t)}</td>
                      <td>{m.text}</td>
                      <td className={styles.bad}>−{m.points}</td>
                      <td>
                        {report.recording && (
                          <Button
                            variant="outline"
                            size="xs"
                            onClick={() =>
                              openReplayTab(
                                report.recording,
                                '/fill',
                                Math.max(0, m.t - 10)
                              )
                            }
                          >
                            Replay from here
                          </Button>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </section>

          <section className={styles.section}>
            <h2>Time in each phase</h2>
            <table className={styles.table}>
              <tbody>
                {phases.map((p, i) => (
                  <tr key={`${p.state}-${i}`}>
                    <td>{stateName(p.state as MissionState)}</td>
                    <td style={{ width: '60%' }}>
                      <div
                        style={{
                          width: `${Math.max(1, (p.s / report.durationS) * 100)}%`,
                          height: 10,
                          borderRadius: 5,
                          background: 'var(--accent)',
                        }}
                      />
                    </td>
                    <td>{mmss(p.s)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </section>

          <section className={styles.section}>
            <h2>The limits it was marked against</h2>
            <p>
              Tank under {LIMITS.tankMax} bar (ox safety vents at{' '}
              {OX_SAFETY_TRIGGER_BAR}). COPV under {LIMITS.copvMax} bar. Fire
              with {LIMITS.minOxAtFire} kg of N2O or more and{' '}
              {LIMITS.minTankAtFire} bar or more. React to a fault within{' '}
              {LIMITS.faultReactS} s. Purge a line under{' '}
              {LIMITS.lineAtDisconnect} bar before its connector lets go.
              Disconnect before liftoff. The stand under 2 bar within{' '}
              {LIMITS.safeAfterS} s of burnout. 3 marks per refused command.
            </p>
          </section>

          {runs.length > 1 && (
            <section className={styles.section}>
              <h2>All your runs</h2>
              <RunList
                runs={runs}
                current={report.at}
                onOpen={(r) => {
                  navigate(inMode(`/train/report?run=${r}`));
                  window.scrollTo({ top: 0 });
                }}
              />
            </section>
          )}
        </div>
      </div>
    </Shell>
  );
}
