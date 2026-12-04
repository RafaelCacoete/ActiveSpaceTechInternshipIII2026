import { X } from 'lucide-react';
import { useState } from 'react';

import Button from '@/elements/Button';
import Select from '@/elements/Select';
import {
  type FaultName,
  HydraNames,
  NO_SENSOR,
  PressureSignals,
  type SimStatus,
  TempSignals,
} from '@/utils/models/sim';
import { ValveNames } from '@/utils/models/valve';
import { useMissionControl } from '@/utils/store';

import styles from './InstructorDrawer.module.scss';

const VALVES = Object.entries(ValveNames).map(([id, name]) => ({
  id: Number(id),
  name,
}));

function fmt(v: number, digits = 1) {
  return Number.isFinite(v) ? v.toFixed(digits) : '—';
}

/** The plant as it is: what no sensor on the operator's screen says. */
function Truth({ sim }: { sim: SimStatus }) {
  const t = sim.truth;
  const rows: [string, string][] = [
    ['N2O in the tank', `${fmt(t.oxKg)} kg`],
    ['Liquid level', `${fmt(t.liquidLevel * 100, 0)} %`],
    ['Vent plume', t.ventPlume === 'white' ? 'white (full)' : t.ventPlume],
    ['Tank', `${fmt(t.tankBar)} bar · ${fmt(t.tankC)} °C`],
    ['N2 tank (COPV)', `${fmt(t.copvBar)} bar · ${fmt(t.copvC, 0)} °C`],
    [
      'Relief devices',
      `${t.reliefOpen ? 'relief LIFTING' : 'relief shut'} · disk ${
        t.burstDisk ? 'BURST' : `holds to ${fmt(t.burstAtBar)} bar`
      }`,
    ],
    ['Regulator', t.regulatorOk ? 'healthy' : 'weak (INVICTUS II)'],
    ['N2O bottle', `${fmt(t.bottleKg)} kg`],
    ['N2 fill line', `${fmt(t.n2LineBar)} bar`],
    ['N2O fill line', `${fmt(t.n2oLineBar)} bar`],
    [
      'Quick connectors',
      `N2 ${t.n2Connected ? 'on' : 'off'} · N2O ${t.n2oConnected ? 'on' : 'off'}`,
    ],
    [
      'Thrust',
      `${fmt(t.thrustN / 9.81, 0)} kgf${t.burning ? ' · burning' : ''}`,
    ],
    [
      'Motor',
      `Pc ${fmt(t.chamberBar)} bar · ${fmt(t.oxFlowKgS, 2)} kg/s N2O${
        t.of > 0 ? ` · O/F ${fmt(t.of)}` : ''
      } · ${fmt(t.fuelKg, 2)} kg fuel`,
    ],
    [
      'Altitude',
      `${fmt(t.altitudeM, 0)} m · ${fmt(t.velocityMs, 0)} m/s${
        t.offRailMs > 0 ? ` · off the rail at ${fmt(t.offRailMs)} m/s` : ''
      }`,
    ],
  ];
  return (
    <dl className={styles.truth}>
      {rows.map(([k, v]) => (
        <div key={k}>
          <dt>{k}</dt>
          <dd>{v}</dd>
        </div>
      ))}
    </dl>
  );
}

type Picker = { label: string; options: { id: number; name: string }[] };

const TARGETED: Partial<Record<FaultName, Picker>> = {
  stuck_valve: { label: 'Valve', options: VALVES },
  leaky_valve: { label: 'Valve', options: VALVES },
  sensor_dead: {
    label: 'Sensor',
    options: PressureSignals.map((name, id) => ({ id, name })),
  },
  sensor_offset: {
    label: 'Sensor',
    options: PressureSignals.map((name, id) => ({ id, name })),
  },
  hydra_offline: {
    label: 'Board',
    options: HydraNames.map((name, id) => ({ id, name })),
  },
  thermo_dead: {
    label: 'Thermocouple',
    options: TempSignals.map((name, id) => ({ id, name })).filter(
      (o) => !NO_SENSOR.has(o.name)
    ),
  },
};

const FAULTS: { name: FaultName; label: string; help: string }[] = [
  {
    name: 'stuck_valve',
    label: 'Stuck valve',
    help: 'It reads as commanded and does not move.',
  },
  {
    name: 'leaky_valve',
    label: "Valve doesn't seal",
    help: 'Told to close, it stops short of its seat and keeps flowing (the N2O fill, 28 Oct).',
  },
  {
    name: 'sensor_dead',
    label: 'Open wire',
    help: 'A transducer stops reading.',
  },
  {
    name: 'sensor_offset',
    label: 'Sensor off by 5 bar',
    help: 'Reads, and reads wrong.',
  },
  { name: 'tank_leak', label: 'N2O tank leak', help: 'The ullage bleeds.' },
  {
    name: 'hydra_offline',
    label: 'Board loses power',
    help: 'Answers no poll; its solenoids drop (the NO abort valve opens), its servos hold.',
  },
  {
    name: 'thermo_dead',
    label: 'Open thermocouple',
    help: 'Reads nothing.',
  },
  {
    name: 'regulator_weak',
    label: 'Weak regulator',
    help: "Flows what INVICTUS II's did: the tank sags in a burn.",
  },
  {
    name: 'qd_stuck',
    label: 'Sticky quick connectors',
    help: 'The disconnects do not let go.',
  },
  {
    name: 'link_loss',
    label: 'Ground link lost',
    help: 'Mission control hears nothing back.',
  },
  {
    name: 'ematch_dud',
    label: 'Dud e-match',
    help: 'FIRE goes through and nothing lights.',
  },
];

