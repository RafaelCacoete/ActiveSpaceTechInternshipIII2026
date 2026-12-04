import { useMemo } from 'react';

import MapsPanel from '@/panels/MapsPanel';
import { commands } from '@/utils/commands';
import { cortexHeard } from '@/utils/cortex';
import { MissionState, stateName } from '@/utils/models/missionstate';
import { ValveID as V } from '@/utils/models/valve';
import { useChartHistory, useTelemetry } from '@/utils/source';
import { useMissionControl } from '@/utils/store';

import styles from './console.module.scss';
import { BoardRow, fmtBar, Hero, NeedsControl, StepValve } from './parts';
import Shell from './Shell';
import TraceChart, { type TracePoint } from './TraceChart';

const WINDOW_S = 300;
// As the training's "make it safe": nobody walks up to more than this.
const SAFE_TANK_BAR = 2;

/** Making it safe to walk up to, and finding it. */
export default function RecoveryPage() {
  const status = useTelemetry((t) => t.status);
  const heard = useTelemetry(cortexHeard);
  const hasControl = useMissionControl((s) => s.hasControl);
  const history = useChartHistory();

  const state = status.obc.state;
  const tank = status.hydraLf.tankBottomPressure;
  const idle = heard && state === MissionState.Idle;
  const safe = tank !== null && tank < SAFE_TANK_BAR;

  const points = useMemo(() => {
    if (!history.length) return [] as TracePoint[];
    const end = history[history.length - 1].t;
    const out: TracePoint[] = [];
    for (const h of history) {
      const age = (end - h.t) / 1000;
      if (age <= WINDOW_S && h.tankBottom !== null) {
        out.push({ t: -age, v: h.tankBottom });
      }
    }
    return out;
  }, [history]);

  const steps = [
    { name: 'Cortex in Idle', done: idle },
    { name: `Tank under ${SAFE_TANK_BAR} bar`, done: safe },
  ];
  const current = steps.findIndex((s) => !s.done);

  return (
    <Shell>
      <div className={styles.page}>
        <section className={styles.left} data-tour="make-safe">
          <div className={styles.heroWrap}>
            <Hero
              title={safe && idle ? 'Tank vented' : 'Make it safe'}
              value={fmtBar(tank)}
              unit="bar"
              name="N2O tank"
              alert={
                tank === null
                  ? 'No tank reading: treat it as pressurised'
                  : safe
                    ? null
                    : `Tank still holds ${tank.toFixed(1)} bar`
              }
              over={!safe}
            />
          </div>

          <ol className={styles.steps}>
            {steps.map((s, i) => (
              <li key={s.name}>
                <button
                  type="button"
                  disabled
                  className={i === current ? styles.stepOn : ''}
                >
                  <i aria-hidden="true">{s.done ? '✓' : ''}</i>
                  {s.name}
                </button>
              </li>
            ))}
          </ol>

          <div className={styles.detail}>
            <div className={styles.valveTable}>
              <span>Vent</span>
              <StepValve
                id={V.Vent}
                name="Vent"
                state={status.hydraUf.ventValve}
                disabled={!idle}
              />
              <span />
            </div>
            <NeedsControl />
          </div>

          <div className={styles.bottom}>
            {!idle && (
              <button
                type="button"
                className={styles.stop}
                disabled={!hasControl}
                onClick={() => commands.stop('Back to Idle')}
              >
                {`Stop ${stateName(state)}, back to Idle`}
              </button>
            )}
          </div>
        </section>

        <section className={styles.right}>
          <div className={styles.scene}>
            <BoardRow />
            <div className={styles.sceneWide}>
              <MapsPanel />
            </div>
          </div>
          <div className={styles.charts}>
            <TraceChart
              points={points}
              label="N2O tank, bar"
              decimals={1}
              lastS={WINDOW_S}
              marks={[
                { v: SAFE_TANK_BAR, label: `Safe under ${SAFE_TANK_BAR}` },
              ]}
            />
          </div>
        </section>
      </div>
    </Shell>
  );
}
