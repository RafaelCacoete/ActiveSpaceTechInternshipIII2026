import type { LoadProgress } from '@/utils/analysis/store';
/**
 * Downloads a recording's telemetry as CSV, one row per STATUS frame.
 *
 * The backend decodes the whole file with the live parser, so the export is
 * the entire recording whatever the playhead has reached -- not the page's
 * ten-minute chart history.
 */
export function exportCsv(file: string) {
  const a = document.createElement('a');
  a.href = `/api/logs/csv?file=${encodeURIComponent(file)}`;
  a.download = '';
  a.click();
}

/** The URL of a replay tab on a recording, optionally from a time in it. */
export function replayUrl(file: string, page = '/fill', tSeconds = 0) {
  const q = new URLSearchParams({ file });
  if (tSeconds > 0) q.set('t', String(Math.floor(tSeconds)));
  return `/replay${page}?${q}`;
}

/** Opens a recording in a replay tab of its own. */
export function openReplayTab(file: string, page = '/fill', tSeconds = 0) {
  window.open(replayUrl(file, page, tSeconds), '_blank', 'noopener');
}

/** Opens a recording in the analysis page of a tab of its own. */
export function openAnalysisTab(file: string) {
  // A simulator's run is analysed where simulator runs are listed.
  const base = file.startsWith('sim_') ? '/sim' : '';
  window.open(
    `${base}/review?file=${encodeURIComponent(file)}`,
    '_blank',
    'noopener'
  );
}

/** What the backend made of an imported file. */
export type Imported = {
  file: string;
  kind: 'arxlog' | 'csv' | 'cortex';
  csv?: { rows: number; skipped: number; spanS: number };
  cortex?: {
    records: number;
    kept: number;
    bus: number;
    badBytes: number;
    spanS: number;
  };
};

/**
 * Adds a log made elsewhere to the recordings: an .arxlog from another ground
 * station as it is, or a CSV another ARX exported or a cortex SD card file
 * (cortex_NNN.bin), which the backend converts. The card has no clock, so its last-modified time dates it.
 */
export function importLog(
  file: File,
  onProgress?: (p: LoadProgress) => void
): Promise<Imported> {
  const form = new FormData();
  form.append('file', file);
  form.append('modified', String(file.lastModified));
  // XHR, not fetch: only XHR says how much of an upload has gone.
  return new Promise((resolve, reject) => {
    const x = new XMLHttpRequest();
    x.open('POST', '/api/logs/import');
    x.upload.onprogress = (e) =>
      onProgress?.({
        label: 'Uploading',
        done: e.loaded,
        total: e.lengthComputable ? e.total : 0,
      });
    // Sent; the backend now checks or converts it, which says nothing.
    x.upload.onload = () =>
      onProgress?.({
        label: file.name.endsWith('.arxlog') ? 'Checking' : 'Converting',
        done: 0,
        total: 0,
      });
    x.onload = () => {
      if (x.status >= 200 && x.status < 300) {
        try {
          resolve(JSON.parse(x.responseText));
        } catch (e) {
          reject(e);
        }
      } else {
        reject(new Error(x.responseText.trim() || x.statusText));
      }
    };
    x.onerror = () => reject(new Error('the upload did not reach the backend'));
    x.send(form);
  });
}

/** One line on what an import kept, for the recordings list. */
export function describeImport(name: string, got: Imported): string {
  if (got.csv) {
    const min = Math.round(got.csv.spanS / 60);
    return (
      `Imported ${name} as ${got.file}: ${got.csv.rows} rows over ${min} min.` +
      ' A CSV has the telemetry only, so no commands are in it.' +
      (got.csv.skipped > 0 ? ` ${got.csv.skipped} rows had no time.` : '')
    );
  }
  const c = got.cortex;
  if (!c) return `Imported ${name} as ${got.file}.`;
  const min = Math.round(c.spanS / 60);
  const left = [
    c.bus > 0 && `${c.bus} bus replies`,
    c.badBytes > 0 && `${c.badBytes} unreadable bytes`,
  ].filter(Boolean);
  return (
    `Imported ${name} as ${got.file}: ${c.kept} frames over ${min} min.` +
    (left.length > 0 ? ` Left out: ${left.join(', ')}.` : '')
  );
}

const MONTHS = 'Jan Feb Mar Apr May Jun Jul Aug Sep Oct Nov Dec'.split(' ');

/**
 * A recording's name as a person reads it: "7 Nov 2026, 09:49:13" for
 * sim_07_11_2026_094913.arxlog, with what kind of log it is. Anything that
 * does not follow the backend's pattern keeps its file name.
 */
export function recordingLabel(file: string): { kind: string; when: string } {
  const m = file.match(
    /^(sim_|log_|cortex_\d+_)?(\d\d)_(\d\d)_(\d{4})_(\d\d)(\d\d)(\d\d)(.*)\.arxlog$/
  );
  if (!m) return { kind: '', when: file.replace(/\.arxlog$/, '') };
  const [, pre = '', d, mo, y, h, mi, se, rest] = m;
  const kind = pre.startsWith('sim')
    ? 'Sim'
    : pre.startsWith('cortex')
      ? 'SD card'
      : rest.includes('csv')
        ? 'CSV'
        : '';
  const extra = rest.replace(/^_?csv/, '').replace(/^-/, ' #');
  return {
    kind,
    when: `${Number(d)} ${MONTHS[Number(mo) - 1] ?? mo} ${y}, ${h}:${mi}:${se}${extra}`,
  };
}

/**
 * The recordings a tab lists: a simulator's runs in a sim tab, everything else
 * in a live one (Alex, 2026-11-07). A replay tab lists them all.
 */
export function recordingsFor(
  mode: 'live' | 'sim' | 'replay',
  files: string[]
) {
  if (mode === 'replay') return files;
  const sim = (f: string) => f.startsWith('sim_');
  return files.filter((f) => (mode === 'sim' ? sim(f) : !sim(f)));
}
