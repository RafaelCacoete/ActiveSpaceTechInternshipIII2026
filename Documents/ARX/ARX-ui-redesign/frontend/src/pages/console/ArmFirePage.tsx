import { useMemo } from 'react';
import { Link } from 'react-router-dom';

import HoldButton from '@/components/HoldButton';
import { commands } from '@/utils/commands';
import { cortexHeard, NO_DATA } from '@/utils/cortex';
import { STEP_NAMES, STEP_ORDER, useFillProgress } from '@/utils/fillProgress';
import { inMode } from '@/utils/mode';
import { MissionState, stateName } from '@/utils/models/missionstate';
import { OX_SAFETY_RELEASE_BAR, useOxSafety } from '@/utils/oxSafety';
import { useProfile } from '@/utils/profile';
import { useChartHistory, useTelemetry } from '@/utils/source';
import { useMissionControl } from '@/utils/store';

import styles from './console.module.scss';
import {
  Blocked,
  BoardRow,
  fmtBar,
  Hero,
  isOpen,
  NeedsControl,
  Stat,
  seriesOf,
} from './parts';
import Shell from './Shell';
import StationDiagram from './StationDiagram';
import TraceChart from './TraceChart';

const WINDOW_S = 120;

/** Arm, the crew's key, and Fire. ARM and FIRE stay held, FIRE for longer. */
export default function ArmFirePage() {
  const status = useTelemetry((t) => t.status);
  const heard = useTelemetry(cortexHeard);
  const ignition = useTelemetry((t) => t.ignition);
  const polled = useTelemetry((t) => t.ignitionPolled);
  const hasControl = useMissionControl((s) => s.hasControl);
  const oxSafety = useOxSafety((s) => s.latched);
  const history = useChartHistory();

  const state = status.obc.state;
  const armed = state === MissionState.Armed;
  const past = state > MissionState.Armed;
  const aborted = state === MissionState.Abort;
  const keyOn = Boolean(ignition?.key && ignition.live);

  const chamber = useMemo(
    () => seriesOf(history, WINDOW_S, (h) => h.chamberPressure),
    [history]
  );
  const thrust = useMemo(
    () => seriesOf(history, WINDOW_S, (h) => h.thrust),
    [history]
  );

  const alert =
    oxSafety && isOpen(status.hydraUf.ventValve)
      ? `Ox safety: vent open until ${OX_SAFETY_RELEASE_BAR} bar`
      : armed && !keyOn
        ? polled === false
          ? 'Sparky not polled: unlock control'
          : 'Arm key is off'
        : null;

  // Cortex arms from Idle too, so nothing but this page says the fill was cut
  // short. Pad only: on the bench an empty rocket is armed on purpose.
  const profile = useProfile((s) => s.profile);
  const fillDone = useFillProgress((s) => s.done);
  const skipped =
    profile === 'pad' && !armed && !past && !aborted
      ? STEP_ORDER.filter((s) => !fillDone.includes(s))
      : [];

  const steps = [
    { name: 'Armed', done: armed || past },
    { name: 'Arm key on', done: keyOn || past },
    { name: 'Fire', done: past },
  ];
  const current = steps.findIndex((s) => !s.done);

  return (
    <Shell>
      <div className={styles.page}>
        <section className={styles.left}>
          <div className={styles.heroWrap}>
            <Hero
              title={aborted ? 'Aborting' : heard ? stateName(state) : NO_DATA}
              value={fmtBar(status.hydraLf.tankBottomPressure)}
              unit="bar"
              name="N2O tank"
              alert={alert}
              over={Boolean(alert)}
              danger={aborted}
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
                  <i
                    aria-hidden="true"
                    className={s.done ? styles.stepDone : ''}
                  >
                    {s.done ? '✓' : i + 1}
                  </i>
                  {s.name}
                </button>
              </li>
            ))}
          </ol>

          <div className={styles.detail}>
            <div className={styles.fillStats}>
              <Stat
                label="Injector"
                value={`${fmtBar(status.hydraLf.injectorTemperature, 0)} °C`}
              />
              <Stat
                label="Pressure Main"
                value={`${fmtBar(status.hydraLf.mainPressure)} bar`}
              />
              <Stat
                label="Sparky"
                value={
                  !ignition
                    ? 'No answer'
                    : !ignition.live
                      ? `Silent ${(ignition.ageS ?? 0).toFixed(0)} s`
                      : ignition.fired
                        ? 'Fired'
                        : ignition.primed
                          ? 'Primed'
                          : 'Answering'
                }
              />
              <Stat
                label="Sparky supply"
                value={ignition ? `${ignition.vsysV.toFixed(1)} V` : '—'}
              />
            </div>
            {skipped.length > 0 && (
              <Blocked>
                The fill is not finished:{' '}
                {skipped.map((s) => STEP_NAMES[s]).join(', ')}. Arming is still
                allowed.
              </Blocked>
            )}
            <NeedsControl />
          </div>

          <div className={styles.bottom} data-tour="arm-fire">
            {past ? (
              <Link className={styles.primary} to={inMode('/flight')}>
                Go to Flight
              </Link>
            ) : armed ? (
              <>
                <button
                  type="button"
                  className={styles.stop}
                  disabled={!hasControl}
                  onClick={(e) => {
                    e.currentTarget.blur();
                    commands.stop('Disarm');
                  }}
                >
                  Disarm
                </button>
                <HoldButton
                  holdMs={2000}
                  className={styles.fire}
                  variant="outline"
                  disabled={!hasControl}
                  onConfirm={commands.fire}
                >
                  Hold to FIRE
                </HoldButton>
              </>
            ) : (
              !aborted && (
                <HoldButton
                  className={styles.primary}
                  variant="outline"
                  disabled={!hasControl}
                  onConfirm={commands.arm}
                >
                  Hold to ARM
                </HoldButton>
              )
            )}
          </div>
        </section>

        <section className={styles.right}>
          <div className={styles.station}>
            <BoardRow />
            <StationDiagram live={false} focus="tank" />
          </div>
          <div className={styles.charts}>
            <TraceChart
              points={chamber}
              label="Chamber, bar"
              decimals={1}
              lastS={WINDOW_S}
            />
            <TraceChart
              points={thrust}
              label="Thrust, kg"
              unit="kg"
              decimals={1}
              lastS={WINDOW_S}
            />
          </div>
        </section>
      </div>
    </Shell>
  );
}
