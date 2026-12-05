// Which picture the wallpaper wall shows, and the order of a person's
// category shapes. Pure, so it can be unit-tested without the page.
import type { ScheduledChore, Wallpaper } from '../types';
import { catFromCategory, type Cat } from '../design';
import { isChoreDone } from '../choreRules';
import { CAT_ORDER } from './AmbientDashboard.data';

const HOUR = 60 * 60 * 1000;

/** The picture for the hour `now` is in: each hour the next one, round and round. */
export function wallpaperAt(list: Wallpaper[], now: Date): Wallpaper | undefined {
  if (list.length === 0) return undefined;
  return list[Math.floor(now.getTime() / HOUR) % list.length];
}

/** One shape per chore, grouped by category, finished ones first in each. */
export function shapesFor(chores: ScheduledChore[]): { key: string; cat: Cat; done: boolean }[] {
  return chores
    .map((c) => ({ key: `${c.schedule_id}-${c.chore_id}`, cat: catFromCategory(c.category), done: isChoreDone(c) }))
    .sort((a, b) => CAT_ORDER[a.cat] - CAT_ORDER[b.cat] || Number(b.done) - Number(a.done));
}
