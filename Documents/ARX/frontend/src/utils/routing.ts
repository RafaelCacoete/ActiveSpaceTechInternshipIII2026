import type { Route, Routing, SignalKind } from './models/routing';

// The config page edits a table organised by SIGNAL (what cortex stores) from
// a view organised by BOARD (what is physically plugged in where). These are
// the translations, kept pure so they can be tested without a page.

const KINDS: SignalKind[] = ['valves', 'pressures', 'temperatures', 'weights'];

/** Which signal of `kind` sits on this board's channel, or null. */
export function occupant(
  r: Routing,
  kind: SignalKind,
  board: number,
  channel: number
): number | null {
  const i = r[kind].findIndex(
    (s) => s.board === board && s.channel === channel
  );
  return i === -1 ? null : i;
}

/**
 * Puts `signal` on a board's channel, or empties it when `signal` is null.
 *
 * Whatever was on that channel becomes unrouted, and the signal leaves the
 * channel it was on -- one signal, one place. That makes a duplicate
 * impossible to build here, which is the check cortex would otherwise refuse
 * the whole table for.
 */
export function assign(
  r: Routing,
  kind: SignalKind,
  board: number,
  channel: number,
  signal: number | null
): Routing {
  const list = r[kind].map((s) => ({ ...s }));
  const current = occupant(r, kind, board, channel);

  if (current !== null) list[current] = { board: null, channel: 0 };
  if (signal !== null) list[signal] = { board, channel };

  return { ...r, [kind]: list };
}

/**
 * Gives the hydra at `index` (its ID less one) a role. The hydra that had that
 * role takes the one it gave up: every role has to stay played by exactly one
 * hydra, or cortex refuses the table. Signals stay on their roles.
 */
export function setHydraRole(r: Routing, index: number, role: number): Routing {
  const roles = [...r.hydraRoles];
  const holder = roles.indexOf(role);

  if (holder !== -1) roles[holder] = roles[index];
  roles[index] = role;

  return { ...r, hydraRoles: roles };
}

/** The fixed ID (1..4) of the hydra playing `role`. */
export function hydraIdOfRole(r: Routing, role: number): number {
  return r.hydraRoles.indexOf(role) + 1;
}

/** Every signal wired to nothing, by kind and id. */
export function unrouted(r: Routing): { kind: SignalKind; signal: number }[] {
  return KINDS.flatMap((kind) =>
    r[kind]
      .map((s, signal) => ({ kind, signal, s }))
      .filter(({ s }) => s.board === null)
      .map(({ kind, signal }) => ({ kind, signal }))
  );
}

// An unrouted signal's channel means nothing, so it is not compared.
const sameRoute = (a: Route, b: Route) =>
  a.board === b.board && (a.board === null || a.channel === b.channel);

export function sameRouting(a: Routing, b: Routing): boolean {
  return (
    KINDS.every(
      (k) =>
        a[k].length === b[k].length &&
        a[k].every((s, i) => sameRoute(s, b[k][i]))
    ) && a.hydraRoles.every((role, i) => role === b.hydraRoles[i])
  );
}

/** How many signals and hydras would move if `draft` replaced `base`. */
export function changeCount(draft: Routing, base: Routing): number {
  return KINDS.reduce(
    (n, k) =>
      n +
      draft[k].filter((s, i) => !base[k][i] || !sameRoute(s, base[k][i]))
        .length,
    draft.hydraRoles.filter((role, i) => role !== base.hydraRoles[i]).length
  );
}