function isOn(sim: SimStatus, name: FaultName, target: number): boolean {
  const f = sim.faults;
  switch (name) {
    case 'stuck_valve':
      return f.StuckValve[target];
    case 'leaky_valve':
      return f.LeakyValve?.[target] ?? false;
    case 'sensor_dead':
      return f.SensorDead[target];
    case 'sensor_offset':
      return f.SensorOffset[target] !== 0;
    case 'tank_leak':
      return f.TankLeakCdA > 0;
    case 'hydra_offline':
      return f.HydraOffline[target];
    case 'link_loss':
      return f.LinkLoss;
    case 'ematch_dud':
      return f.EmatchDud;
    case 'thermo_dead':
      return f.ThermoDead[target];
    case 'regulator_weak':
      return f.RegulatorWeak;
    case 'qd_stuck':
      return f.QDStuck;
  }
}

function FaultRow({
  sim,
  name,
  label,
  help,
}: {
  sim: SimStatus;
  name: FaultName;
  label: string;
  help: string;
}) {
  const simControl = useMissionControl((s) => s.simControl);
  const picker = TARGETED[name];
  const [target, setTarget] = useState(0);
  const on = isOn(sim, name, target);

  return (
    <li className={`${styles.fault} ${on ? styles.on : ''}`}>
      <div className={styles.faultText}>
        <span>{label}</span>
        <small>{help}</small>
      </div>
      {picker && (
        <Select
          label={picker.label}
          items={Object.fromEntries(
            picker.options.map((o) => [String(o.id), o.name])
          )}
          value={String(target)}
          onValueChange={(v) => v !== null && setTarget(Number(v))}
          className={styles.picker}
        >
          {picker.options.map((o) => (
            <Select.Item key={o.id} value={String(o.id)}>
              {o.name}
            </Select.Item>
          ))}
        </Select>
      )}
      <Button
        className={styles.toggle}
        variant={on ? 'destructive' : 'outline'}
        size="xs"
        onClick={() =>
          simControl({
            action: 'fault',
            fault: name,
            target,
            on: !on,
            value: name === 'sensor_offset' ? 5 : undefined,
          })
        }
      >
        {on ? 'Clear' : 'Inject'}
      </Button>
    </li>
  );
}

/**
 * The instructor's side of the simulator: the truth behind the sensors, the
 * faults to break the pad with, and what has happened so far. A trainee is
 * not meant to have it open.
 */
export default function InstructorDrawer({
  top,
  onClose,
}: {
  /** px from the viewport top: just under the sim bar. */
  top: number;
  onClose: () => void;
}) {
  const sim = useMissionControl((s) => s.telemetry.sim);
  const simControl = useMissionControl((s) => s.simControl);

  return (
    <aside
      className={styles.drawer}
      style={{ top: top + 8 }}
      aria-label="Instructor"
    >
      <header>
        <h2>Instructor</h2>
        <Button
          variant="ghost"
          size="icon"
          onClick={onClose}
          title="Close"
          aria-label="Close"
        >
          <X />
        </Button>
      </header>

      {!sim ? (
        <p className={styles.empty}>The pad is starting.</p>
      ) : (
        <>
          <h3>Truth</h3>
          <Truth sim={sim} />

          <h3>Faults</h3>
          <ul className={styles.faults}>
            {FAULTS.map((f) => (
              <FaultRow key={f.name} sim={sim} {...f} />
            ))}
          </ul>
          <div className={styles.row}>
            <Button
              variant="outline"
              size="xs"
              onClick={() => simControl({ action: 'clear_faults' })}
            >
              Clear all faults
            </Button>
            <Button
              variant="outline"
              size="xs"
              onClick={() => simControl({ action: 'reconnect_qd' })}
            >
              Put the quick connectors back
            </Button>
            {sim.truth.burstDisk && (
              <Button
                variant="outline"
                size="xs"
                onClick={() => simControl({ action: 'replace_disk' })}
              >
                Fit a new burst disk
              </Button>
            )}
          </div>

          <h3>Events</h3>
          <ol className={styles.events}>
            {[...(sim.events ?? [])].reverse().map((e, i) => (
              <li key={`${e.t}-${i}`}>
                <span>T+{e.t.toFixed(1)} s</span> {e.text}
              </li>
            ))}
          </ol>
        </>
      )}
    </aside>
  );
}
