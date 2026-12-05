// What the calendar shows when: today's remaining events and the days after.
// Pure, so it can be unit-tested without a page.
import type { CalendarEvent, CalendarView } from '../types';

const onDay = (e: CalendarEvent, day: string) => e.start_date <= day && e.end_date >= day;

/** YYYY-MM-DD, n days after `day`. Counted in UTC so clock changes don't matter. */
export function addDays(day: string, n: number): string {
  const d = new Date(`${day}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + n);
  return d.toISOString().slice(0, 10);
}

/** A day name or time-free date for `day`, in the reader's language. */
export function dayName(day: string, lang: string, style: 'short' | 'long' = 'short'): string {
  return new Date(`${day}T12:00:00Z`).toLocaleDateString(lang, { weekday: style, timeZone: 'UTC' });
}

/** When it starts on `day`; null for all-day events and ones carried over. */
export function startOn(e: CalendarEvent, day: string): Date | null {
  return !e.all_day && e.start && e.start_date === day ? new Date(e.start) : null;
}

/** When a timed event carried over from an earlier day ends on `day`, if it does. */
export function endOn(e: CalendarEvent, day: string): Date | null {
  return !e.all_day && e.end && e.start_date < day && e.end_date === day ? new Date(e.end) : null;
}

/**
 * Today's events that aren't over. `next` is the first one still to start;
 * `rest` the others: all-day and already-running ones, then later ones.
 */
export function todayParts(view: CalendarView, now: Date): { next?: CalendarEvent; rest: CalendarEvent[] } {
  const left = view.events.filter((e) => onDay(e, view.today) && (e.all_day || !e.end || new Date(e.end) > now || new Date(e.start!) > now));
  const next = left.find((e) => !e.all_day && new Date(e.start!) > now);
  return { next, rest: left.filter((e) => e !== next) };
}

/** The six days after today, each with its events. */
export function comingDays(view: CalendarView): { day: string; events: CalendarEvent[] }[] {
  return [1, 2, 3, 4, 5, 6].map((n) => {
    const day = addDays(view.today, n);
    return { day, events: view.events.filter((e) => onDay(e, day)) };
  });
}

/**
 * How many events each coming day lists: every day keeps one row, and the
 * rows left over go round the busier days, so all six days stay on screen.
 */
export function shareRows(counts: number[], total: number, max: number): number[] {
  const shown = counts.map((n) => Math.min(n, 1));
  // An empty day still takes a row.
  let left = total - counts.length;
  for (let round = 2; round <= max; round++) {
    counts.forEach((n, i) => {
      if (n >= round && left > 0) { shown[i]++; left--; }
    });
  }
  return shown;
}
