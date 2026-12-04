import { Lock, LockOpen, Users } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';

import Button from '@/elements/Button';
import { useMissionControl } from '@/utils/store';

import styles from './ControlLock.module.scss';

/**
 * The lock between watching and commanding.
 *
 * Every page arrives watching, and control is EXCLUSIVE: one page holds it at
 * a time, because two people commanding the same rocket -- neither knowing the
 * other had -- is how a valve gets moved twice. Taking it from the holder is
 * not offered; they release it, or their page closes and the backend hands it
 * back on its own.
 *
 * Replaying a recording is not control. It is private to the page that opens
 * it, so an analyst can walk yesterday's fill while somebody else runs
 * today's.
 *
 * It is an interlock, not security: the link is plain ws on the pad's network.
 * It stops the wrong window being in focus, not someone who wants in.
 */
export default function ControlLock() {
  const hasControl = useMissionControl((s) => s.hasControl);
  const controlError = useMissionControl((s) => s.controlError);
  const viewers = useMissionControl((s) => s.viewers);
  const controlHeld = useMissionControl((s) => s.controlHeld);
  const unlock = useMissionControl((s) => s.unlock);
  const lock = useMissionControl((s) => s.lock);

  const [open, setOpen] = useState(false);
  const [password, setPassword] = useState('');
  const field = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (open) field.current?.focus();
  }, [open]);

  // Close the prompt the moment control is granted.
  useEffect(() => {
    if (hasControl) {
      setOpen(false);
      setPassword('');
    }
  }, [hasControl]);

  return (
    <div className={styles.controlLock}>
      {viewers > 1 && (
        <span className={styles.viewers} title={`${viewers} pages are open`}>
          <Users /> {viewers}
        </span>
      )}

      {/* In words: an icon alone did not say that nothing here commands. */}
      <button
        type="button"
        className={`${styles.toggle} ${hasControl ? styles.has : controlHeld ? styles.held : styles.take}`}
        aria-expanded={hasControl ? undefined : open}
        onClick={() => (hasControl ? lock() : setOpen((o) => !o))}
        title={
          hasControl
            ? 'This page can command. Click to hand control back.'
            : controlHeld
              ? 'Another page holds control'
              : 'Watching only. Click to unlock control.'
        }
      >
        {hasControl ? (
          <LockOpen aria-hidden="true" />
        ) : (
          <Lock aria-hidden="true" />
        )}
        {hasControl
          ? 'In control'
          : controlHeld
            ? 'Control taken'
            : 'Take control'}
      </button>

      {open && !hasControl && (
        <form
          className={styles.prompt}
          onSubmit={(e) => {
            e.preventDefault();
            unlock(password);
          }}
        >
          <label className={styles.label} htmlFor="control-password">
            Control password
          </label>
          {controlHeld && (
            <p className={styles.note}>
              Another page holds control. It has to release before this one can
              take it.
            </p>
          )}
          <input
            id="control-password"
            ref={field}
            className={styles.input}
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Escape') setOpen(false);
            }}
          />
          <Button type="submit" size="xs">
            Take control
          </Button>
          {controlError && <p className={styles.error}>{controlError}</p>}
        </form>
      )}
    </div>
  );
}
