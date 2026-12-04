import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';

import InstructorDrawer from '@/components/InstructorDrawer';
import { useTraining } from '@/training/engine';
import { inMode } from '@/utils/mode';
import { ScenarioNames } from '@/utils/models/sim';
import { exportCsv } from '@/utils/recordings';
import { useMissionControl } from '@/utils/store';
import { clock } from '@/utils/time';

import styles from './Shell.module.scss';

const SIM_SPEEDS = [1, 2, 5, 10, 20];
const REPLAY_SPEEDS = [0.5, 1, 2, 5, 10, 25, 50];
const PRESETS = [
  { id: 'empty', label: 'Empty' },
  { id: 'n2_filled', label: 'N2 filled' },
  { id: 'n2o_filled', label: 'N2O filled' },
] as const;

/**
 * The simulator's strip: which pad this is, its clock, and the hands of the
 * people around the operator -- the arm key on Sparky's box at the pad, a
 * fresh pad, and the instructor's drawer of faults. Everything else is the
 * console, commanding a rocket that is the flight firmware on a simulated pad
 * (backend/sim).
 */
export function SimStrip() {
  const sim = useMissionControl((s) => s.telemetry.sim);
  const simControl = useMissionControl((s) => s.simControl);
  const active = useTraining((s) => s.active);
  const startPractice = useTraining((s) => s.startPractice);
  const endPractice = useTraining((s) => s.endPractice);
  const navigate = useNavigate();
  const [drawer, setDrawer] = useState(false);
  // The drawer hangs from the strip's bottom edge, wherever the window puts it.
  const bar = useRef<HTMLDivElement>(null);
  const [barBottom, setBarBottom] = useState(0);
  useLayoutEffect(() => {
    if (!drawer || !bar.current) return;
    const el = bar.current;
    const measure = () => setBarBottom(el.getBoundingClientRect().bottom);
    measure();
    window.addEventListener('resize', measure);
    return () => window.removeEventListener('resize', measure);
  }, [drawer]);
  const run = active?.kind === 'practice' ? active : null;
  const marked = run !== null && run.difficulty !== 'free';

  const reset = (preset: (typeof PRESETS)[number]['id']) =>
    // A reset during a marked run starts the run over, marks and all.
    marked && preset === 'empty'
      ? startPractice(run.scenario, run.difficulty)
      : simControl({
          action: 'reset',
          scenario: sim?.scenario ?? 'test',
          preset,
        });

  return (
    <>
      <div ref={bar} className={`${styles.strip} ${styles.sim}`}>
        <strong>Simulation</strong>
        <span>{sim ? ScenarioNames[sim.scenario] : 'Starting'}</span>
        <button
          type="button"
          disabled={!sim}
          onClick={() =>
            simControl({ action: sim?.paused ? 'resume' : 'pause' })
          }
        >
          {sim?.paused ? 'Resume' : 'Pause'}
        </button>
        <span className={styles.stripTime}>
          T+{clock((sim?.timeS ?? 0) * 1000)}
        </span>
        <span className={styles.stripGroup}>
          Speed
          {SIM_SPEEDS.map((speed) => (
            <button
              key={speed}
              type="button"
              disabled={!sim}
              className={sim?.speed === speed ? styles.stripOn : ''}
              onClick={() => simControl({ action: 'speed', value: speed })}
            >
              ×{speed}
            </button>
          ))}
        </span>
        <span className={styles.stripGroup}>
          Pad
          {PRESETS.map((p) => (
            <button
              key={p.id}
              type="button"
              disabled={!sim}
              onClick={() => reset(p.id)}
            >
              {p.label}
            </button>
          ))}
        </span>
        <button
          type="button"
          data-tour="arm-key"
          disabled={!sim}
          className={sim?.sparkyKey ? styles.stripKeyOn : ''}
          aria-pressed={sim?.sparkyKey ?? false}
          onClick={() => simControl({ action: 'key', on: !sim?.sparkyKey })}
        >
          Arm key {sim?.sparkyKey ? 'on' : 'off'}
        </button>

        <span className={styles.stripSpacer} />

        {run && (
          <button
            type="button"
            onClick={() => {
              endPractice();
              navigate(inMode('/train/report'));
            }}
          >
            End run
          </button>
        )}
        <button
          type="button"
          className={drawer ? styles.stripOn : ''}
          aria-pressed={drawer}
          onClick={() => setDrawer(!drawer)}
        >
          Instructor
        </button>
        {/* A tab's mode is fixed when it loads: a full load leaves it. */}
        <a href="/start">Leave simulator</a>
      </div>
      {drawer && (
        <InstructorDrawer top={barBottom} onClose={() => setDrawer(false)} />
      )}
    </>
  );
}

/** What a replay tab was opened on: /replay/fill?file=NAME&t=SECONDS. */
export function replayTarget(search: string): { file: string; t: number } {
  const q = new URLSearchParams(search);
  const t = Number(q.get('t'));
  return { file: q.get('file') ?? '', t: Number.isFinite(t) && t > 0 ? t : 0 };
}

// Opened once per tab, from the URL. A reconnect reopens it through the
// store's reunlock, at the playhead it had reached.
let opened = false;

/**
 * The replay's strip: which recording this is, and its transport. A whole tab
 * is the replay (utils/mode) -- every page shows the recording, nothing
 * commands anything -- and the colour is there because the difference is
 * otherwise invisible: a valve drawn open is open in the recording.
 */
export function ReplayStrip() {
  const replay = useMissionControl((s) => s.telemetry.replay);
  const isConnected = useMissionControl((s) => s.isConnected);
  const openReplay = useMissionControl((s) => s.openReplay);
  const play = useMissionControl((s) => s.playReplay);
  const pause = useMissionControl((s) => s.pauseReplay);
  const seek = useMissionControl((s) => s.seekReplay);
  const setSpeed = useMissionControl((s) => s.setReplaySpeed);

  const { file, t } = replayTarget(window.location.search);

  useEffect(() => {
    if (!isConnected || opened || !file) return;
    opened = true;
    openReplay(file);
    if (t > 0) seek(t * 1000);
  }, [isConnected, file, t, openReplay, seek]);

  const name = (replay.file || file).replace(/^.*\//, '');

  return (
    <div className={`${styles.strip} ${styles.replay}`}>
      <strong>Replay</strong>
      <span className={styles.stripName} title={name}>
        {name || 'No recording named in the address'}
      </span>
      <button
        type="button"
        disabled={!replay.active}
        onClick={replay.playing ? pause : play}
      >
        {replay.playing ? 'Pause' : 'Play'}
      </button>
      <span className={styles.stripTime}>{clock(replay.positionMs)}</span>
      <input
        className={styles.scrub}
        type="range"
        min={0}
        max={Math.max(replay.durationMs, 1)}
        value={replay.positionMs}
        disabled={!replay.active}
        onChange={(e) => seek(e.target.valueAsNumber)}
        aria-label="Playhead"
      />
      <span className={styles.stripTime}>{clock(replay.durationMs)}</span>
      <span className={styles.stripGroup}>
        {REPLAY_SPEEDS.map((s) => (
          <button
            key={s}
            type="button"
            disabled={!replay.active}
            className={replay.speed === s ? styles.stripOn : ''}
            onClick={() => setSpeed(s)}
          >
            ×{s}
          </button>
        ))}
      </span>
      <button type="button" disabled={!name} onClick={() => exportCsv(name)}>
        Export CSV
      </button>
    </div>
  );
}
