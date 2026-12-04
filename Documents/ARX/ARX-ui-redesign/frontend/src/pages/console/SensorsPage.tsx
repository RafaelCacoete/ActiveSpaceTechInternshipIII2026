import HoldButton from '@/components/HoldButton';
import { commands } from '@/utils/commands';
import { MODE } from '@/utils/mode';
import { MissionState, stateName } from '@/utils/models/missionstate';
import type { Reading } from '@/utils/models/telemetry';
import { ValveState } from '@/utils/models/valve';
import { tareAllowed } from '@/utils/navigator';
import { useTelemetry } from '@/utils/source';
import { useMissionControl } from '@/utils/store';

import Shell from './Shell';
import styles from './sheet.module.scss';

const VALVE_WORD: Record<ValveState, string> = {
  [ValveState.Closed]: 'Closed',
  [ValveState.Opened]: 'Open',
  [ValveState.Closing]: 'Closing',
  [ValveState.Opening]: 'Opening',
  [ValveState.ClosingNotAcked]: 'Closing, not acked',
  [ValveState.OpeningNotAcked]: 'Opening, not acked',
  [ValveState.Unknown]: '?',
};

function num(v: Reading, unit: string, decimals = 1) {
  if (v === null || v === undefined || Number.isNaN(v)) {
    return <strong className={styles.none}>No reading</strong>;
  }
  return (
    <strong>
      {v.toFixed(decimals)} {unit}
    </strong>
  );
}

// A flag nothing has reported is "No report", not "No": rocket_data_t carries
// no ematch bits yet, and "not fired" is a claim nothing has made.
function flag(v: boolean | null, yes = 'Yes', no = 'No') {
  if (v === null || v === undefined) {
    return <strong className={styles.none}>No report</strong>;
  }
  return <strong>{v ? yes : no}</strong>;
}

function Row({
  label,
  children,
}: {
  label: string;
  children: React.ReactNode;
}) {
  return (
    <div className={styles.row}>
      <span>{label}</span>
      {children}
    </div>
  );
}

function ValveRow({ label, state }: { label: string; state: ValveState }) {
  const cls =
    state === ValveState.Unknown
      ? styles.warn
      : state === ValveState.Opened
        ? styles.good
        : '';
  return (
    <Row label={label}>
      <strong className={cls}>{VALVE_WORD[state]}</strong>
    </Row>
  );
}

function Card({
  title,
  place,
  children,
}: {
  title: string;
  place?: string;
  children: React.ReactNode;
}) {
  return (
    <article className={styles.card}>
      <header>
        <h3>{title}</h3>
        {place && <span>{place}</span>}
      </header>
      {children}
    </article>
  );
}

/**
 * Every reading cortex reports, by where it is, for checking wiring and
 * sensors on the bench. Commands nothing.
 */
