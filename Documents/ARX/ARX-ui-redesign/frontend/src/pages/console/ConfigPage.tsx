import { useEffect, useState } from 'react';

import HoldButton from '@/components/HoldButton';
import Button from '@/elements/Button';
import { MissionState, MissionStateNames } from '@/utils/models/missionstate';
import {
  type BoardInfo,
  HYDRA_INPUTS,
  HYDRA_OUTPUTS,
  HYDRAS,
  KIND_NAMES,
  LIFTS,
  LOADCELLS,
  type Routing,
  SIGNAL_NAMES,
  type SignalKind,
} from '@/utils/models/routing';
import { useProfile } from '@/utils/profile';
import {
  assign,
  changeCount,
  hydraIdOfRole,
  occupant,
  sameRouting,
  setHydraRole,
  unrouted,
} from '@/utils/routing';
import { useMissionControl } from '@/utils/store';

import styles from './config.module.scss';
import Shell from './Shell';
import sheet from './sheet.module.scss';

const ALL_BOARDS = [...HYDRAS, ...LIFTS];

const boardName = (id: number | null) =>
  ALL_BOARDS.find((b) => b.id === id)?.name ?? '';

// "Hydra UF Valve 1", for saying where a signal currently is.
function channelName(kind: SignalKind, board: number, channel: number) {
  const names =
    kind === 'valves'
      ? HYDRA_OUTPUTS
      : kind === 'weights'
        ? LOADCELLS
        : HYDRA_INPUTS;
  return `${boardName(board)} ${names[channel]}`;
}

/**
 * Which signal is wired to which board and channel.
 *
 * The hydras' roles come first: each physical hydra has a fixed ID, and which
 * role it plays is part of the same table. Roles are what the cards below name.
 *
 * Organised by board because that is what someone standing at the harness is
 * checking -- "what is in UF's valve 2" -- while cortex stores the same thing
 * by signal. Picking a signal for a channel moves it there: it leaves wherever
 * it was, and whatever was on that channel is left unplugged. One signal, one
 * place, so a table cortex would refuse cannot be built here.
 *
 * Edits are a draft until applied. Apply replaces cortex's whole table, only
 * in Idle (cortex refuses it otherwise), behind a hold. What the page shows
 * afterwards is what cortex answers with, not what was sent.
 */
