import { Download, RotateCcw, Star, Trash2, Upload } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';

import LoadBar from '@/components/LoadBar';
import Button from '@/elements/Button';
import { type LoadProgress, useAnalysis } from '@/utils/analysis/store';
import { MODE } from '@/utils/mode';
import {
  describeImport,
  exportCsv,
  importLog,
  recordingLabel as label,
  openReplayTab,
  recordingsFor,
} from '@/utils/recordings';
import { useMissionControl } from '@/utils/store';

import styles from './RecordingsPanel.module.scss';

/**
 * The recordings on the backend's disk, newest first. Replay opens one in a
 * tab of its own -- a whole ARX on the recording, every page, nothing
 * commanding -- so this page and the live link are left as they were.
 */
export default function RecordingsPanel() {
  const all = useMissionControl((s) => s.availableLogs);
  const logs = recordingsFor(MODE, all);
  const isConnected = useMissionControl((s) => s.isConnected);
  const listLogs = useMissionControl((s) => s.listLogs);
  const starred = useMissionControl((s) => s.starredLogs);
  const starLog = useMissionControl((s) => s.starLog);
  const deleteLog = useMissionControl((s) => s.deleteLog);
  const current = useAnalysis((s) => s.file);
  const load = useAnalysis((s) => s.load);
  const loading = useAnalysis((s) => s.loading);
  const loadProgress = useAnalysis((s) => s.progress);

  // The list is whatever is on disk, which changes when a session is
  // recorded rather than when this panel mounts.
  useEffect(() => {
    if (isConnected) listLogs();
  }, [isConnected, listLogs]);

  // A log made elsewhere: another ARX's .arxlog or CSV, or cortex's SD card. The
  // backend tells every page's list; this one also opens it.
  const picker = useRef<HTMLInputElement>(null);
  const [importing, setImporting] = useState<LoadProgress | null>(null);
  const [imported, setImported] = useState<string | null>(null);
  const importFile = async (f: File) => {
    setImporting({ label: 'Uploading', done: 0, total: f.size });
    setImported(null);
    try {
      const got = await importLog(f, setImporting);
      setImported(describeImport(f.name, got));
      load(got.file);
    } catch (e) {
      window.alert(`Could not import ${f.name}: ${(e as Error).message}`);
    } finally {
      setImporting(null);
    }
  };

  return (
    <div className={styles.recordingsPanel}>
      <div className={styles.header}>
        <span>{logs.length} recordings</span>
        <div className={styles.actions}>
          <Button
            variant="outline"
            size="xs"
            disabled={importing !== null}
            onClick={() => picker.current?.click()}
            title="Import an .arxlog or CSV export from another ARX, or a cortex SD log (cortex_NNN.bin)"
          >
            <Upload /> {importing ? 'Importing' : 'Import'}
          </Button>
          <Button
            variant="ghost"
            size="icon"
            onClick={listLogs}
            title="Refresh"
            aria-label="Refresh"
          >
            <RotateCcw />
          </Button>
        </div>
        <input
          ref={picker}
          type="file"
          accept=".arxlog,.csv,.bin"
          hidden
          onChange={(e) => {
            const f = e.target.files?.[0];
            if (f) importFile(f);
            e.target.value = '';
          }}
        />
      </div>
      {importing && <LoadBar progress={importing} wide />}
      {imported && <p className={styles.imported}>{imported}</p>}

      <ul className={styles.list}>
        {logs.map((f) => {
          const star = starred.includes(f);
          return (
            <li
              key={f}
              className={`${styles.row} ${current === f ? styles.current : ''}`}
              title={`Review ${f}`}
              onClick={() => load(f)}
              onKeyDown={(e) => {
                if (e.target !== e.currentTarget) return;

                if (e.key === 'Enter' || e.key === ' ') {
                  e.preventDefault();
                  load(f);
                }
              }}
            >
              <Button
                variant="ghost"
                size="icon"
                className={star ? styles.starred : styles.unstarred}
                onClick={(e) => {
                  e.stopPropagation();
                  starLog(f, !star);
                }}
                title={
                  star
                    ? 'Starred: kept. Click to unstar.'
                    : 'Star it to keep it: a starred recording cannot be deleted'
                }
                aria-pressed={star}
              >
                <Star />
              </Button>
              <button type="button" className={styles.name} title={f}>
                {label(f).kind && (
                  <span className={styles.sim}>{label(f).kind}</span>
                )}
                {label(f).when}
              </button>
              <Button
                variant="outline"
                size="xs"
                onClick={(e) => {
                  e.stopPropagation();
                  openReplayTab(f);
                }}
                title="Replay this recording in a new tab"
              >
                Replay
              </Button>
              <Button
                variant="ghost"
                size="icon"
                onClick={(e) => {
                  e.stopPropagation();
                  exportCsv(f);
                }}
                title="Export this recording's telemetry as CSV"
              >
                <Download />
              </Button>
              <Button
                variant="ghost"
                size="icon"
                disabled={star}
                onClick={(e) => {
                  e.stopPropagation();
                  if (
                    window.confirm(
                      `Delete ${f} and its notes? This cannot be undone.`
                    )
                  ) {
                    deleteLog(f);
                  }
                }}
                title={
                  star
                    ? 'Starred recordings cannot be deleted'
                    : 'Delete this recording'
                }
              >
                <Trash2 />
              </Button>
              {loading && current === f && (
                <div className={styles.rowProgress}>
                  <LoadBar progress={loadProgress} compact />
                </div>
              )}
            </li>
          );
        })}
        {logs.length === 0 && (
          <li className={styles.empty}>
            Nothing recorded yet. Recording, in the header, records the live
            link.
          </li>
        )}
      </ul>
    </div>
  );
}
