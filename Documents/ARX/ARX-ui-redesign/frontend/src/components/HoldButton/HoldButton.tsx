import { useCallback, useEffect, useRef, useState } from 'react';

import Button from '@/elements/Button';

import styles from './HoldButton.module.scss';

type HoldButtonProps = {
  /** Fired once, when the hold completes. */
  onConfirm: () => void;
  /** How long the button must be held, ms. */
  holdMs?: number;
  variant?: 'default' | 'outline' | 'ghost' | 'destructive';
  disabled?: boolean;
  className?: string;
  children: React.ReactNode;
};

/**
 * A button that has to be held down to fire.
 *
 * Abort, Stop, Arm and Fire all reach the rocket on one click today. None of
 * them is undoable and two of them are how it leaves the pad, so they are
 * behind a deliberate hold: a slip of the mouse, a stray Enter on a focused
 * button or a click meant for the panel underneath does not send a command.
 * The fill is doing something the whole time, so a modal that has to be
 * dismissed is worse than a gesture that can simply be abandoned -- release
 * early and nothing is sent.
 *
 * Releasing before the end cancels. The ring shows the progress, and the
 * keyboard path (Space/Enter held) works the same way.
 */
export default function HoldButton({
  onConfirm,
  holdMs = 1000,
  variant = 'destructive',
  disabled = false,
  className = '',
  children,
}: HoldButtonProps) {
  const [progress, setProgress] = useState(0);
  const startedAt = useRef<number | null>(null);
  const frame = useRef<number | null>(null);

  const cancel = useCallback(() => {
    startedAt.current = null;
    if (frame.current !== null) cancelAnimationFrame(frame.current);
    frame.current = null;
    setProgress(0);
  }, []);

  // Cancel on unmount, so a panel closed mid-hold cannot fire afterwards.
  useEffect(() => cancel, [cancel]);

  const start = useCallback(() => {
    if (disabled || startedAt.current !== null) return;

    startedAt.current = performance.now();

    const tick = () => {
      if (startedAt.current === null) return;

      const p = Math.min((performance.now() - startedAt.current) / holdMs, 1);
      setProgress(p);

      if (p >= 1) {
        cancel();
        onConfirm();
        return;
      }

      frame.current = requestAnimationFrame(tick);
    };

    frame.current = requestAnimationFrame(tick);
  }, [cancel, disabled, holdMs, onConfirm]);

  return (
    <Button
      variant={variant}
      disabled={disabled}
      className={`${styles.holdButton} ${className}`}
      style={{ '--hold-progress': `${progress * 100}%` } as React.CSSProperties}
      onPointerDown={start}
      onPointerUp={cancel}
      onPointerLeave={cancel}
      onKeyDown={(e) => {
        if (e.key === ' ' || e.key === 'Enter') {
          e.preventDefault(); // or the browser fires a click on release
          start();
        }
      }}
      onKeyUp={cancel}
      onBlur={cancel}
    >
      <span className={styles.fill} aria-hidden="true" />
      <span className={styles.label}>{children}</span>
    </Button>
  );
}
