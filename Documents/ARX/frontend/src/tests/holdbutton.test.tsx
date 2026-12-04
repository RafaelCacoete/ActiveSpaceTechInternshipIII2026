import { act, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import HoldButton from '@/components/HoldButton';

// Button renders a react-router link for one of its variants, so it needs a
// router in the tree even when we are not using that variant.
const renderHeld = (onConfirm: () => void, holdMs = 1000) =>
  render(
    <MemoryRouter>
      <HoldButton holdMs={holdMs} onConfirm={onConfirm}>
        ARM
      </HoldButton>
    </MemoryRouter>
  );

describe('HoldButton', () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it('does not fire on a plain click', () => {
    const onConfirm = vi.fn();
    renderHeld(onConfirm);

    fireEvent.click(screen.getByRole('button'));

    expect(onConfirm).not.toHaveBeenCalled();
  });

  it('fires once after the full hold', () => {
    const onConfirm = vi.fn();
    renderHeld(onConfirm);

    fireEvent.pointerDown(screen.getByRole('button'));
    act(() => {
      vi.advanceTimersByTime(1200);
    });

    expect(onConfirm).toHaveBeenCalledTimes(1);
  });

  // The cancel is the whole point: a hold abandoned halfway sends nothing.
  it('does not fire when released early', () => {
    const onConfirm = vi.fn();
    renderHeld(onConfirm);

    const button = screen.getByRole('button');
    fireEvent.pointerDown(button);
    act(() => {
      vi.advanceTimersByTime(400);
    });
    fireEvent.pointerUp(button);
    act(() => {
      vi.advanceTimersByTime(2000);
    });

    expect(onConfirm).not.toHaveBeenCalled();
  });

  it('does not fire when the pointer leaves mid-hold', () => {
    const onConfirm = vi.fn();
    renderHeld(onConfirm);

    const button = screen.getByRole('button');
    fireEvent.pointerDown(button);
    act(() => {
      vi.advanceTimersByTime(400);
    });
    fireEvent.pointerLeave(button);
    act(() => {
      vi.advanceTimersByTime(2000);
    });

    expect(onConfirm).not.toHaveBeenCalled();
  });

  it('does not fire while disabled', () => {
    const onConfirm = vi.fn();
    render(
      <MemoryRouter>
        <HoldButton disabled onConfirm={onConfirm}>
          FIRE
        </HoldButton>
      </MemoryRouter>
    );

    fireEvent.pointerDown(screen.getByRole('button'));
    act(() => {
      vi.advanceTimersByTime(2000);
    });

    expect(onConfirm).not.toHaveBeenCalled();
  });
});
