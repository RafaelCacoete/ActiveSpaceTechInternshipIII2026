import { MODE } from '@/utils/mode';
import { useMissionControl } from '@/utils/store';

import styles from './PortPicker.module.scss';

/**
 * Which USB serial port mission control is on: pick one, or search for the one
 * that answers. The backend also connects by itself when a scan finds mission
 * control answering and it holds no port that does. Live tabs only; changing
 * the port needs control, which the header's lock gives.
 */
export default function PortPicker() {
  const current = useMissionControl((s) => s.telemetry.currentPort);
  const ports = useMissionControl((s) => s.telemetry.availablePorts);
  const hasControl = useMissionControl((s) => s.hasControl);
  const update = useMissionControl((s) => s.updateSerialPort);
  if (MODE !== 'live') return null;

  // The port in use is not in the scan (it is not probed while held).
  const names = [
    ...new Set([
      ...(current.port ? [current.port] : []),
      ...ports.map((p) => p.port),
    ]),
  ];
  const answers = (name: string) =>
    name === current.port
      ? current.state
      : (ports.find((p) => p.port === name)?.state ?? false);

  return (
    <div className={`${styles.picker} ${hasControl ? '' : styles.off}`}>
      <label>
        <span>Mission control</span>
        <select
          value={current.port ?? ''}
          disabled={!hasControl || names.length === 0}
          onChange={(e) => e.target.value && update(e.target.value)}
        >
          {!current.port && (
            <option value="">
              {names.length ? 'Pick a port' : 'No ports found'}
            </option>
          )}
          {names.map((n) => (
            <option key={n} value={n}>
              {n} {answers(n) ? '(answers)' : '(no answer)'}
            </option>
          ))}
        </select>
      </label>
      <button
        type="button"
        disabled={!hasControl || current.state}
        title={
          current.state ? 'Mission control already answers' : 'Probe every port'
        }
        onClick={() => update('find')}
      >
        Search
      </button>
    </div>
  );
}
