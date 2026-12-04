import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';

import HoldButton from '@/components/HoldButton';
import { commands } from '@/utils/commands';
import {
  bandAlert,
  FILL_ORDER,
  type FillStep,
  isProgramStep,
  nextIndex,
  PURGED_BAR,
  purgeFinished,
  STEP_NAMES,
  STEP_ORDER,
  useFillProgress,
} from '@/utils/fillProgress';
import type { Sample } from '@/utils/history';
import { EQUAL_BAR } from '@/utils/insights';
import { inMode } from '@/utils/mode';
import { MissionState } from '@/utils/models/missionstate';
import {
  bandError,
  bandForWire,
  type FillBand,
  Program,
  ProgramFields,
  ProgramState,
} from '@/utils/models/program';
import { ValveID as V, ValveState } from '@/utils/models/valve';
import {
  OX_SAFETY_RELEASE_BAR,
  OX_SAFETY_TRIGGER_BAR,
  useOxSafety,
} from '@/utils/oxSafety';
import { useChartHistory, useTelemetry } from '@/utils/source';
import { useMissionControl } from '@/utils/store';

import styles from './console.module.scss';
import {
  BandGauge,
  Blocked,
  BoardRow,
  fmtBar,
  Hero,
  isOpen,
  NeedsControl,
  Stat,
  StepValve,
  Trend,
  useValveLock,
  ValveTools,
} from './parts';
import Shell from './Shell';
import StationDiagram from './StationDiagram';
import TraceChart, { type TracePoint } from './TraceChart';

// The chart shows what there is, up to this, so a new run is not a sliver.
const CHART_WINDOW_S = 300;
const CHART_MIN_S = 60;
const CHART_STEP_S = 30;

