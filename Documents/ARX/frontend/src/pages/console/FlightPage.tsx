import { useMemo } from 'react';
import { Link } from 'react-router-dom';

import MapsPanel from '@/panels/MapsPanel';
import Rocket3DPanel from '@/panels/Rocket3DPanel';
import { cortexHeard, NO_DATA } from '@/utils/cortex';
import { inMode } from '@/utils/mode';
import { MissionState, stateName } from '@/utils/models/missionstate';
import { gpsClock, navigatorStatus } from '@/utils/navigator';
import { useChartHistory, useTelemetry } from '@/utils/source';

import styles from './console.module.scss';
import { BoardRow, fmtBar, Hero, Stat, seriesOf } from './parts';
import Shell from './Shell';
import TraceChart from './TraceChart';

const WINDOW_S = 300;

export default function FlightPage() {
  const status = useTelemetry((t) => t.status);
  const heard = useTelemetry(cortexHeard);
  const history = useChartHistory();
  const nav = status.navigator;
  const k = nav.kalman;
  const state = status.obc.state;

  const altitude = useMemo(
    () => seriesOf(history, WINDOW_S, (h) => h.altitude),
    [history]
  );
  const velocity = useMemo(
    () => seriesOf(history, WINDOW_S, (h) => h.velocityZ),
    [history]
  );

  // The flight's own records, from what this page has seen of it.
  const peak = useMemo(() => {
    let alt: number | null = null;
    let speed: number | null = null;
    for (const h of history) {
      if (h.altitude !== null && (alt === null || h.altitude > alt)) {
        alt = h.altitude;
      }
      if (h.velocityZ !== null && (speed === null || h.velocityZ > speed)) {
        speed = h.velocityZ;
      }
    }
    return { alt, speed };
  }, [history]);

  const navState = navigatorStatus(nav);
  const chute = (fired: boolean | null) =>
    fired === null ? '—' : fired ? 'Fired' : 'Safe';

  return (
    <Shell>
      <div className={styles.page}>
        <section className={styles.left}>
          <div className={styles.heroWrap}>
            <Hero
              title={heard ? stateName(state) : NO_DATA}
              value={fmtBar(k.altitude ?? nav.gps.altitude, 0)}
              unit="m"
              name="Altitude"
              alert={navState.ok ? null : `Navigator ${navState.label}`}
              over={!navState.ok}
              danger={state === MissionState.Abort}
            />
          </div>
          <div className={styles.flightStats}>
            <Stat label="Vertical speed" value={`${fmtBar(k.velocityZ)} m/s`} />
            <Stat label="Acceleration" value={`${fmtBar(k.accelerationZ)} g`} />
            <Stat label="Highest so far" value={`${fmtBar(peak.alt, 0)} m`} />
            <Stat label="Fastest so far" value={`${fmtBar(peak.speed)} m/s`} />
            <Stat
              label="Drogue"
              value={chute(status.elytra.drogueChuteEmatch)}
            />
            <Stat label="Main" value={chute(status.elytra.mainChuteEmatch)} />
            <Stat
              label="N2O tank"
              value={`${fmtBar(status.hydraLf.tankBottomPressure)} bar`}
            />
            <Stat
              label="Chamber"
              value={`${fmtBar(status.hydraLf.chamberPressure)} bar`}
            />
            <Stat label="GPS time" value={gpsClock(nav.gps.time)} />
            <Stat
              label="Satellites"
              value={nav.gps.satCount === null ? '—' : String(nav.gps.satCount)}
            />
          </div>
          <div className={styles.bottom}>
            <Link className={styles.primary} to={inMode('/recovery')}>
              Go to Recovery
            </Link>
          </div>
        </section>

        <section className={styles.right}>
          <div className={styles.scene}>
            <BoardRow />
            <div className={styles.sceneRocket}>
              <Rocket3DPanel transparent />
            </div>
            <div className={styles.sceneMap}>
              <MapsPanel />
            </div>
          </div>
          <div className={styles.charts}>
            <TraceChart
              points={altitude}
              label="Altitude, m"
              unit="m"
              decimals={0}
              lastS={WINDOW_S}
            />
            <TraceChart
              points={velocity}
              label="Vertical speed, m/s"
              unit="m/s"
              decimals={1}
              lastS={WINDOW_S}
            />
          </div>
        </section>
      </div>
    </Shell>
  );
}
