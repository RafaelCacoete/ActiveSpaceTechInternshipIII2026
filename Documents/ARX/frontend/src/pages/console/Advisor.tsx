import {
  ChevronUp,
  CircleCheck,
  Info,
  OctagonAlert,
  TriangleAlert,
} from 'lucide-react';
import { useEffect, useState } from 'react';
import { useLocation } from 'react-router-dom';

import { useCommandOutcome } from '@/utils/commandWatch';
import { cortexHeard } from '@/utils/cortex';
import {
  type Insight,
  type InsightLevel,
  stageOfState,
  useInsights,
} from '@/utils/insights';
import { MODE, stripMode } from '@/utils/mode';
import { stateName } from '@/utils/models/missionstate';
import { useProfile } from '@/utils/profile';
import { useMissionControl } from '@/utils/store';

import styles from './Shell.module.scss';

const ICONS: Record<InsightLevel, typeof Info> = {
  crit: OctagonAlert,
  warn: TriangleAlert,
  info: Info,
  ok: CircleCheck,
};

const STAGE_NAMES: Record<string, string> = {
  '/fill': 'Fill',
  '/arm': 'Arm & Fire',
  '/flight': 'Flight',
  '/recovery': 'Recovery',
};

function Line({ insight }: { insight: Insight }) {
  const Icon = ICONS[insight.level];
  return (
    <span className={`${styles.insight} ${styles[insight.level]}`}>
      <Icon aria-hidden="true" />
      {insight.text}
    </span>
  );
}

/** What became of the last command, always in the same place. */
function CommandOutcome() {
  const last = useCommandOutcome((s) => s.last);
  if (MODE === 'replay') return null;
  const cls = !last
    ? styles.cmdNone
    : last.kind === 'error'
      ? styles.cmdError
      : last.kind === 'pending'
        ? styles.cmdPending
        : styles.cmdOk;
  return (
    <output className={`${styles.cmd} ${cls}`}>
      {last
        ? `${last.kind === 'error' ? '▲ ' : ''}${last.text}`
        : 'No command sent yet'}
    </output>
  );
}

/**
 * The foot of every page: what ARX has noticed, the worst first, and what
 * became of the last command. Always in the same place, so the operator learns
 * to look there; one line, with the rest a click away.
 */
export default function Advisor() {
  const found = useInsights();
  const { pathname } = useLocation();
  const page = stripMode(pathname);
  const profile = useProfile((s) => s.profile);
  const state = useMissionControl((s) => s.telemetry.status.obc.state);
  const heard = useMissionControl((s) => cortexHeard(s.telemetry));
  const [open, setOpen] = useState(false);

  // On Pad the rocket's state has a page. Looking at another one is allowed,
  // and worth a word: the buttons for this state are not on this page.
  const at = heard ? stageOfState(state) : null;
  const elsewhere: Insight[] =
    profile === 'pad' && at && at !== page && page in STAGE_NAMES
      ? [
          {
            id: 'elsewhere',
            level: 'info',
            text: `Cortex is in ${stateName(state)}. Its controls are on ${STAGE_NAMES[at]}.`,
          },
        ]
      : [];
  const quiet = found.length === 1 && found[0].level === 'ok';
  // Fill says its own program's rate under the big number already.
  const shown = found.filter(
    (i) => !(page === '/fill' && (i.id === 'progress' || i.id === 'equalize'))
  );
  const insights =
    quiet && elsewhere.length
      ? elsewhere
      : shown.length || elsewhere.length
        ? [...shown, ...elsewhere]
        : [
            {
              id: 'quiet',
              level: 'ok' as const,
              text: 'Nothing needs your attention.',
            },
          ];
  const more = insights.length - 1;

  useEffect(() => {
    if (more <= 0) setOpen(false);
  }, [more]);

  return (
    <footer className={styles.advisor}>
      {open && more > 0 && (
        <ul className={styles.advisorList}>
          {insights.slice(1).map((i) => (
            <li key={i.id}>
              <Line insight={i} />
            </li>
          ))}
        </ul>
      )}
      <div className={styles.advisorMain} aria-live="polite">
        {insights[0] && <Line insight={insights[0]} />}
        {more > 0 && (
          <button
            type="button"
            className={styles.advisorMore}
            aria-expanded={open}
            onClick={() => setOpen((o) => !o)}
          >
            {more} more
            <ChevronUp aria-hidden="true" data-open={open} />
          </button>
        )}
      </div>
      <CommandOutcome />
    </footer>
  );
}