export default function FillConsolePage() {
  const status = useTelemetry((t) => t.status);
  const obc = status.obc;
  const fs = status.hydraFs;
  const hasControl = useMissionControl((s) => s.hasControl);
  const done = useFillProgress((s) => s.done);
  const bands = useFillProgress((s) => s.bands);
  const setBand = useFillProgress((s) => s.setBand);
  const markDone = useFillProgress((s) => s.markDone);
  const purgesSeenOpen = useFillProgress((s) => s.purgesSeenOpen);
  const n2oStartKg = useFillProgress((s) => s.n2oStartKg);
  const clearDone = useFillProgress((s) => s.clear);
  const oxSafety = useOxSafety((s) => s.latched);
  const history = useChartHistory();

  const lock = useValveLock();
  // The operator's own choice of step, over the one the sequence suggests.
  const [picked, setPicked] = useState<number | null>(null);

  const running = FILL_ORDER.findIndex((p) => ProgramState[p] === obc.state);
  const next = nextIndex(done);
  const last = STEP_ORDER.length - 1;
  // Post Pressurize keeps running through the purge and the disconnects: cortex
  // holds the tank until it is armed. Every other program holds the list on it.
  const postHolding =
    FILL_ORDER[running] === Program.PostPressurize &&
    done.includes(Program.PostPressurize);
  const postRunning = FILL_ORDER[running] === Program.PostPressurize;
  // Whether the operator has moved on to the steps Post Pressurize runs under.
  const pastPost = done.includes('purge') || done.includes('disconnect');
  // Armed is reached from Post Pressurize still running, so that counts too.
  const finished =
    (running < 0 || postRunning) && picked === null && next > last;
  const skipped = STEP_ORDER.filter((s) => !done.includes(s));
  // A running program holds the list on itself. Post Pressurize too, once it
  // reached its band: the page used to move on to Purge lines by itself, which
  // read as a switch for no reason (Alex, 2026-11-10). The operator moves on.
  const current =
    picked !== null && (running < 0 || postHolding)
      ? picked
      : running >= 0 && !(postRunning && pastPost)
        ? running
        : Math.min(next, last);
  const step: FillStep = STEP_ORDER[current];
  const program = isProgramStep(step) ? step : Program.PostPressurize;
  const band = bands[program];
  const error =
    isProgramStep(step) && !finished ? bandError(program, band) : null;
  const aborted = obc.state === MissionState.Abort;
  const { live } = lock;
  // Cortex honours a by-hand valve only in Idle and the filling states.
  const takesValves = obc.state === MissionState.Idle || running >= 0;
  const inManual = !isProgramStep(step) && !finished && !aborted;

  // Post Pressurize keeps N2 Fill open so the bottle tops the N2 tank up.
  // Stopped before the two are equal, the N2 tank goes to the pad short.
  const copvOnly = status.hydraUf.copvPressure;
  const lineGap =
    copvOnly !== null && fs.n2.pressure !== null
      ? fs.n2.pressure - copvOnly
      : null;
  const equalized = lineGap !== null && Math.abs(lineGap) <= EQUAL_BAR;

  const tank = status.hydraLf.tankBottomPressure;
  const copv = status.hydraUf.copvPressure ?? fs.n2.pressure;
  const venting = isOpen(status.hydraUf.ventValve);

  // What this step is about: its number and its chart follow it. Ox safety
  // venting outranks the step: the tank is then what needs looking at.
  const oxVenting = oxSafety && venting;
  const showing =
    aborted || finished || oxVenting
      ? 'tank'
      : step === Program.FillN2
        ? 'copv'
        : step === 'purge'
          ? 'n2Line'
          : step === 'disconnect'
            ? 'qd'
            : 'tank';
  const { name, reading } = {
    tank: { name: 'N2O tank', reading: tank },
    copv: { name: 'N2 tank', reading: copv },
    n2Line: { name: 'N2 line', reading: fs.n2.pressure },
    qd: { name: 'QD circuit', reading: fs.quickDc.pressure },
  }[showing];

  // A band is only a promise while its program is running: idle at 150.5 bar
  // with Fill N2 next and a target of 150 is not a fault.
  const runningProgram = FILL_ORDER[running];
  const alert = oxVenting
    ? `Ox safety: vent open until ${OX_SAFETY_RELEASE_BAR} bar`
    : finished && skipped.length
      ? `Not done: ${skipped.map((s) => STEP_NAMES[s]).join(', ')}`
      : running >= 0
        ? bandAlert(
            runningProgram,
            bands[runningProgram],
            runningProgram === Program.FillN2 ? copv : tank,
            venting
          )
        : null;

  const pickShowing = (h: Sample) =>
    ({
      tank: h.tankBottom,
      copv: h.copv ?? h.n2Line,
      n2Line: h.n2Line,
      qd: h.qdLine,
    })[showing];

  // The reading against what this step asks of it. Only where there is a
  // limit to stand against: the QD circuit has none.
  const usesTrigger =
    isProgramStep(step) && ProgramFields[program].includes('triggerP');
  const gauge =
    aborted || finished || showing === 'qd' ? null : showing === 'n2Line' ? (
      <BandGauge
        value={reading}
        max={10}
        marks={[{ v: PURGED_BAR, label: `Purged under ${PURGED_BAR}` }]}
        band={[0, PURGED_BAR]}
      />
    ) : !isProgramStep(step) || error ? null : showing === 'copv' ? (
      <BandGauge
        value={reading}
        max={Math.max(200, band.targetP * 1.15)}
        marks={[{ v: band.targetP, label: `Target ${band.targetP}` }]}
      />
    ) : (
      <BandGauge
        value={reading}
        max={Math.max(60, band.triggerP * 1.1)}
        marks={
          usesTrigger
            ? [
                { v: band.targetP, label: `Target ${band.targetP}` },
                { v: band.triggerP, label: `Trigger ${band.triggerP}` },
              ]
            : [{ v: band.targetP, label: `Target ${band.targetP}` }]
        }
        band={usesTrigger ? [band.targetP, band.triggerP] : undefined}
      />
    );

  const points = useMemo<TracePoint[]>(() => {
    if (!history.length) return [];
    const end = history[history.length - 1].t;
    const out: TracePoint[] = [];
    for (const h of history) {
      const age = (end - h.t) / 1000;
      const v = {
        tank: h.tankBottom,
        copv: h.copv ?? h.n2Line,
        n2Line: h.n2Line,
        qd: h.qdLine,
      }[showing];
      if (age <= CHART_WINDOW_S && v !== null) out.push({ t: -age, v });
    }
    return out;
  }, [history, showing]);

  const showWeight = step === Program.FillN2O && !finished && !aborted;
  const weightPoints = useMemo<TracePoint[]>(() => {
    if (!showWeight || !history.length) return [];
    const end = history[history.length - 1].t;
    const out: TracePoint[] = [];
    for (const h of history) {
      const age = (end - h.t) / 1000;
      // A gone lift board reads exactly 0: no age for it is on the wire.
      if (age <= CHART_WINDOW_S && h.bottleWeight) {
        out.push({ t: -age, v: h.bottleWeight });
      }
    }
    return out;
  }, [history, showWeight]);

  const nearOxSafety =
    showing === 'tank' && (tank ?? 0) >= OX_SAFETY_TRIGGER_BAR - 10;
  const marks = [
    ...(aborted || finished || showing === 'qd'
      ? []
      : showing === 'n2Line'
        ? [{ v: PURGED_BAR, label: `Purged under ${PURGED_BAR}` }]
        : showing === 'copv'
          ? [{ v: band.targetP, label: `Target ${band.targetP}` }]
          : isProgramStep(step)
            ? [
                { v: band.triggerP, label: `Trigger ${band.triggerP}` },
                {
                  v: band.targetP,
                  label: `Target ${band.targetP}`,
                  below: true,
                },
              ]
            : []),
    ...(nearOxSafety && band.triggerP !== OX_SAFETY_TRIGGER_BAR
      ? [
          {
            v: OX_SAFETY_TRIGGER_BAR,
            label: `Ox safety ${OX_SAFETY_TRIGGER_BAR}`,
          },
        ]
      : []),
  ];

  const windowS = Math.min(
    CHART_WINDOW_S,
    Math.max(
      CHART_MIN_S,
      Math.ceil((points.length ? -points[0].t : 0) / CHART_STEP_S) *
        CHART_STEP_S
    )
  );

  const canCallPurged = purgeFinished(
    purgesSeenOpen,
    [
      fs.n2o.fillValve,
      fs.n2.fillValve,
      fs.n2o.purgeValve,
      fs.n2.purgeValve,
    ].every((v) => v === ValveState.Closed),
    fs.n2.pressure
  );

  const start = () => {
    setPicked(null);
    commands.run(program, bandForWire(program, band));
  };

  // The band of the step on screen, as a card: one row per quantity, each
  // number in a box big enough to read and type. While its program runs the
  // same card shows what it was started with, so nothing moves.
  const editable = running < 0;
  const field = (key: keyof FillBand, label: string, unit: string) => (
    <label className={styles.param} aria-label={label}>
      <span className={styles.paramBox}>
        <input
          type="number"
          step={unit === 'bar' ? '0.5' : '1'}
          aria-label={`${label}, ${unit}`}
          disabled={!editable}
          value={Number.isFinite(band[key]) ? band[key] : ''}
          onChange={(e) =>
            setBand(program, { ...band, [key]: e.target.valueAsNumber })
          }
        />
        <b>{unit}</b>
      </span>
    </label>
  );
  const fields = ProgramFields[program];
  // One header for the columns, then a row per quantity.
  const params = (
    <div className={styles.params}>
      <div className={styles.paramRow}>
        <span />
        <span className={styles.paramHead}>
          {fields.includes('triggerP') ? 'Trigger' : ''}
        </span>
        <span className={styles.paramHead}>
          {program === Program.FillN2 ? 'Fill to' : 'Target'}
        </span>
      </div>
      <div className={styles.paramRow}>
        <span className={styles.paramName}>Pressure</span>
        {fields.includes('triggerP') ? (
          field('triggerP', 'Trigger', 'bar')
        ) : (
          <span />
        )}
        {field('targetP', 'Target', 'bar')}
      </div>
      {fields.includes('targetT') && (
        <div className={styles.paramRow}>
          <span className={styles.paramName}>Temperature</span>
          {field('triggerT', 'Trigger', '°C')}
          {field('targetT', 'Target', '°C')}
        </div>
      )}
    </div>
  );
  // Cortex runs whatever it is sent; a band the wrong way round makes it vent
  // and pressurize in turn. Said, not refused: the band is the team's.
  const inverted = !isProgramStep(step)
    ? null
    : fields.includes('triggerP') && band.triggerP <= band.targetP
      ? 'The trigger is not above the target: cortex will vent and pressurize in turn.'
      : fields.includes('targetT') && band.triggerT >= band.targetT
        ? 'The temperature trigger is not below its target: the vent will open and close in turn.'
        : null;

  const weight = status.liftFs.n2oLoadcell;

  let panel: React.ReactNode;
  if (aborted) {
    panel = <p>Exit abort closes the abort valve.</p>;
  } else if (finished) {
    panel = <p>Next is Arm & Fire.</p>;
  } else if (step === 'purge') {
    panel = (
      <div className={styles.stepValves}>
        <div className={styles.valveTable}>
          <span />
          <b>N2O</b>
          <b>N2</b>
          <span>Fill</span>
          <StepValve
            id={V.N2OFill}
            name="N2O Fill"
            state={fs.n2o.fillValve}
            disabled={!takesValves}
          />
          <StepValve
            id={V.N2Fill}
            name="N2 Fill"
            state={fs.n2.fillValve}
            disabled={!takesValves}
          />
          <span>Purge</span>
          <StepValve
            id={V.N2OPurge}
            name="N2O Purge"
            state={fs.n2o.purgeValve}
            disabled={!takesValves}
          />
          <StepValve
            id={V.N2Purge}
            name="N2 Purge"
            state={fs.n2.purgeValve}
            disabled={!takesValves}
          />
        </div>
      </div>
    );
  } else if (step === 'disconnect') {
    panel = (
      <div className={styles.stepValves}>
        <div className={styles.valveTable}>
          <span />
          <b>N2O</b>
          <b>N2</b>
          <span>QD</span>
          <StepValve
            id={V.N2OQuickDc}
            name="N2O QD"
            state={fs.quickDc.n2oValve}
            disabled={!takesValves}
          />
          <StepValve
            id={V.N2QuickDc}
            name="N2 QD"
            state={fs.quickDc.n2Valve}
            disabled={!takesValves}
          />
        </div>
      </div>
    );
  } else if (postRunning && step === Program.PostPressurize) {
    // Said where the operator is looking, beside Stop's reason to wait.
    panel = (
      <>
        {params}
        {equalized ? (
          <p className={styles.okLine}>
            The N2 tank is equal with the N2 line: {fmtBar(copvOnly)} bar.
          </p>
        ) : (
          <Blocked>
            Do not stop yet: N2 tank {fmtBar(copvOnly)} bar, N2 line{' '}
            {fmtBar(fs.n2.pressure)} bar. Wait until they are equal.
          </Blocked>
        )}
      </>
    );
  } else {
    panel = params;
  }

  // Under the list: what the step on screen needs said, nearest the buttons.
  const notes: React.ReactNode[] = [];
  // A by-hand step's instructions sit under the list: the panel above holds
  // only its valves, so every one of them is in reach without scrolling.
  if (step === 'purge' && !finished && !aborted) {
    notes.push(
      <p key="how">
        Close fills, open purges. N2 under {PURGED_BAR} bar, N2O by eye. Then
        close purges.
      </p>
    );
  }
  if (step === 'disconnect' && !finished && !aborted) {
    notes.push(<p key="how">Open each for a second, then close it.</p>);
  }
  if (step === 'disconnect' && !done.includes('purge') && !finished) {
    notes.push(<Blocked key="purge">Purge the lines first.</Blocked>);
  }
  if (step === Program.FillN2O && running >= 0) {
    notes.push(
      <div key="n2o" className={styles.fillStats}>
        <Stat
          label="Loaded"
          value={
            n2oStartKg !== null && weight
              ? `${(n2oStartKg - weight).toFixed(1)} kg`
              : '—'
          }
        />
        <Stat label="Bottle" value={weight ? `${weight.toFixed(1)} kg` : '—'} />
      </div>
    );
  }
  if (inverted && editable) notes.push(<Blocked key="inv">{inverted}</Blocked>);

  return (
    <Shell>
      <div className={styles.page}>
        <section className={styles.left} data-tour="fill-program">
          {/* Fixed down to the list; what a step needs goes under it, and the
              buttons hold the panel's foot: nothing moves between steps. */}
          <div className={styles.heroWrap}>
            {done.length > 0 && running < 0 && !aborted && (
              <button
                type="button"
                className={styles.reset}
                onClick={() => {
                  clearDone();
                  setPicked(null);
                }}
              >
                Reset
              </button>
            )}
            <Hero
              title={
                aborted
                  ? 'Aborting'
                  : finished
                    ? skipped.length
                      ? 'Steps skipped'
                      : 'Fill complete'
                    : STEP_NAMES[step]
              }
              value={fmtBar(reading)}
              unit="bar"
              name={name}
              alert={alert}
              over={Boolean(alert)}
              danger={aborted}
              status={
                <Trend
                  history={history}
                  pick={pickShowing}
                  now={reading}
                  target={
                    running >= 0 && !postHolding ? band.targetP : undefined
                  }
                />
              }
            >
              {gauge}
            </Hero>
          </div>

          <div className={styles.stepPanel}>{panel}</div>

          <ol className={styles.steps}>
            {STEP_ORDER.map((s, i) => {
              const on = i === current && !finished && !aborted;
              return (
                <li key={s}>
                  <button
                    type="button"
                    className={on ? styles.stepOn : ''}
                    aria-current={on ? 'step' : undefined}
                    disabled={aborted || (running >= 0 && !postHolding)}
                    onClick={() => setPicked(i)}
                  >
                    <i
                      aria-hidden="true"
                      className={
                        i === running
                          ? styles.stepRunning
                          : done.includes(s)
                            ? styles.stepDone
                            : ''
                      }
                    >
                      {done.includes(s) && i !== running ? '✓' : i + 1}
                    </i>
                    {STEP_NAMES[s]}
                    {i === running && <em>Running</em>}
                  </button>
                </li>
              );
            })}
          </ol>

          <div className={styles.detail}>
            {notes}
            {error && <Blocked>{error}</Blocked>}
            <NeedsControl />
          </div>

          <div className={styles.bottom}>
            {inManual && step === 'purge' && (
              // N2O cannot be read: the crew's word closes the step.
              <button
                type="button"
                className={styles.primary}
                disabled={!canCallPurged}
                onClick={() => {
                  setPicked(null);
                  markDone('purge');
                }}
              >
                Lines are purged
              </button>
            )}
            {inManual && step === 'disconnect' && (
              // ARX cannot see a connector let go: only the crew can say.
              <button
                type="button"
                className={styles.primary}
                onClick={() => {
                  setPicked(null);
                  markDone('disconnect');
                }}
              >
                Both connectors are off
              </button>
            )}
            {!aborted && finished && (
              <Link className={styles.primary} to={inMode('/arm')}>
                Go to Arm & Fire
              </Link>
            )}
            {inManual && !takesValves && (
              <button
                type="button"
                className={styles.stop}
                disabled={!hasControl}
                onClick={() => commands.stop('Back to Idle')}
              >
                Stop, back to Idle
              </button>
            )}
            {postHolding && equalized && step === Program.PostPressurize && (
              <button
                type="button"
                className={styles.primary}
                onClick={() => setPicked(STEP_ORDER.indexOf('purge'))}
              >
                Next: Purge lines
              </button>
            )}
            {running >= 0 ? (
              <button
                type="button"
                className={styles.stop}
                disabled={!hasControl}
                onClick={(e) => {
                  e.currentTarget.blur();
                  commands.stop();
                }}
              >
                Stop
              </button>
            ) : (
              !aborted &&
              !finished &&
              isProgramStep(step) && (
                <HoldButton
                  className={styles.primary}
                  variant="outline"
                  disabled={!hasControl || error !== null}
                  onConfirm={start}
                >
                  Hold to start
                </HoldButton>
              )
            )}
          </div>
        </section>

        <section className={styles.right}>
          <div className={styles.station} data-tour="diagram">
            <BoardRow />
            <ValveTools lock={lock} />
            <StationDiagram
              live={live}
              focus={showing === 'copv' ? 'copv' : 'tank'}
            />
          </div>
          <div className={styles.charts}>
            <TraceChart
              points={points}
              label={`${name}, bar`}
              marks={marks}
              decimals={1}
              lastS={windowS}
            />
            {showWeight && (
              <TraceChart
                points={weightPoints}
                label="N2O bottle, kg"
                unit="kg"
                decimals={1}
                lastS={windowS}
              />
            )}
          </div>
        </section>
      </div>
    </Shell>
  );
}
