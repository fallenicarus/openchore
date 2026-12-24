import type { Chore, ChoreSchedule, Holiday } from '../../types';

/**
 * The chores a holiday would add to weekdays though nobody it covers has them
 * on one: weekly on the chosen weekend day only. The server applies the same
 * rule per person (internal/store: notSkippedSQL).
 */
export function weekendOnlyChores(
  chores: Chore[], schedules: ChoreSchedule[], h: Pick<Holiday, 'use_day' | 'everyone' | 'user_ids'>, today: string,
): Chore[] {
  const day = h.use_day === 'sunday' ? 0 : 6;
  const weekend = new Set<string>();
  const weekday = new Set<string>();
  for (const s of schedules) {
    if (s.day_of_week == null || s.specific_date || s.recurrence_interval) continue;
    if (s.end_date && s.end_date.slice(0, 10) < today) continue;
    if (!h.everyone && !h.user_ids.includes(s.assigned_to)) continue;
    const key = `${s.chore_id}:${s.assigned_to}`;
    if (s.day_of_week === day) weekend.add(key);
    else if (s.day_of_week >= 1 && s.day_of_week <= 5) weekday.add(key);
  }
  const ids = new Set([...weekend].filter((k) => !weekday.has(k)).map((k) => Number(k.split(':')[0])));
  return chores.filter((c) => ids.has(c.id)).sort((a, b) => a.title.localeCompare(b.title));
}
