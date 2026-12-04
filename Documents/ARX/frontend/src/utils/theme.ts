import { create } from 'zustand';

/**
 * The look of the new console. Remembered per browser: the theme that suits a
 * bright pad does not suit a dark control room, and the two can be the same
 * laptop on the same day.
 */
export const THEMES = ['dark', 'light', 'aero', 'crt'] as const;
export type Theme = (typeof THEMES)[number];

export const ThemeNames: Record<Theme, string> = {
  dark: 'Dark',
  light: 'Light',
  aero: 'Frutiger Aero',
  crt: 'CRT',
};

const KEY = 'arx-theme';

export function parseTheme(saved: string | null): Theme {
  return THEMES.includes(saved as Theme) ? (saved as Theme) : 'dark';
}

function readSaved(): Theme {
  try {
    return parseTheme(localStorage.getItem(KEY));
  } catch {
    return 'dark';
  }
}

export const useTheme = create<{
  theme: Theme;
  setTheme: (theme: Theme) => void;
}>()((set) => ({
  theme: readSaved(),
  setTheme: (theme) => {
    try {
      localStorage.setItem(KEY, theme);
    } catch {
      // Private browsing: it still applies for this tab.
    }
    set({ theme });
  },
}));
