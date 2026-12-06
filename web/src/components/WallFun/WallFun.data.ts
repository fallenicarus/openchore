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

/** Whether there is anything to hold back: a riddle's answer, or a joke's punchline. */
export function hasAnswer(fun: WallAI['fun'], wall: WallAI): boolean {
  if (!fun) return false;
  // Locked answers aren't sent, so a locked card has none to show yet.
  return !!fun.answer || !wall.reveal_open;
}
