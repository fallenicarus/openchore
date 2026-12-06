// When the wall is dimmed or black. Pure, so it can be unit-tested.
import type { WallSleep } from '../../types';

export type SleepMode = 'awake' | 'dim' | 'asleep';

/** How long a touch or mouse move keeps a sleeping wall lit. */
export const WAKE_MS = 2 * 60 * 1000;

const toMinutes = (hhmm: string): number => {
  const [h, m] = hhmm.split(':').map(Number);
  return h * 60 + m;
};

/** Friday and Saturday nights use the weekend times (so Sat/Sun mornings wake later). */
const nightPair = (s: WallSleep, day: number): [number, number] =>
  day === 5 || day === 6
    ? [toMinutes(s.weekend_start), toMinutes(s.weekend_wake)]
    : [toMinutes(s.start), toMinutes(s.wake)];

// After midnight, the evening dim carries on only if last night's bedtime was still ahead.
const yesterdayDimmed = (s: WallSleep, day: number, m: number): boolean => {
  const [ys, yw] = nightPair(s, (day + 6) % 7);
  return !(ys > yw && m < yw);
};

/** The mode the schedule asks for at `now`, ignoring any recent touch. */
export function sleepModeAt(s: WallSleep | null | undefined, now: Date): SleepMode {
  if (!s?.enabled) return 'awake';
  const m = now.getHours() * 60 + now.getMinutes();
  const day = now.getDay();

  // Tonight's window, which starts today.
  const [start, wake] = nightPair(s, day);
  let asleep = false;
  if (start !== wake) asleep = start < wake ? m >= start && m < wake : m >= start;
  // Last night's window, if it ran past midnight into this morning.
  if (!asleep) {
    const [ys, yw] = nightPair(s, (day + 6) % 7);
    if (ys > yw && m < yw) asleep = true;
  }
  if (asleep) return 'asleep';

  if (!s.dim) return 'awake';
  // The evening dim runs until bedtime, including a bedtime after midnight.
  const lateBedtime = start < wake && m < start && m < toMinutes(s.dim_start) && start < toMinutes(s.dim_start);
  const dimFromDark = lateBedtime && yesterdayDimmed(s, day, m);
  return m >= toMinutes(s.dim_start) || dimFromDark ? 'dim' : 'awake';
}
