/**
 * What this tab is: the live link, a replay of a recording, or a simulated
 * rocket. Chosen once, from the URL the tab was opened on, and never changed --
 * a replay or a simulation is always a tab of its own (Analysis opens one with
 * window.open), so a page can never be unsure which world it is drawing.
 *
 *   /fill            live
 *   /replay/fill     a replay  (?file=NAME&t=SECONDS)
 *   /sim/fill        the simulator
 *
 * Every page exists in every mode. The mode decides where telemetry comes
 * from (webSocketManager keeps only this tab's stream) and whether anything
 * may be commanded (never in a replay).
 */
export type Mode = 'live' | 'replay' | 'sim';

export function modeOf(pathname: string): Mode {
  const first = pathname.split('/')[1];
  return first === 'replay' || first === 'sim' ? first : 'live';
}

export const MODE: Mode = modeOf(window.location.pathname);

/** The route prefix of this tab's mode: '' live, '/replay', '/sim'. */
export const BASE = MODE === 'live' ? '' : `/${MODE}`;

/** A route of this tab, in its mode: inMode('/fill') is '/sim/fill' in a sim tab. */
export const inMode = (path: string): string => BASE + path;

/** The route without its mode prefix: '/replay/fill' is '/fill'. */
export function stripMode(pathname: string): string {
  const mode = modeOf(pathname);
  if (mode === 'live') return pathname;
  return pathname.slice(mode.length + 1) || '/';
}

/**
 * Whether a frame belongs to a tab. Live telemetry is untyped; a session's
 * own frames are tagged with what they are.
 */
export function frameBelongs(mode: Mode, type: string | undefined): boolean {
  if (type === 'replay' || type === 'sim') return mode === type;
  return mode === 'live';
}

/** The scenario a sim tab was opened on: /sim/fill?scenario=launch. */
export function simScenario(search: string): 'test' | 'launch' {
  return new URLSearchParams(search).get('scenario') === 'launch'
    ? 'launch'
    : 'test';
}

/** Opens a simulator in a tab of its own. */
export function openSimTab(scenario: 'test' | 'launch', page = '/fill') {
  window.open(`/sim${page}?scenario=${scenario}`, '_blank', 'noopener');
}

/**
 * What the title says beside ARX: 'Simulator' in a sim tab, 'Analysis' on a
 * replay or the review page, 'Simulator Analysis' on review in a sim tab, and
 * nothing on the live link (Alex, 2026-11-10).
 */
export function modeTitle(pathname: string): string | null {
  const mode = modeOf(pathname);
  const analysis =
    mode === 'replay' || stripMode(pathname).startsWith('/review');
  if (mode === 'sim') return analysis ? 'Simulator Analysis' : 'Simulator';
  return analysis ? 'Analysis' : null;
}
