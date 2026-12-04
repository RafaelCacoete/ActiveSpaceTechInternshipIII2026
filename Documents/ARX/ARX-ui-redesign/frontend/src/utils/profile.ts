import { create } from 'zustand';

/**
 * How the console is being used. BENCH is the lab: every valve live and every
 * tool at hand. PAD is a real test: one stage at a time, valves behind a manual
 * switch.
 *
 * Prototype: this lives in the browser. The plan moves it to the hub so that
 * every page on the link agrees. Either way it only shapes the UI; cortex's own
 * safety logic does not know about it.
 */
export type Profile = 'bench' | 'pad';

const KEY = 'arx-profile';

function readSaved(): Profile | null {
  try {
    const saved = localStorage.getItem(KEY);
    return saved === 'bench' || saved === 'pad' ? saved : null;
  } catch {
    return null;
  }
}

/**
 * Pad until told otherwise on the new pages. `chosen` says someone picked it, so
 * the old pages restrict nobody who has never seen the start screen.
 */
export const useProfile = create<{
  profile: Profile;
  chosen: boolean;
  setProfile: (profile: Profile) => void;
}>()((set) => ({
  profile: readSaved() ?? 'pad',
  chosen: readSaved() !== null,
  setProfile: (profile) => {
    try {
      localStorage.setItem(KEY, profile);
    } catch {
      // Private browsing: it still applies for this tab.
    }
    set({ profile, chosen: true });
    useDiagramLock.setState({ unlocked: false });
  },
}));

/**
 * Pad's switch over the diagram's valves, the same on every page that draws
 * it, so a lesson can see it too. Locked again whenever the mode changes.
 */
export const useDiagramLock = create<{
  unlocked: boolean;
  setUnlocked: (on: boolean) => void;
}>()((set) => ({
  unlocked: false,
  setUnlocked: (unlocked) => set({ unlocked }),
}));

/** Whether a click on the diagram's valves commands them, control aside. */
export const diagramOpen = (profile: Profile, unlocked: boolean) =>
  profile === 'bench' || unlocked;

/** Pad records from the moment it can, once: stopping it then stays stopped. */
export const shouldAutoRecord = (a: {
  profile: Profile;
  live: boolean;
  hasControl: boolean;
  portUp: boolean;
  recording: boolean;
  alreadyStarted: boolean;
}): boolean =>
  a.profile === 'pad' &&
  a.live &&
  a.hasControl &&
  a.portUp &&
  !a.recording &&
  !a.alreadyStarted;
