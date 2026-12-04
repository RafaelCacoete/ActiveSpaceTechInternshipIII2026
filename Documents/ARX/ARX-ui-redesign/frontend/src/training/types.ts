import type { Scenario, SimControl, SimStatus } from '@/utils/models/sim';
import type { Telemetry } from '@/utils/models/telemetry';

/** What a step's checks see: the pad as the operator's screens show it, the
 *  simulator's truth behind it, and what the operator has been doing. */
export type Ctx = {
  t: Telemetry;
  sim: SimStatus;
  /** The page, without the /sim prefix. */
  path: string;
  /** Whether a click on the diagram's valves commands them (Bench, or Pad
   *  with the diagram unlocked). */
  diagramOpen: boolean;
  /** The command log, newest last. */
  log: string[];
  /** Sim seconds since this step began, and since the lesson did. */
  stepS: number;
  lessonS: number;
};

export type Step = {
  id: string;
  title: string;
  /** What to do. Plain sentences; the coach card renders paragraphs. */
  do: string;
  /** Why it matters on a real pad. */
  why?: string;
  /** Given on request, or after hintAfterS. */
  hint?: string;
  hintAfterS?: number;
  /** A data-tour target to ring on the page. */
  target?: string;
  /** The page the step happens on. */
  page?: string;
  /** No check: the trainee says when. */
  manual?: boolean;
  done?: (c: Ctx) => boolean;
  /** A reason the step has gone wrong, which the coach says. */
  warn?: (c: Ctx) => string | null;
  /** What the simulator should do when the step starts (inject a fault, say). */
  onEnter?: SimControl[];
};

export type Lesson = {
  id: string;
  chapter: number;
  title: string;
  summary: string;
  scenario: Scenario;
  preset: 'empty' | 'n2_filled' | 'n2o_filled';
  /** Minutes, roughly, at the speed the lesson runs. */
  minutes: number;
  /** The sim speed the lesson runs at; long waits are boring at 1x. */
  speed?: number;
  steps: Step[];
};
