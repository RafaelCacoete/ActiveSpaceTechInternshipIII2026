import { Check, Palette } from 'lucide-react';
import { useEffect, useState } from 'react';
import { Link, useLocation } from 'react-router-dom';

import ControlLock from '@/components/ControlLock';
import { commands } from '@/utils/commands';
import { cortexHeard } from '@/utils/cortex';
import { useStaleSeconds } from '@/utils/freshness';
import { linkWord, stageOfState } from '@/utils/insights';
import { inMode, MODE, modeTitle, stripMode } from '@/utils/mode';
import { MissionState, stateName } from '@/utils/models/missionstate';
import { type Profile, shouldAutoRecord, useProfile } from '@/utils/profile';
import { useMissionControl } from '@/utils/store';
import { THEMES, ThemeNames, useTheme } from '@/utils/theme';

import Advisor from './Advisor';
import PortPicker from './PortPicker';
import styles from './Shell.module.scss';
import { ReplayStrip, SimStrip } from './Strips';

// What each way of working offers, in the order it happens.
const STAGES: Record<Profile, { to: string; label: string }[]> = {
  pad: [
    { to: '/preflight', label: 'Preflight' },
    { to: '/fill', label: 'Fill' },
    { to: '/arm', label: 'Arm & Fire' },
    { to: '/flight', label: 'Flight' },
    { to: '/recovery', label: 'Recovery' },
    { to: '/review', label: 'Review' },
  ],
  bench: [
    { to: '/fill', label: 'Console' },
    { to: '/test', label: 'Tests' },
    { to: '/sensors', label: 'Sensors' },
    { to: '/config', label: 'Config' },
    { to: '/review', label: 'Review' },
  ],
};

/** Applies the chosen theme to the document. */
export function useAppliedTheme() {
  const theme = useTheme((s) => s.theme);
  useEffect(() => {
    document.documentElement.dataset.theme = theme;
  }, [theme]);
}

/** One button: each press moves to the next theme, and it says which is on. */
export function ThemePicker() {
  const theme = useTheme((s) => s.theme);
  const setTheme = useTheme((s) => s.setTheme);
  const next = THEMES[(THEMES.indexOf(theme) + 1) % THEMES.length];
  return (
    <button
      type="button"
      className={styles.theme}
      data-theme-next={next}
      title={`Theme: ${ThemeNames[theme]}. Click for ${ThemeNames[next]}.`}
      aria-label={`Theme: ${ThemeNames[theme]}. Switch to ${ThemeNames[next]}.`}
      onClick={() => setTheme(next)}
    >
      <Palette aria-hidden="true" />
    </button>
  );
}

let autoRecordStarted = false;

function useAutoRecord(profile: Profile) {
  const hasControl = useMissionControl((s) => s.hasControl);
  const portUp = useMissionControl((s) => s.telemetry.currentPort.state);
  const recording = useMissionControl((s) => s.telemetry.recording);
  const startLocalLog = useMissionControl((s) => s.startLocalLog);

  useEffect(() => {
    if (profile !== 'pad') autoRecordStarted = false;
    if (
      shouldAutoRecord({
        profile,
        live: MODE === 'live',
        hasControl,
        portUp,
        recording,
        alreadyStarted: autoRecordStarted,
      })
    ) {
      autoRecordStarted = true;
      startLocalLog();
    }
  }, [profile, hasControl, portUp, recording, startLocalLog]);
}

/** Both logs, and whether they are running: a test nobody recorded is lost. */
function Logs() {
  const recording = useMissionControl((s) => s.telemetry.recording);
  const sdLogging = useMissionControl((s) => s.telemetry.status.obc.sdLogging);
  const sdWriting = useMissionControl((s) => s.telemetry.status.obc.sdWriting);
  const startLocalLog = useMissionControl((s) => s.startLocalLog);
  const stopLocalLog = useMissionControl((s) => s.stopLocalLog);
  const setSdLog = useMissionControl((s) => s.setSdLog);

  const sdOn = sdLogging && sdWriting;
  return (
    <>
      <button
        type="button"
        className={`${styles.chip} ${recording ? styles.chipOk : styles.chipWarn}`}
        aria-pressed={recording}
        title={
          recording ? 'ARX is recording. Click to stop.' : 'Click to record'
        }
        onClick={recording ? stopLocalLog : startLocalLog}
      >
        <i aria-hidden="true" />
        {recording ? 'Recording' : 'Not recording'}
      </button>
      <button
        type="button"
        className={`${styles.chip} ${sdOn ? styles.chipOk : sdLogging ? styles.chipWarn : styles.chipOff}`}
        aria-pressed={sdLogging}
        title={
          sdLogging
            ? "Cortex's SD log. Click to stop it."
            : "Click to start cortex's SD log"
        }
        onClick={() => setSdLog(!sdLogging)}
      >
        <i aria-hidden="true" />
        {!sdLogging ? 'SD off' : sdWriting ? 'SD on' : 'SD not writing'}
      </button>
    </>
  );
}