export default function SensorsPage() {
  const s = useTelemetry((t) => t.status);
  const hydras = useTelemetry((t) => t.hydras);
  const nav = s.navigator;
  const hasControl = useMissionControl((m) => m.hasControl);
  const boards = s.boards ?? [];

  return (
    <Shell>
      <div className={styles.sheet}>
        <div className={styles.inner}>
          <header className={styles.head}>
            <div>
              <h1>Sensors</h1>
              <p>Every reading cortex reports, by where it is on the rocket.</p>
            </div>
          </header>

          <section className={styles.section}>
            <h2>Boards</h2>
            {boards.length === 0 ? (
              <p>Cortex has not answered yet.</p>
            ) : (
              <div className={styles.cards}>
                <Card title="Cortex">
                  <Row label="State">
                    <strong
                      className={
                        s.obc.state === MissionState.Abort ? styles.bad : ''
                      }
                    >
                      {stateName(s.obc.state)}
                    </strong>
                  </Row>
                  <Row label="SD log">
                    <strong>
                      {!s.obc.sdLogging
                        ? 'Off'
                        : s.obc.sdWriting
                          ? 'Writing'
                          : 'On, not writing'}
                    </strong>
                  </Row>
                  <Row label="Ground link, RSSI">
                    {num(s.link?.rssiDbm ?? null, 'dBm', 0)}
                  </Row>
                  <Row label="Ground link, SNR">
                    {num(s.link?.snrDb ?? null, 'dB', 1)}
                  </Row>
                </Card>
                <Card title="Answering cortex">
                  {boards.map((b) => (
                    <Row
                      key={b.board}
                      label={b.board.replace(/^Hydra/, 'Hydra ')}
                    >
                      <strong className={b.live ? styles.good : styles.bad}>
                        <i className={styles.dot} />
                        {b.ageS === null
                          ? 'Never heard'
                          : b.live
                            ? 'Answering'
                            : `Silent ${b.saturated ? 'over 25' : b.ageS.toFixed(1)} s`}
                      </strong>
                    </Row>
                  ))}
                </Card>
              </div>
            )}
          </section>

          <section className={styles.section}>
            <h2>Rocket</h2>
            <div className={styles.cards}>
              <Card title="N2O tank, top" place="Hydra UF">
                <ValveRow label="Vent" state={s.hydraUf.ventValve} />
                <ValveRow
                  label="Pressurizing"
                  state={s.hydraUf.pressurizingValve}
                />
                <Row label="T1">{num(s.hydraUf.probeThermo1, '°C')}</Row>
                <Row label="T2">{num(s.hydraUf.probeThermo2, '°C')}</Row>
                <Row label="T3">{num(s.hydraUf.probeThermo3, '°C')}</Row>
                <Row label="Regulator outlet, PI-UF">
                  {num(s.hydraUf.regOutPressure, 'bar', 2)}
                </Row>
                <Row label="N2 tank (COPV)">
                  {num(s.hydraUf.copvPressure, 'bar', 2)}
                </Row>
              </Card>
              <Card title="N2O tank, bottom" place="Hydra LF">
                <ValveRow label="Main" state={s.hydraLf.mainValve} />
                <ValveRow label="Abort" state={s.hydraLf.abortValve} />
                <Row label="T4">{num(s.hydraLf.probeThermo1, '°C')}</Row>
                <Row label="T5">{num(s.hydraLf.probeThermo2, '°C')}</Row>
                <Row label="N2O tank, PI-LF">
                  {num(s.hydraLf.tankBottomPressure, 'bar', 2)}
                </Row>
                <Row label="Chamber, PI-CC">
                  {num(s.hydraLf.chamberPressure, 'bar', 2)}
                </Row>
                <Row label="Chamber temperature">
                  {num(s.hydraLf.chamberTemperature, '°C')}
                </Row>
                <Row label="Injector temperature">
                  {num(s.hydraLf.injectorTemperature, '°C')}
                </Row>
                <Row label="Pressure Main (main valve → injector)">
                  {num(s.hydraLf.mainPressure, 'bar', 2)}
                </Row>
                <Row label="T-Main (main valve → injector)">
                  {num(s.hydraLf.mainTemperature, '°C')}
                </Row>
              </Card>
              <Card title="Recovery" place="Elytra, lift R">
                <Row label="Drogue e-match">
                  {flag(s.elytra.drogueChuteEmatch, 'Fired', 'Not fired')}
                </Row>
                <Row label="Main e-match">
                  {flag(s.elytra.mainChuteEmatch, 'Fired', 'Not fired')}
                </Row>
                <Row label="Lift R main e-match">
                  {flag(s.liftR.mainEmatch, 'Fired', 'Not fired')}
                </Row>
              </Card>
            </div>
          </section>

          <section className={styles.section}>
            <h2>Ground</h2>
            <div className={styles.cards}>
              <Card title="N2 line">
                <ValveRow label="N2 Fill" state={s.hydraFs.n2.fillValve} />
                <ValveRow label="N2 Purge" state={s.hydraFs.n2.purgeValve} />
                <Row label="P1 N2">{num(s.hydraFs.n2.pressure, 'bar', 2)}</Row>
              </Card>
              <Card title="N2O line">
                <ValveRow label="N2O Fill" state={s.hydraFs.n2o.fillValve} />
                <ValveRow label="N2O Purge" state={s.hydraFs.n2o.purgeValve} />
                <Row label="P2 N2O">
                  {num(s.hydraFs.n2o.pressure, 'bar', 2)}
                </Row>
                <Row label="T2 N2O">{num(s.hydraFs.n2o.temperature, '°C')}</Row>
              </Card>
              <Card title="Quick disconnects">
                <ValveRow label="N2 QD" state={s.hydraFs.quickDc.n2Valve} />
                <ValveRow label="N2O QD" state={s.hydraFs.quickDc.n2oValve} />
                <Row label="P2 N2, QD circuit">
                  {num(s.hydraFs.quickDc.pressure, 'bar', 2)}
                </Row>
              </Card>
              <Card title="Loadcells" place="Lift boards">
                <Row label="N2O bottle">
                  {s.liftFs.n2oLoadcell
                    ? num(s.liftFs.n2oLoadcell, 'kg', 2)
                    : // Exactly 0 is a gone board as often as an empty cell: no
                      // lift age is on the wire.
                      num(null, '')}
                </Row>
                <Row label="Thrust cell 1">
                  {num(s.liftR.loadcell1, 'kg', 2)}
                </Row>
                <Row label="Thrust cell 2">
                  {num(s.liftR.loadcell2, 'kg', 2)}
                </Row>
                <Row label="Thrust cell 3">
                  {num(s.liftR.loadcell3, 'kg', 2)}
                </Row>
              </Card>
            </div>
          </section>

          <section className={styles.section}>
            <h2>Navigator</h2>
            <div className={styles.cards}>
              <Card
                title="Status"
                place={
                  nav.ageS === null
                    ? 'never heard'
                    : `heard ${nav.ageS.toFixed(1)} s ago`
                }
              >
                <Row label="Answering">{flag(nav.live)}</Row>
                <Row label="IMU">{flag(nav.imuOk, 'OK', 'Not OK')}</Row>
                <Row label="BMP280">{flag(nav.baro1Ok, 'OK', 'Not OK')}</Row>
                <Row label="BMP388">{flag(nav.baro2Ok, 'OK', 'Not OK')}</Row>
                <Row label="GPS">
                  {flag(
                    nav.gpsTalking ? nav.gpsFix : false,
                    'Fix',
                    nav.gpsTalking ? 'Talking, no fix' : 'Silent'
                  )}
                </Row>
                <Row label="Filter">
                  {flag(nav.filterValid, 'Valid', 'Not valid')}
                </Row>
                <Row label="Tared">{flag(nav.tared)}</Row>
                {MODE !== 'replay' && nav.live && tareAllowed(s.obc.state) && (
                  <HoldButton
                    variant="outline"
                    disabled={!hasControl}
                    onConfirm={commands.tare}
                  >
                    Hold to tare
                  </HoldButton>
                )}
              </Card>
              <Card title="IMU" place="MPU6500">
                <Row label="Accel X">{num(nav.imu.accelX, 'g', 3)}</Row>
                <Row label="Accel Y">{num(nav.imu.accelY, 'g', 3)}</Row>
                <Row label="Accel Z">{num(nav.imu.accelZ, 'g', 3)}</Row>
                <Row label="Gyro X">{num(nav.imu.gyroX, '°/s', 2)}</Row>
                <Row label="Gyro Y">{num(nav.imu.gyroY, '°/s', 2)}</Row>
                <Row label="Gyro Z">{num(nav.imu.gyroZ, '°/s', 2)}</Row>
                <Row label="Attitude w x y z">
                  {nav.orientation ? (
                    <strong>
                      {[
                        nav.orientation.w,
                        nav.orientation.x,
                        nav.orientation.y,
                        nav.orientation.z,
                      ]
                        .map((v) => v.toFixed(3))
                        .join(' ')}
                    </strong>
                  ) : (
                    num(null, '')
                  )}
                </Row>
              </Card>
              <Card title="Barometers and filter">
                <Row label="BMP280 pressure">
                  {num(nav.baro1.pressure, 'hPa', 2)}
                </Row>
                <Row label="BMP280 temperature">
                  {num(nav.baro1.temperature, '°C')}
                </Row>
                <Row label="BMP388 pressure">
                  {num(nav.baro2.pressure, 'hPa', 2)}
                </Row>
                <Row label="BMP388 temperature">
                  {num(nav.baro2.temperature, '°C')}
                </Row>
                <Row label="Altitude above pad">
                  {num(nav.kalman.altitude, 'm')}
                </Row>
                <Row label="Vertical speed">
                  {num(nav.kalman.velocityZ, 'm/s')}
                </Row>
                <Row label="Vertical acceleration">
                  {num(nav.kalman.accelerationZ, 'g', 2)}
                </Row>
              </Card>
              <Card title="GPS">
                <Row label="Latitude">{num(nav.gps.latitude, '°', 6)}</Row>
                <Row label="Longitude">{num(nav.gps.longitude, '°', 6)}</Row>
                <Row label="Altitude">{num(nav.gps.altitude, 'm')}</Row>
                <Row label="Ground speed">
                  {num(nav.gps.horizontalVelocity, 'm/s')}
                </Row>
                <Row label="Satellites">{num(nav.gps.satCount, '', 0)}</Row>
                <Row label="HDOP">{num(nav.gps.hdop, '', 1)}</Row>
                <Row label="Time">
                  {nav.gps.time === null ? (
                    num(null, '')
                  ) : (
                    <strong>
                      {new Date(nav.gps.time * 1000)
                        .toISOString()
                        .slice(11, 19)}{' '}
                      UTC
                    </strong>
                  )}
                </Row>
              </Card>
            </div>
          </section>

          {hydras && Object.keys(hydras).length > 0 && (
            <section className={styles.section}>
              <h2>Hydras on the bench</h2>
              <p>
                What a hydra reports when asked directly: its raw ADC counts,
                because only cortex knows which transducer is on an input.
              </p>
              <div className={styles.cards}>
                {Object.entries(hydras).map(([id, h]) => (
                  <Card key={id} title={h.board || id}>
                    {h.pressureCounts.map((c, i) => (
                      <Row key={`p${i + 1}`} label={`Pressure ${i + 1}`}>
                        {num(c, 'counts', 0)}
                      </Row>
                    ))}
                    {h.temperatures.map((c, i) => (
                      <Row key={`t${i + 1}`} label={`Temperature ${i + 1}`}>
                        {num(c, '°C')}
                      </Row>
                    ))}
                    {h.channels.map((on, i) => (
                      <Row
                        key={`c${i + 1}`}
                        label={i < 3 ? `Valve ${i + 1}` : `Servo ${i - 2}`}
                      >
                        <strong>
                          {on ? 'Commanded open' : 'Commanded closed'}
                        </strong>
                      </Row>
                    ))}
                  </Card>
                ))}
              </div>
            </section>
          )}
        </div>
      </div>
    </Shell>
  );
}