export default function ConfigPage() {
  const live = useMissionControl((s) => s.telemetry.routing ?? null);
  const state = useMissionControl((s) => s.telemetry.status.obc.state);
  const hasControl = useMissionControl((s) => s.hasControl);
  const pad = useProfile((s) => s.profile === 'pad');
  const boards = useMissionControl((s) => s.telemetry.status.boards);
  const getRouting = useMissionControl((s) => s.getRouting);
  const setRouting = useMissionControl((s) => s.setRouting);

  // null: follow cortex. A draft exists only once somebody edits.
  const [draft, setDraft] = useState<Routing | null>(null);
  const shown = draft ?? live;

  // Once cortex is running the draft, it is not a draft any more.
  useEffect(() => {
    if (draft && live && sameRouting(draft, live)) setDraft(null);
  }, [draft, live]);

  const changes = draft && live ? changeCount(draft, live) : 0;
  const idle = state === MissionState.Idle;

  let blocked: string | null = null;
  if (pad)
    blocked =
      'Pad: the wiring is read-only. Choose Bench on the start screen to edit it.';
  else if (!live)
    blocked =
      'Cortex has not reported its wiring. A cortex built before routing config existed never will.';
  else if (!hasControl) blocked = 'Unlock control to edit the wiring.';
  else if (!idle)
    blocked = `Cortex is in ${MissionStateNames[state]}. The wiring only changes in Idle.`;

  const editable = blocked === null;

  const edit = (
    kind: SignalKind,
    board: number,
    channel: number,
    signal: number | null
  ) => {
    if (!shown) return;
    setDraft(assign(shown, kind, board, channel, signal));
  };

  const slot = (
    kind: SignalKind,
    board: number,
    channel: number,
    label: string
  ) =>
    shown ? (
      <Slot
        key={`${kind}-${channel}`}
        label={label}
        kind={kind}
        board={board}
        channel={channel}
        shown={shown}
        live={live}
        disabled={!editable}
        onChange={edit}
      />
    ) : (
      <EmptySlot key={`${kind}-${channel}`} label={label} />
    );

  const health = (b: BoardInfo) =>
    boards?.find((h) => h.board === b.healthName);

  const missing = shown ? unrouted(shown) : [];

  return (
    <Shell>
      <div className={sheet.sheet}>
        <div className={sheet.inner}>
          <header className={sheet.head}>
            <div>
              <h1>Wiring</h1>
              <p>
                Which board and channel each valve, sensor and loadcell is on.
              </p>
            </div>
            <div className={sheet.actions}>
              <span>
                {changes > 0
                  ? `${changes} change${changes === 1 ? '' : 's'} not applied`
                  : live
                    ? 'Matches cortex'
                    : ''}
              </span>
              <Button variant="outline" onClick={getRouting}>
                Read from cortex
              </Button>
              <Button
                variant="outline"
                onClick={() => setDraft(null)}
                disabled={changes === 0}
              >
                Revert
              </Button>
              <HoldButton
                variant="default"
                disabled={!editable || changes === 0}
                onConfirm={() => draft && setRouting(draft)}
              >
                Hold to apply
              </HoldButton>
            </div>
          </header>

          {blocked && <p className={sheet.notice}>{blocked}</p>}

          <section className={sheet.section}>
            <h2>Hydra IDs</h2>
            <p>
              Which role each physical hydra plays. The ID is the one it was
              flashed with. Its wiring below stays with the role, so give a
              board a role when it takes that role's place on the harness.
            </p>
            <div className={styles.roles}>
              {(shown?.hydraRoles ?? HYDRAS.map(() => null)).map((role, i) => {
                const running = live?.hydraRoles[i] ?? role;
                const changed = role !== running;
                return (
                  <label
                    key={`hydra-${i + 1}`}
                    className={`${styles.slot} ${changed ? styles.changed : ''}`}
                  >
                    <span>Hydra {i + 1}</span>
                    <select
                      className={sheet.select}
                      value={role ?? ''}
                      disabled={!editable}
                      onChange={(e) =>
                        shown &&
                        setDraft(setHydraRole(shown, i, Number(e.target.value)))
                      }
                    >
                      {role === null && <option value="">?</option>}
                      {HYDRAS.map((b) => (
                        <option key={b.id} value={b.id}>
                          {b.name}
                        </option>
                      ))}
                    </select>
                    {changed && (
                      <em>Cortex has {boardName(running) || 'nothing'}</em>
                    )}
                  </label>
                );
              })}
            </div>
          </section>

          <section className={sheet.section}>
            <h2>Hydras</h2>
            <div className={styles.boards}>
              {HYDRAS.map((b) => {
                const h = health(b);
                return (
                  <article key={b.id} className={sheet.card}>
                    <header>
                      <h3>{b.name}</h3>
                      <span>
                        {b.place}
                        {shown && `, Hydra ${hydraIdOfRole(shown, b.id)}`}
                      </span>
                    </header>
                    {h && (
                      <p
                        className={`${styles.health} ${h.live ? sheet.good : sheet.bad}`}
                      >
                        <i className={sheet.dot} />
                        {h.ageS === null
                          ? 'Never heard'
                          : h.live
                            ? 'Answering'
                            : `Silent ${h.ageS.toFixed(0)} s`}
                      </p>
                    )}
                    <h4>Outputs</h4>
                    {HYDRA_OUTPUTS.map((name, ch) =>
                      slot('valves', b.id, ch, name)
                    )}
                    <h4>Pressure</h4>
                    {HYDRA_INPUTS.map((name, ch) =>
                      slot('pressures', b.id, ch, name)
                    )}
                    <h4>Temperature</h4>
                    {HYDRA_INPUTS.map((name, ch) =>
                      slot('temperatures', b.id, ch, name)
                    )}
                  </article>
                );
              })}
            </div>
          </section>

          <section className={sheet.section}>
            <h2>Lifts</h2>
            <div className={styles.boards}>
              {LIFTS.map((b) => (
                <article key={b.id} className={sheet.card}>
                  <header>
                    <h3>{b.name}</h3>
                    <span>{b.place}</span>
                  </header>
                  <h4>Loadcells</h4>
                  {LOADCELLS.map((name, ch) => slot('weights', b.id, ch, name))}
                </article>
              ))}
            </div>
          </section>

          {missing.length > 0 && (
            <section className={sheet.section}>
              <h2>Not wired to anything</h2>
              <p>
                Cortex reports no reading for these, and never drives an unwired
                valve.
              </p>
              <ul className={styles.missing}>
                {missing.map(({ kind, signal }) => (
                  <li
                    key={`${kind}-${signal}`}
                    className={kind === 'valves' ? sheet.warn : undefined}
                  >
                    {SIGNAL_NAMES[kind][signal]}
                    <span>{KIND_NAMES[kind].replace(/s$/, '')}</span>
                  </li>
                ))}
              </ul>
            </section>
          )}
        </div>
      </div>
    </Shell>
  );
}

type SlotProps = {
  label: string;
  kind: SignalKind;
  board: number;
  channel: number;
  shown: Routing;
  live: Routing | null;
  disabled: boolean;
  onChange: (
    kind: SignalKind,
    board: number,
    channel: number,
    signal: number | null
  ) => void;
};

/**
 * One physical channel and what is plugged into it. Marked when the draft
 * differs from what cortex is running, and says what cortex has.
 */
function Slot({
  label,
  kind,
  board,
  channel,
  shown,
  live,
  disabled,
  onChange,
}: SlotProps) {
  const current = occupant(shown, kind, board, channel);
  const running = live ? occupant(live, kind, board, channel) : current;
  const changed = current !== running;

  const names = SIGNAL_NAMES[kind];

  return (
    <label
      className={`${styles.slot} ${changed ? styles.changed : ''} ${current === null ? styles.empty : ''}`}
    >
      <span>{label}</span>
      <select
        className={sheet.select}
        value={current === null ? '' : String(current)}
        disabled={disabled}
        onChange={(e) =>
          onChange(
            kind,
            board,
            channel,
            e.target.value === '' ? null : Number(e.target.value)
          )
        }
      >
        <option value="">Nothing</option>
        {names.map((name, i) => {
          // Say where a signal is now, so picking it is known to be a move.
          const at = shown[kind][i];
          const elsewhere =
            at.board !== null && (at.board !== board || at.channel !== channel);
          return (
            <option key={name} value={i}>
              {elsewhere
                ? `${name}  (now ${channelName(kind, at.board as number, at.channel)})`
                : name}
            </option>
          );
        })}
      </select>
      {changed && (
        <em>Cortex has {running === null ? 'nothing' : names[running]}</em>
      )}
    </label>
  );
}

function EmptySlot({ label }: { label: string }) {
  return (
    <div className={`${styles.slot} ${styles.empty}`}>
      <span>{label}</span>
      <select className={sheet.select} disabled value="">
        <option value="">?</option>
      </select>
    </div>
  );
}