// ABORT turns into EXIT ABORT under the operator's finger. A second click meant
// for ABORT must not land on it and shut the abort valve again.
const EXIT_GUARD_MS = 2000;

// When cortex entered Abort, watched from the store: the guard belongs to the
// abort, not to the page, or changing page would start it over.
let abortSince: number | null = null;
useMissionControl.subscribe((s) => {
  const aborted = s.telemetry.status.obc.state === MissionState.Abort;
  if (!aborted) abortSince = null;
  else abortSince ??= performance.now();
});

/** ABORT, or the way out of it: STOP, which cortex takes from every state. */
function AbortButton() {
  const state = useMissionControl((s) => s.telemetry.status.obc.state);
  const hasControl = useMissionControl((s) => s.hasControl);
  const aborted = state === MissionState.Abort;
  const [exitReady, setExitReady] = useState(false);

  useEffect(() => {
    setExitReady(false);
    if (!aborted) return;
    const left = EXIT_GUARD_MS - (performance.now() - (abortSince ?? 0));
    const id = window.setTimeout(() => setExitReady(true), Math.max(left, 0));
    return () => window.clearTimeout(id);
  }, [aborted]);

  return aborted ? (
    <button
      type="button"
      data-tour="abort"
      className={styles.exitAbort}
      disabled={!hasControl || !exitReady}
      onClick={(e) => {
        e.currentTarget.blur();
        commands.stop('Exit abort');
      }}
    >
      EXIT ABORT
    </button>
  ) : (
    <button
      type="button"
      data-tour="abort"
      className={styles.abort}
      disabled={!hasControl}
      onClick={(e) => {
        // Or Space or Enter would send it again: one click is one abort.
        e.currentTarget.blur();
        commands.abort();
      }}
    >
      ABORT
    </button>
  );
}

/** How a state should feel at a glance: quiet, working, live, or wrong. */
function stateTone(state: MissionState): string {
  if (state === MissionState.Abort) return styles.stateAbort;
  if (state === MissionState.Idle) return '';
  if (state < MissionState.Armed) return styles.stateBusy;
  return state === MissionState.Recovery ? styles.stateBusy : styles.stateHot;
}

/** The link in a word: the first thing that is wrong, or that all is heard. */
function LinkChip({ stale }: { stale: number | null }) {
  const isConnected = useMissionControl((s) => s.isConnected);
  const portUp = useMissionControl((s) => s.telemetry.currentPort.state);
  // The port in use is not in the scan, which skips it.
  const portsSeen = useMissionControl(
    (s) =>
      Boolean(s.telemetry.currentPort.port) ||
      s.telemetry.availablePorts.length > 0
  );
  const heard = useMissionControl((s) => cortexHeard(s.telemetry));
  const link = useMissionControl((s) => s.telemetry.status.link);
  if (MODE === 'replay') return null;

  // Two links, and only the second reaches a rocket: the page to the backend,
  // and the backend to mission control over USB.
  let tone = styles.chipOk;
  let text = 'Link';
  let title = 'Cortex is answering';
  if (!isConnected) {
    tone = styles.chipCrit;
    text = 'No backend';
    title = 'The ARX backend is not answering';
  } else if (MODE === 'live' && !portUp) {
    tone = styles.chipCrit;
    text = portsSeen ? 'No answer' : 'No board on USB';
    title = portsSeen
      ? 'A port is there, and cortex is not answering on it'
      : 'Plug mission control in';
  } else if (!heard) {
    tone = styles.chipWarn;
    text = 'Waiting for cortex';
    title = 'No answer yet';
  } else if (stale !== null) {
    tone = styles.chipCrit;
    text = `Silent ${stale.toFixed(0)} s`;
    title = 'Cortex stopped answering';
  } else if (MODE === 'live') {
    const word = linkWord(link?.rssiDbm, link?.snrDb);
    if (word) text = `Link ${word.toLowerCase()}`;
    if (word === 'Weak') tone = styles.chipWarn;
    if (link?.rssiDbm != null) {
      title = `Cortex hears mission control at ${link.rssiDbm.toFixed(0)} dBm`;
    }
  }
  return (
    <span
      className={`${styles.chip} ${styles.chipStatic} ${tone}`}
      title={title}
    >
      <i aria-hidden="true" />
      {text}
    </span>
  );
}

