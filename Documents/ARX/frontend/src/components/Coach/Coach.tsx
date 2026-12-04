import { X } from 'lucide-react';
import { useEffect, useState } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';

import Button from '@/elements/Button';
import { useTraining } from '@/training/engine';
import { lessonById } from '@/training/lessons';
import { inMode, stripMode } from '@/utils/mode';
import { useMissionControl } from '@/utils/store';

import styles from './Coach.module.scss';

/** How long a practice run's note stays up before it gets out of the way. */
export const PRACTICE_NOTE_MS = 8000;

const PAGE_NAMES: Record<string, string> = {
  '/preflight': 'Preflight',
  '/fill': 'Fill',
  '/arm': 'Arm & Fire',
  '/flight': 'Flight',
  '/recovery': 'Recovery',
};

/** A ring around the element a step is about, wherever it is on the page. */
function Spotlight({ target }: { target: string }) {
  const [box, setBox] = useState<DOMRect | null>(null);
  useEffect(() => {
    const find = () => {
      const el = document.querySelector(`[data-tour="${target}"]`);
      setBox(el ? el.getBoundingClientRect() : null);
    };
    find();
    const id = setInterval(find, 300);
    return () => clearInterval(id);
  }, [target]);
  if (!box || box.width === 0) return null;
  return (
    <div
      className={styles.spotlight}
      style={{
        left: box.left - 6,
        top: box.top - 6,
        width: box.width + 12,
        height: box.height + 12,
      }}
      aria-hidden="true"
    />
  );
}

/**
 * The tutorial's voice: the step, why it matters, a hint when asked, and the
 * way to the page it happens on. Over every page of a sim tab while a lesson
 * runs; the pad underneath is the real simulator, and a step is done when the
 * pad says so.
 */
export default function Coach() {
  const active = useTraining((s) => s.active);
  const next = useTraining((s) => s.next);
  const showHint = useTraining((s) => s.showHint);
  const exit = useTraining((s) => s.exit);
  const endPractice = useTraining((s) => s.endPractice);
  const startLesson = useTraining((s) => s.startLesson);
  const sim = useMissionControl((s) => s.telemetry.sim);
  const { pathname } = useLocation();
  const navigate = useNavigate();
  const [why, setWhy] = useState(false);
  const page = stripMode(pathname);

  // A marked run's note is read once: it goes after PRACTICE_NOTE_MS, and the
  // sim bar's End run stays for ending it (Alex, 2026-11-10). Keyed on the run,
  // so the next run shows it again.
  const run =
    active?.kind === 'practice'
      ? `${active.scenario}-${active.difficulty}-${active.startAt}`
      : null;
  const [noteGone, setNoteGone] = useState<string | null>(null);
  useEffect(() => {
    if (!run) return;
    const id = window.setTimeout(() => setNoteGone(run), PRACTICE_NOTE_MS);
    return () => window.clearTimeout(id);
  }, [run]);

  if (!active || page.startsWith('/train')) return null;

  // A free simulation has no coach; the sim bar ends it.
  if (active.kind === 'practice' && active.difficulty === 'free') return null;
  if (active.kind === 'practice' && noteGone === run) return null;

  if (active.kind === 'practice') {
    return (
      <aside
        className={`${styles.coach} ${styles.practice}`}
        aria-label="Practice run"
      >
        <header>
          <span className={styles.chapter}>
            Practice · {active.scenario === 'launch' ? 'Launch' : 'Static fire'}
          </span>
        </header>
        <p>
          No hints. Run the mission; the run is marked as you go. It ends when
          the{' '}
          {active.scenario === 'launch'
            ? 'rocket is recovered'
            : 'stand is fired and safe'}
          , or on an abort.
        </p>
        <div className={styles.row}>
          <span className={styles.clock}>
            Pad time {(sim?.timeS ?? 0).toFixed(0)} s
          </span>
          <Button
            variant="outline"
            size="xs"
            onClick={() => {
              endPractice();
              navigate(inMode('/train/report'));
            }}
          >
            End the run
          </Button>
        </div>
      </aside>
    );
  }

  const lesson = lessonById(active.lessonId);
  if (!lesson) return null;

  if (active.finished) {
    const total = active.took.reduce((a, b) => a + b, 0);
    return (
      <aside
        className={`${styles.coach} ${styles.done}`}
        aria-label="Lesson complete"
      >
        <header>
          <span className={styles.chapter}>
            Chapter {lesson.chapter} complete
          </span>
          <Button
            variant="ghost"
            size="icon"
            onClick={exit}
            title="Close"
            aria-label="Close"
          >
            <X />
          </Button>
        </header>
        <h2>{lesson.title}</h2>
        <p>Done in {total.toFixed(0)} s of pad time.</p>
        <div className={styles.row}>
          <Button
            variant="outline"
            size="xs"
            onClick={() => startLesson(lesson.id)}
          >
            Again
          </Button>
          <Button
            size="xs"
            onClick={() => {
              exit();
              navigate(inMode('/train'));
            }}
          >
            Back to training
          </Button>
        </div>
      </aside>
    );
  }

  const step = lesson.steps[active.step];
  const elsewhere = step.page && step.page !== page;

  return (
    <>
      {step.target && !elsewhere && <Spotlight target={step.target} />}
      <aside className={styles.coach} aria-label="Lesson">
        <header>
          <span className={styles.chapter}>
            Chapter {lesson.chapter} · {lesson.title}
          </span>
          <Button
            variant="ghost"
            size="icon"
            onClick={exit}
            title="Leave the lesson"
            aria-label="Leave the lesson"
          >
            <X />
          </Button>
        </header>
        <div
          className={styles.progress}
          role="progressbar"
          aria-valuemin={1}
          aria-valuemax={lesson.steps.length}
          aria-valuenow={active.step + 1}
          aria-label={`Step ${active.step + 1} of ${lesson.steps.length}`}
        >
          {lesson.steps.map((s, i) => (
            <span
              key={s.id}
              className={
                i < active.step
                  ? styles.past
                  : i === active.step
                    ? styles.now
                    : ''
              }
            />
          ))}
        </div>
        <h2>{step.title}</h2>
        <p>{step.do}</p>
        {active.warning && <p className={styles.warning}>{active.warning}</p>}
        {why && step.why && <p className={styles.why}>{step.why}</p>}
        {active.hint && step.hint && <p className={styles.hint}>{step.hint}</p>}
        <div className={styles.row}>
          {elsewhere && step.page && (
            <Button
              size="xs"
              onClick={() => navigate(inMode(step.page as string))}
            >
              Go to {PAGE_NAMES[step.page] ?? step.page.slice(1)}
            </Button>
          )}
          {step.why && (
            <Button variant="ghost" size="xs" onClick={() => setWhy(!why)}>
              {why ? 'Less' : 'Why?'}
            </Button>
          )}
          {step.hint && !active.hint && (
            <Button variant="ghost" size="xs" onClick={showHint}>
              Hint
            </Button>
          )}
          <span className={styles.spacer} />
          {step.manual ? (
            <Button size="xs" onClick={next}>
              Continue
            </Button>
          ) : (
            <span className={styles.waiting}>Waiting for the pad</span>
          )}
        </div>
      </aside>
    </>
  );
}
