import { useCallback, useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';

import { cortexHeard } from '@/utils/cortex';
import { inMode, MODE } from '@/utils/mode';
import { stateName } from '@/utils/models/missionstate';
import { useMissionControl } from '@/utils/store';

import { ThemePicker } from './Shell';
import styles from './SplashPage.module.scss';

// Shown top-left. Bumped by hand: frontend/package.json carries no real version.
const BUILD = 'ARX-MCS v1.0';

function Light({ on, label }: { on: boolean; label: string }) {
  return (
    <span className={styles.status}>
      <i className={on ? styles.on : styles.off} aria-hidden="true" />
      {label}
    </span>
  );
}

/**
 * The front screen, as before the rewrite: the machine saying what it is (no vehicle name since 2026-11-07) and
 * what it can see. The three lights are real -- the backend, the serial link to
 * mission control, and cortex's state, or that there is none. Any key or a
 * click goes on to choosing Bench or Pad.
 */
export default function SplashPage() {
  const navigate = useNavigate();
  const [leaving, setLeaving] = useState(false);
  const isConnected = useMissionControl((s) => s.isConnected);
  const linkUp = useMissionControl((s) => s.telemetry.currentPort.state);
  const heard = useMissionControl((s) => cortexHeard(s.telemetry));
  const state = useMissionControl((s) => s.telemetry.status.obc.state);
  // A simulator has its own pad, and no USB.
  const link = MODE === 'sim' ? isConnected : linkUp;

  // Once only: a held key repeats.
  const left = useRef(false);
  const enter = useCallback(() => {
    if (left.current) return;
    left.current = true;
    setLeaving(true);
    navigate(inMode('/start'));
  }, [navigate]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      // Tab and the like move focus (to the theme button); they are not "go".
      if (e.key === 'Tab' || e.key === 'Shift') return;
      enter();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [enter]);

  return (
    <main className={styles.page}>
      {/* The whole screen is the control: a real button, so a screen reader is
          told what it does. The window listener covers "any key". */}
      <button
        type="button"
        className={styles.hitArea}
        onClick={enter}
        aria-label="Continue to choosing Bench or Pad"
      />

      <header className={styles.top}>
        <span>
          {BUILD}
          {MODE === 'sim' && ' · Simulator'}
        </span>
        <ThemePicker />
      </header>

      <section className={styles.centre}>
        <h1>ARX</h1>
        <div className={styles.rule} />
        <p className={styles.subtitle}>Mission Control System</p>
        <p className={`${styles.prompt} ${leaving ? styles.leaving : ''}`}>
          Press any key to continue
        </p>
      </section>

      <footer className={styles.lights}>
        <Light on={isConnected} label="Systems online" />
        <Light on={link} label="Telemetry ready" />
        <Light on={heard} label={heard ? stateName(state) : 'No data'} />
      </footer>
    </main>
  );
}