/** The frame of every new screen: where you are, the state, and Abort. */
export default function Shell({ children }: { children: React.ReactNode }) {
  useAppliedTheme();
  const { pathname } = useLocation();
  const page = stripMode(pathname);
  const profile = useProfile((s) => s.profile);
  const state = useMissionControl((s) => s.telemetry.status.obc.state);
  const heard = useMissionControl((s) => cortexHeard(s.telemetry));
  const stale = useStaleSeconds();
  useAutoRecord(profile);
  const stages = STAGES[profile];
  const current = stages.findIndex((s) => s.to === page);
  // Where the rocket itself is on the journey, whatever page is open.
  const rocketAt = heard ? stageOfState(state) : null;
  const rocketIndex = stages.findIndex((s) => s.to === rocketAt);
  const journey = profile === 'pad';
  const title = modeTitle(pathname);

  return (
    <main className={styles.shell}>
      <header className={styles.top}>
        <div className={styles.brandArea}>
          {/* The way back to choosing Bench or Pad, closed while anything is running. */}
          {state === MissionState.Idle ? (
            <Link to={inMode('/start')} className={styles.brand}>
              <b>ARX{title && <em> {title}</em>}</b>
              <span>{profile === 'pad' ? 'Pad' : 'Bench'}</span>
            </Link>
          ) : (
            <span
              className={styles.brand}
              title={`Cortex is in ${stateName(state)}: back to Idle to change mode`}
            >
              <b>ARX{title && <em> {title}</em>}</b>
              <span>{profile === 'pad' ? 'Pad' : 'Bench'}</span>
            </span>
          )}
          {/* Well away from Abort, which fires on one click. */}
          <ThemePicker />
        </div>

        <nav
          className={`${styles.stages} ${journey ? styles.journey : ''}`}
          aria-label={journey ? 'Mission stages' : 'Pages'}
        >
          {stages.map((s, i) => {
            const here = i === rocketIndex;
            // Review is where a mission is looked back on, not a step of it.
            const numbered = journey && s.to !== '/review';
            const passed = numbered && rocketIndex > i;
            return (
              <Link
                key={s.label}
                to={inMode(s.to)}
                className={`${i === current ? styles.stageOn : ''} ${here ? styles.stageHere : ''}`}
                aria-current={i === current ? 'page' : undefined}
                title={here ? `Cortex is in ${stateName(state)}` : undefined}
              >
                {numbered && (
                  <b aria-hidden="true">{passed ? <Check /> : i + 1}</b>
                )}
                {s.label}
              </Link>
            );
          })}
        </nav>

        <div className={styles.right}>
          <LinkChip stale={stale} />
          {/* Idle is cortex's word: before it answers, nothing is known. */}
          {/* Before cortex answers there is no state: the link chip says why. */}
          {heard && (
            <span
              data-tour="cortex-state"
              className={`${styles.state} ${stateTone(state)}`}
            >
              {stateName(state)}
            </span>
          )}
          {MODE !== 'replay' && <Logs />}
          {MODE === 'live' && <ControlLock />}
          {MODE !== 'replay' && <AbortButton />}
        </div>
      </header>

      {MODE === 'sim' && <SimStrip />}
      {MODE === 'replay' && <ReplayStrip />}
      {MODE === 'live' && (
        <div className={`${styles.strip} ${styles.live}`}>
          <PortPicker />
        </div>
      )}

      {stale !== null && (
        <div className={styles.staleBar} role="alert">
          No answer from cortex for {stale.toFixed(0)} s. These readings are
          old.
        </div>
      )}

      <div
        className={`${styles.body} ${stale !== null ? styles.bodyStale : ''}`}
      >
        {children}
      </div>
      <Advisor />
    </main>
  );
}
