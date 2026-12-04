/** One buzzer tone: start and length in ms, MIDI note, Hz. Mirrors music.Note. */
export type Note = { t: number; d: number; m: number; f: number };

/** One track-and-channel of a MIDI file. Mirrors music.Part. */
export type Part = {
  index: number;
  name: string;
  instrument: string;
  notes: number;
  drums: boolean;
  medianMidi: number;
  polyphony: number;
};

/** A song reduced to a melody, from YouTube or MIDI. Mirrors music.Track. */
export type Track = {
  id: string;
  title: string;
  durationMs: number;
  notes: Note[];
  /** MIDI only: the parsed file, its parts and the one playing. */
  source?: string;
  parts?: Part[];
  part: number;
};

/** One song in the MIDI library. */
export type LibraryEntry = {
  path: string;
  artist: string;
  title: string;
  /** Several transcriptions of one song: 1, 2, 3... */
  version: number;
};

export type LibrarySearch = {
  available: boolean;
  size: number;
  error?: string;
  results: LibraryEntry[];
};

/** The backend's "music" message: what the buzzer is doing. */
export type MusicStatus = {
  playing: boolean;
  trackId?: string;
  title?: string;
  positionMs: number;
  durationMs: number;
  octave: number;
  /** Whether mission control's firmware plays tones (ARX_MC_BUZZER). */
  available: boolean;
  reason?: string;
  /** When this page received it (performance.now()), to run the playhead. */
  receivedAt: number;
};

export const idleMusic: MusicStatus = {
  playing: false,
  positionMs: 0,
  durationMs: 0,
  octave: 0,
  available: false,
  receivedAt: 0,
};

/** Where the buzzer is now, from the last status and the time since. */
export function musicPosition(s: MusicStatus, now: number): number {
  if (!s.playing) return s.positionMs;
  return Math.min(s.durationMs, s.positionMs + (now - s.receivedAt));
}

/** The Hz a note plays at on the buzzer: same shift and clamp as the backend. */
export function buzzerHz(n: Note, octave: number): number {
  const hz = 440 * 2 ** ((n.m + 12 * octave - 69) / 12);
  return Math.round(Math.min(Math.max(hz, 100), 8000));
}

export function fmtTime(ms: number): string {
  const s = Math.max(0, Math.floor(ms / 1000));
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
}
