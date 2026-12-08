// Which picture the wallpaper wall shows, and the order of a person's
// category shapes. Pure, so it can be unit-tested without the page.
import type { PhotoSet, ScheduledChore, WallPhotos, Wallpaper } from '../types';
import { catFromCategory, type Cat } from '../design';
import { isChoreDone } from '../choreRules';
import { CAT_ORDER } from './AmbientDashboard.data';

const MINUTE = 60 * 1000;

export const PHOTO_SETS: PhotoSet[] = ['morning', 'day', 'evening', 'night'];

/** What the wall uses until the server says otherwise (the same defaults). */
export const DEFAULT_PHOTOS: WallPhotos = {
  interval_min: 10,
  pan: true,
  hours: { morning: '05:00', day: '10:00', evening: '17:00', night: '21:00' },
};

const toMinutes = (hhmm: string): number => {
  const [h, m] = hhmm.split(':').map(Number);
  return h * 60 + m;
};

/** The time of day `now` is in, and when that stretch began (the wall device's own clock). */
export function timeOfDay(now: Date, hours: WallPhotos['hours']): { set: PhotoSet; start: Date } {
  const m = now.getHours() * 60 + now.getMinutes();
  const starts = PHOTO_SETS.map((set) => ({ set, at: toMinutes(hours[set]) }));
  // The last start that has passed; before the first one it is still last night.
  const passed = starts.filter((s) => s.at <= m);
  const cur = passed.length > 0 ? passed[passed.length - 1] : starts[starts.length - 1];
  const start = new Date(now.getFullYear(), now.getMonth(), now.getDate(), 0, 0, 0, 0);
  start.setMinutes(cur.at);
  if (passed.length === 0) start.setDate(start.getDate() - 1);
  return { set: cur.set, start };
}

/** The pictures for a time of day: those made for it plus the ones for any time. Never none. */
export function picturesFor(list: Wallpaper[], set: PhotoSet): Wallpaper[] {
  const mine = list.filter((w) => !w.sets || w.sets.length === 0 || w.sets.includes(set));
  return mine.length > 0 ? mine : list;
}

// A small seeded generator, so every wall on the network shuffles the same way.
function mulberry32(seed: number) {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

function hash(text: string): number {
  let h = 2166136261;
  for (let i = 0; i < text.length; i++) h = Math.imul(h ^ text.charCodeAt(i), 16777619);
  return h >>> 0;
}

/** The pictures in an order that is the same all through one stretch of the day. */
function shuffled(pics: Wallpaper[], seed: string): Wallpaper[] {
  const out = [...pics].sort((a, b) => (a.id < b.id ? -1 : a.id > b.id ? 1 : 0));
  const rnd = mulberry32(hash(seed));
  for (let i = out.length - 1; i > 0; i--) {
    const j = Math.floor(rnd() * (i + 1));
    [out[i], out[j]] = [out[j], out[i]];
  }
  return out;
}

export interface PhotoPlan {
  set: PhotoSet;
  /** The picture to show now, the one after it (to load ahead), and which turn this is. */
  picture: Wallpaper;
  next: Wallpaper;
  turn: number;
}

/**
 * The picture for `now`: each time of day starts a fresh shuffle of its
 * pictures, and the picture changes every `interval_min` minutes after that.
 * Pure, so every wall shows the same thing at the same time.
 */
export function photoAt(list: Wallpaper[], now: Date, photos: WallPhotos = DEFAULT_PHOTOS): PhotoPlan | undefined {
  if (list.length === 0) return undefined;
  const { set, start } = timeOfDay(now, photos.hours);
  const order = shuffled(picturesFor(list, set), `${start.getFullYear()}-${start.getMonth()}-${start.getDate()}|${set}`);
  const turn = Math.max(0, Math.floor((now.getTime() - start.getTime()) / (Math.max(1, photos.interval_min) * MINUTE)));
  return { set, picture: order[turn % order.length], next: order[(turn + 1) % order.length], turn };
}

const OFFSET = 2; // percent; the picture is zoomed in by at least 5%, so its edges never show

/** Where a picture's slow drift starts and ends: a different direction each turn. */
export function driftFor(id: string, turn: number): { x0: string; y0: string; x1: string; y1: string } {
  const dir = hash(`${id}|${turn}`) % 8;
  const dx = [-1, 0, 1, -1, 1, -1, 0, 1][dir];
  const dy = [-1, -1, -1, 0, 0, 1, 1, 1][dir];
  const p = (n: number) => `${n}%`;
  return { x0: p(-dx * OFFSET), y0: p(-dy * OFFSET), x1: p(dx * OFFSET), y1: p(dy * OFFSET) };
}

/** One shape per chore, grouped by category, finished ones first in each. */
export function shapesFor(chores: ScheduledChore[]): { key: string; cat: Cat; done: boolean }[] {
  return chores
    .map((c) => ({ key: `${c.schedule_id}-${c.chore_id}`, cat: catFromCategory(c.category), done: isChoreDone(c) }))
    .sort((a, b) => CAT_ORDER[a.cat] - CAT_ORDER[b.cat] || Number(b.done) - Number(a.done));
}
