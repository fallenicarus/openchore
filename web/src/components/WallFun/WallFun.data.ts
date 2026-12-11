// What the word and joke cards show, apart from drawing it.
import type { WallAI } from '../../types';

/** Why a riddle's answer can't be shown yet; null when it can. */
export type Lock = { kind: 'time'; at: string } | { kind: 'parent' } | null;

export function lockOf(wall: Pick<WallAI, 'reveal_open' | 'reveal_mode' | 'opens_at'>): Lock {
  if (wall.reveal_open) return null;
  if (wall.reveal_mode === 'time' && wall.opens_at) return { kind: 'time', at: wall.opens_at };
  return { kind: 'parent' };
}

/** "16:00" as a time of day in the viewer's language. */
export function timeLabel(hhmm: string, lang: string): string {
  const [h, m] = hhmm.split(':').map(Number);
  if (Number.isNaN(h) || Number.isNaN(m)) return hhmm;
  return new Date(2000, 0, 1, h, m).toLocaleTimeString(lang, { hour: 'numeric', minute: '2-digit' });
}

/** Whether there is an answer or punchline to tap for. */
export function hasAnswer(fun: WallAI['fun']): boolean {
  return !!fun?.has_answer;
}

/** Today's jokes and riddles, oldest first; just the current one from an older server. */
export function funList(wall: Pick<WallAI, 'fun' | 'fun_today'>): NonNullable<WallAI['fun']>[] {
  if (wall.fun_today && wall.fun_today.length > 0) return wall.fun_today;
  return wall.fun ? [wall.fun] : [];
}

/** Which one to show: null (or anything out of range) means the newest. */
export function funIndex(picked: number | null, count: number): number {
  if (count <= 0) return -1;
  if (picked === null || picked < 0 || picked >= count) return count - 1;
  return picked;
}

/** ◀ (-1) or ▶ (+1) from `at`, kept inside the list. */
export function stepFun(at: number, by: -1 | 1, count: number): number {
  if (count <= 0) return -1;
  return Math.min(count - 1, Math.max(0, at + by));
}

/** The Regenerate button's state for a parent: hidden when off, else how many are left. */
export function regenState(status: { ai_configured: boolean; summary_rewrites_per_day: number; summary_rewrites_left: number } | null):
  { show: false } | { show: true; left: number } {
  if (!status || !status.ai_configured || !(status.summary_rewrites_per_day > 0)) return { show: false };
  return { show: true, left: Math.max(0, status.summary_rewrites_left ?? 0) };
}

/** Whether to offer "New one": always for a parent; hidden on the wall and kid screens when the household set the limit to 0. */
export function showNewOne(wall: Pick<WallAI, 'new_per_day'>, asParent: boolean): boolean {
  return asParent || wall.new_per_day !== 0;
}

/** With automatic writing off and no note yet today, the wall offers Write (within the daily limit). */
export function offerWrite(wall: Pick<WallAI, 'summary' | 'auto_write' | 'ai_configured' | 'summary_rewrites_per_day'>): boolean {
  return !wall.summary && wall.auto_write === false && !!wall.ai_configured && (wall.summary_rewrites_per_day ?? 0) > 0;
}
