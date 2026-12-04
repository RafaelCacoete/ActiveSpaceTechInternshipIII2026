import { Link } from 'react-router-dom';

import HoldButton from '@/components/HoldButton';
import { commands } from '@/utils/commands';
import { useStaleSeconds } from '@/utils/freshness';
import { inMode, MODE } from '@/utils/mode';
import { tareAllowed } from '@/utils/navigator';
import { preflightChecks } from '@/utils/preflight';
import { useTelemetry } from '@/utils/source';
import { useMissionControl } from '@/utils/store';

import styles from './console.module.scss';
import { NeedsControl } from './parts';
import Shell from './Shell';

// What to do about a check that is not passing, by its name.
const FIX: Record<string, string> = {
  Backend: 'Start ARX on this computer.',
  'Mission control': 'Plug it in, or pick its port above.',
  Cortex: 'Power the rocket and check the antennas.',
  'Cortex in Idle': 'Stop what is running first.',
  Boards: "Check that board's power and its bus cable.",
  Routing: 'Cortex has not sent its wiring. Wait, or reconnect.',
  Pressures: "Check that transducer's plug.",
  'Tank probes': "Check that thermocouple's plug.",
  Valves: 'Close them before the fill starts.',
  Control: 'Press Take control, top right.',
  // Recording, SD log and Navigator are fixed on their own card when they can
  // be: these are for when they cannot.
  'SD log': 'Cortex has no file open: check the card in cortex.',
  Navigator: 'Check its power and its cable to cortex.',
  GPS: 'It needs open sky and a few minutes.',
};

const ORDER = { fail: 0, warn: 1, ok: 2 } as const;

// The chain to the rocket, in order. While a link of it is down, every check
// that reads the rocket fails for that one reason, and has no fix of its own.
const CHAIN = ['Backend', 'Mission control', 'Cortex'];
const OWN = new Set([...CHAIN, 'Control', 'Recording']);

/**
 * Go or no-go before anything moves. It reads, and fixes on the card itself
 * what a click can: the SD log, the recording and the navigator's tare.
 */
export default function PreflightPage() {
  const telemetry = useTelemetry((t) => t);
  const backend = useMissionControl((s) => s.isConnected);
  const control = useMissionControl((s) => s.hasControl);
  const stale = useStaleSeconds();

  const checks = preflightChecks(telemetry, {
    backend,
    stale,
    control,
    live: MODE === 'live',
  });
  // What holds the test first, then what to look at, then what is fine.
  const sorted = [...checks].sort((a, b) => ORDER[a.level] - ORDER[b.level]);
  const fails = checks.filter((c) => c.level === 'fail');
  const warns = checks.filter((c) => c.level === 'warn');
  const go = fails.length === 0;
  const root = CHAIN.map((n) => checks.find((c) => c.name === n)).find(
    (c) => c && c.level !== 'ok'
  );
  // Past the broken link of the chain, and everything that reads the rocket.
  const follows = (name: string) =>
    root !== undefined &&
    name !== root.name &&
    (!OWN.has(name) || CHAIN.indexOf(name) > CHAIN.indexOf(root.name));
  const holding = fails.filter((c) => !follows(c.name));
  const nav = telemetry.status.navigator;
  const canTare =
    MODE !== 'replay' && nav.live && tareAllowed(telemetry.status.obc.state);
  const sdLogging = telemetry.status.obc.sdLogging;
  const setSdLog = useMissionControl((s) => s.setSdLog);
  const startLocalLog = useMissionControl((s) => s.startLocalLog);

  // The fix, on the card that asks for it (Alex, 2026-11-10).
  const action = (name: string): React.ReactNode => {
    if (MODE === 'replay') return null;
    if (name === 'SD log' && !sdLogging) {
      return (
        <button
          type="button"
          className={styles.checkAction}
          disabled={!control}
          onClick={() => setSdLog(true)}
        >
          Start SD log
        </button>
      );
    }
    if (name === 'Navigator' && canTare) {
      return (
        <HoldButton
          className={styles.checkAction}
          variant="outline"
          disabled={!control}
          onConfirm={commands.tare}
        >
          Hold to tare
        </HoldButton>
      );
    }
    if (name === 'Recording') {
      return (
        <button
          type="button"
          className={styles.checkAction}
          onClick={startLocalLog}
        >
          Record
        </button>
      );
    }
    return null;
  };

  return (
    <Shell>
      <div className={styles.page}>
        <section className={styles.left}>
          <div className={styles.heroWrap}>
            <div className={`${styles.action} ${go ? '' : styles.abort}`}>
              <h2>Preflight</h2>
              <h1 className={`${styles.goWord} ${go ? styles.goOk : ''}`}>
                {go ? 'GO' : 'NO GO'}
              </h1>
              <p className={styles.vessel}>
                {root
                  ? `Start with ${root.name}: the rest follows from it`
                  : holding.length
                    ? `${holding.length} ${holding.length === 1 ? 'thing holds' : 'things hold'} the test`
                    : warns.length
                      ? `Nothing holds the test, ${warns.length} to look at`
                      : 'Every check passes'}
              </p>
            </div>
          </div>
          <div className={styles.detail}>
            <NeedsControl />
          </div>
          <div className={styles.bottom}>
            <Link className={styles.stop} to={inMode('/test')}>
              Leak test
            </Link>
            <Link className={styles.primary} to={inMode('/fill')}>
              Go to Fill
            </Link>
          </div>
        </section>

        <section className={styles.right}>
          <ul className={styles.checks}>
            {sorted.map((c) => {
              const waits = c.level !== 'ok' && follows(c.name);
              return (
                <li
                  key={c.name}
                  className={waits ? styles.waits : styles[c.level]}
                >
                  <i aria-hidden="true">
                    {waits
                      ? '…'
                      : c.level === 'ok'
                        ? '✓'
                        : c.level === 'warn'
                          ? '!'
                          : '✕'}
                  </i>
                  <b>{c.name}</b>
                  <span>{waits ? `Waiting on ${root?.name}` : c.detail}</span>
                  {c.level !== 'ok' &&
                    !waits &&
                    (action(c.name) ?? (FIX[c.name] && <em>{FIX[c.name]}</em>))}
                </li>
              );
            })}
          </ul>
        </section>
      </div>
    </Shell>
  );
}
