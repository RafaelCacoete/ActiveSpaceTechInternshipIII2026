import {
  ChartLine,
  FlaskConical,
  Gamepad2,
  GraduationCap,
  Joystick,
  type LucideIcon,
  Rocket,
} from 'lucide-react';
import { useNavigate } from 'react-router-dom';

import { cortexHeard } from '@/utils/cortex';
import { inMode, MODE, modeTitle } from '@/utils/mode';
import { MissionState, stateName } from '@/utils/models/missionstate';
import { type Profile, useProfile } from '@/utils/profile';
import { useMissionControl } from '@/utils/store';

import { ThemePicker, useAppliedTheme } from './Shell';
import styles from './StartPage.module.scss';

// Each card's outline: the colour of the world it opens.
type Tone = 'live' | 'pad' | 'sim' | 'replay';

const CHOICES: {
  profile: Profile;
  tone: Tone;
  icon: LucideIcon;
  name: string;
  line: string;
  to: string;
}[] = [
  {
    profile: 'bench',
    tone: 'live',
    icon: FlaskConical,
    name: 'Bench',
    line: 'Lab work and hydraulic tests',
    to: '/fill',
  },
  {
    profile: 'pad',
    tone: 'pad',
    icon: Rocket,
    name: 'Pad',
    line: 'A real mission, one stage at a time',
    to: '/preflight',
  },
];

function Card({
  name,
  line,
  tone,
  icon: Icon,
  badge,
  disabled = false,
  open,
}: {
  name: string;
  line: string;
  tone: Tone;
  icon: LucideIcon;
  /** Said on the card a running test belongs to. */
  badge?: string;
  disabled?: boolean;
  open: () => void;
}) {
  return (
    <button
      type="button"
      className={`${styles.choice} ${styles[tone]}`}
      disabled={disabled}
      onClick={open}
    >
      <Icon className={styles.icon} aria-hidden="true" />
      <span className={styles.text}>
        <span className={styles.head}>
          <span className={styles.name}>{name}</span>
          {badge ? (
            <span className={styles.badge}>{badge}</span>
          ) : (
            <span className={styles.arrow} aria-hidden="true">
              →
            </span>
          )}
        </span>
        <span className={styles.line}>{line}</span>
      </span>
    </button>
  );
}

/** One link of the chain to the rocket, and whether it holds. */
function Ready({ ok, children }: { ok: boolean; children: React.ReactNode }) {
  return (
    <li className={ok ? '' : styles.readyBad}>
      <i aria-hidden="true" />
      {children}
    </li>
  );
}

// Beside the two ways of working, the two places that are not the pad: the
// simulator (its own tab) and analysis -- or, in a simulator, its lessons.
type Place = {
  name: string;
  line: string;
  tone: Tone;
  icon: LucideIcon;
  open: () => void;
};

/** The front door: how you are about to use ARX, before anything else. */
export default function StartPage() {
  useAppliedTheme();
  const navigate = useNavigate();
  const setProfile = useProfile((s) => s.setProfile);
  const profile = useProfile((s) => s.profile);
  const chosen = useProfile((s) => s.chosen);
  const state = useMissionControl((s) => s.telemetry.status.obc.state);
  const backend = useMissionControl((s) => s.isConnected);
  const port = useMissionControl((s) => s.telemetry.currentPort);
  const heard = useMissionControl((s) => cortexHeard(s.telemetry));
  const running = heard && state !== MissionState.Idle;
  const title = modeTitle(window.location.pathname);

  const go = (profile: Profile, to: string) => {
    setProfile(profile);
    navigate(inMode(to));
  };

  const places: Place[] =
    MODE === 'sim'
      ? [
          // Pad's place is Practice's: a run on the pad is what Practice is,
          // and lessons switch the tab to Pad themselves (Alex, 2026-11-10).
          {
            name: 'Practice',
            icon: Joystick,
            tone: 'sim',
            line: 'Fly it yourself',
            open: () => navigate(inMode('/practice')),
          },
          {
            name: 'Training',
            icon: GraduationCap,
            tone: 'sim',
            line: 'Learn how to operate ARX',
            open: () => navigate(inMode('/train')),
          },
          {
            name: 'Analysis',
            icon: ChartLine,
            tone: 'replay',
            line: 'Simulator runs, replay and review',
            open: () => navigate(inMode('/review')),
          },
        ]
      : [
          {
            name: 'Simulator',
            icon: Gamepad2,
            tone: 'sim',
            line: 'A simulated pad on the real firmware',
            open: () => window.open('/sim/', '_blank', 'noopener'),
          },
          {
            name: 'Analysis',
            icon: ChartLine,
            tone: 'replay',
            line: 'Recordings, replay and review',
            open: () => navigate(inMode('/review')),
          },
        ];

  return (
    <main className={styles.page}>
      <header className={styles.top}>
        <span className={styles.brand}>
          ARX
          {title && <em> {title}</em>}
        </span>
        <span className={styles.topRight}>
          {/* A tab's mode is fixed when it loads: a full load leaves it. */}
          {MODE !== 'live' && (
            <a href="/start" className={styles.leave}>
              {MODE === 'sim' ? 'Leave simulator' : 'Leave replay'}
            </a>
          )}
          <ThemePicker />
        </span>
      </header>

      <div className={styles.center}>
        <h1>Select operation mode</h1>
        {/* The chain to the rocket, before choosing what to do with it. */}
        <ul className={styles.ready} aria-label="Link">
          <Ready ok={backend}>
            {backend ? 'Backend connected' : 'No backend'}
          </Ready>
          {MODE === 'live' && (
            <Ready ok={port.state}>
              {port.state
                ? `Mission control on ${port.port}`
                : 'No board on USB'}
            </Ready>
          )}
          <Ready ok={heard}>
            {heard
              ? `Cortex in ${stateName(state)}`
              : MODE === 'sim'
                ? 'Simulated pad starting'
                : 'No answer from cortex'}
          </Ready>
        </ul>
        <div className={styles.choices}>
          {CHOICES.filter((c) => MODE !== 'sim' || c.profile === 'bench').map(
            (c) => {
              // Mid-test the mode stays as it is: Pad's guard rails are why.
              const locked = running && chosen && c.profile !== profile;
              return (
                <Card
                  key={c.profile}
                  {...c}
                  line={
                    locked
                      ? `Cortex is in ${stateName(state)}. Back to Idle to switch.`
                      : c.line
                  }
                  badge={
                    running && chosen && c.profile === profile
                      ? 'Running'
                      : undefined
                  }
                  disabled={locked}
                  open={() => go(c.profile, c.to)}
                />
              );
            }
          )}
          {places.map((c) => (
            <Card key={c.name} {...c} />
          ))}
        </div>
      </div>
    </main>
  );
}
