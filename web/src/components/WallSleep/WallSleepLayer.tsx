// Dims the wall in the evening and blacks it out overnight. A touch or mouse
// move lights it for two minutes after the last one. Sits over both wall styles.
import React, { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import type { WallSleep } from '../../types';
import { sleepModeAt, WAKE_MS, type SleepMode } from './sleep';
import css from './WallSleepLayer.module.css';

const TICK_MS = 10_000;
// A tap that wakes the wall must not also start the sign-in underneath it.
const SWALLOW_MS = 600;

export function useWallSleep(sleep: WallSleep | null | undefined): { mode: SleepMode; wake: () => void } {
  const [, force] = useState(0);
  const wakeUntil = useRef(0);
  const swallowUntil = useRef(0);
  const scheduled = sleepModeAt(sleep, new Date());
  const mode: SleepMode = scheduled === 'asleep' && Date.now() < wakeUntil.current ? 'awake' : scheduled;

  useEffect(() => {
    const id = setInterval(() => force((n) => n + 1), TICK_MS);
    return () => clearInterval(id);
  }, []);

  const wake = useCallback(() => {
    wakeUntil.current = Date.now() + WAKE_MS;
    force((n) => n + 1);
  }, []);

  // A layout effect, so the listeners exist as soon as the black overlay is on
  // screen: a quick tap must never land in the gap before a passive effect runs.
  useLayoutEffect(() => {
    if (!sleep?.enabled) return;
    const onActivity = () => {
      // Only a sleeping wall needs lighting; later touches keep it lit.
      if (sleepModeAt(sleep, new Date()) === 'asleep') wakeUntil.current = Date.now() + WAKE_MS;
      force((n) => n + 1);
    };
    const onDown = () => {
      if (sleepModeAt(sleep, new Date()) === 'asleep' && Date.now() >= wakeUntil.current) {
        swallowUntil.current = Date.now() + SWALLOW_MS;
      }
    };
    const onClick = (e: Event) => {
      if (Date.now() < swallowUntil.current) { e.stopPropagation(); e.preventDefault(); }
    };
    const opts = { capture: true, passive: true } as const;
    window.addEventListener('pointerdown', onDown, opts);
    window.addEventListener('pointerdown', onActivity, opts);
    window.addEventListener('pointermove', onActivity, opts);
    window.addEventListener('keydown', onActivity, opts);
    window.addEventListener('click', onClick, true);
    return () => {
      window.removeEventListener('pointerdown', onDown, opts);
      window.removeEventListener('pointerdown', onActivity, opts);
      window.removeEventListener('pointermove', onActivity, opts);
      window.removeEventListener('keydown', onActivity, opts);
      window.removeEventListener('click', onClick, true);
    };
  }, [sleep]);

  return { mode, wake };
}

export const WallSleepLayer: React.FC<{ sleep: WallSleep | null | undefined }> = ({ sleep }) => {
  const { mode } = useWallSleep(sleep);
  if (mode === 'awake') return null;
  return (
    <div
      className={mode === 'asleep' ? css.asleep : css.dim}
      data-testid={mode === 'asleep' ? 'wall-asleep' : 'wall-dim'}
      aria-hidden="true"
    />
  );
};
