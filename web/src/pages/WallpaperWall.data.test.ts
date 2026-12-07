import { describe, expect, it } from 'vitest';
import type { ScheduledChore, Wallpaper } from '../types';
import { DEFAULT_PHOTOS, driftFor, photoAt, picturesFor, shapesFor, timeOfDay } from './WallpaperWall.data';

const pic = (id: string): Wallpaper => ({ id, url: `/${id}`, title: id, credit: '' });
const chore = (id: number, category: string, status?: string) =>
  ({ schedule_id: id, chore_id: id, category, completed: !!status, completion_status: status }) as unknown as ScheduledChore;

const at = (h: number, m = 0, day = 6) => new Date(2026, 11, day, h, m); // local time

describe('timeOfDay', () => {
  const hours = DEFAULT_PHOTOS.hours;
  it('names the stretch of the day and when it began', () => {
    const got = (h: number, m = 0) => { const r = timeOfDay(at(h, m), hours); return [r.set, r.start.getDate(), r.start.getHours()]; };
    expect([got(5), got(9, 59), got(10), got(16, 59), got(17), got(20, 59), got(21), got(23, 30)]).toEqual([
      ['morning', 6, 5], ['morning', 6, 5], ['day', 6, 10], ['day', 6, 10], ['evening', 6, 17], ['evening', 6, 17], ['night', 6, 21], ['night', 6, 21],
    ]);
  });
  it('treats the small hours as last night', () => {
    const r = timeOfDay(at(2, 15), hours);
    expect([r.set, r.start.getDate(), r.start.getHours()]).toEqual(['night', 5, 21]);
  });
  it('follows hours a parent changed', () => {
    const custom = { morning: '06:30', day: '11:00', evening: '18:00', night: '22:00' };
    expect([timeOfDay(at(6, 29), custom).set, timeOfDay(at(6, 30), custom).set, timeOfDay(at(17, 59), custom).set]).toEqual(['night', 'morning', 'day']);
  });
});

describe('picturesFor', () => {
  const list = [pic('any'), { ...pic('sun'), sets: ['morning' as const] }, { ...pic('moon'), sets: ['night' as const, 'evening' as const] }];
  it('takes the pictures made for the time of day and those for any time', () => {
    expect(picturesFor(list, 'morning').map((w) => w.id)).toEqual(['any', 'sun']);
    expect(picturesFor(list, 'evening').map((w) => w.id)).toEqual(['any', 'moon']);
    expect(picturesFor(list, 'day').map((w) => w.id)).toEqual(['any']);
  });
  it('falls back to everything when none suit', () => {
    const only = [{ ...pic('sun'), sets: ['morning' as const] }];
    expect(picturesFor(only, 'night').map((w) => w.id)).toEqual(['sun']);
  });
});

describe('photoAt', () => {
  const list = ['a', 'b', 'c', 'd', 'e'].map(pic);
  const id = (h: number, m: number, photos = DEFAULT_PHOTOS) => photoAt(list, at(h, m), photos)?.picture.id;

  it('holds a picture for the interval, then moves on without repeating until all were shown', () => {
    const seen = [0, 10, 20, 30, 40].map((m) => id(10, m));
    expect(new Set(seen).size).toBe(5);
    expect([id(10, 0), id(10, 9)]).toEqual([seen[0], seen[0]]);
    expect(id(10, 50)).toBe(seen[0]); // and round again
  });

  it('follows the interval a parent set', () => {
    const slow = { ...DEFAULT_PHOTOS, interval_min: 30 };
    expect([id(10, 0, slow), id(10, 29, slow)]).toEqual([id(10, 0, slow), id(10, 0, slow)]);
    expect(id(10, 30, slow)).not.toBe(id(10, 0, slow));
  });

  it('is the same on every wall and names the picture that comes next', () => {
    const a = photoAt(list, at(14, 3));
    const b = photoAt([...list].reverse(), at(14, 3));
    expect(a?.picture.id).toBe(b?.picture.id);
    expect(a?.next.id).toBe(photoAt(list, at(14, 13))?.picture.id);
  });

  it('starts a new shuffle with each time of day and only uses its pictures', () => {
    const sets = [
      { ...pic('sunrise'), sets: ['morning' as const] },
      { ...pic('stars'), sets: ['night' as const] },
      pic('any'),
    ];
    expect(['sunrise', 'any']).toContain(photoAt(sets, at(7, 0))?.picture.id);
    for (const m of [0, 10, 20, 30]) expect(['stars', 'any']).toContain(photoAt(sets, at(22, m))?.picture.id);
    expect(photoAt(sets, at(13, 0))?.picture.id).toBe('any');
    expect(photoAt(sets, at(10, 0))?.turn).toBe(0);
  });

  it('copes with an empty list and a single picture', () => {
    expect(photoAt([], at(9, 0))).toBeUndefined();
    expect(photoAt([pic('only')], at(9, 40))?.picture.id).toBe('only');
  });
});

describe('driftFor', () => {
  it('moves a little, a different way each turn, and always the same for one picture and turn', () => {
    const seen = new Set<string>();
    for (let turn = 0; turn < 40; turn++) {
      const d = driftFor('p', turn);
      expect(d).toEqual(driftFor('p', turn));
      for (const v of [d.x0, d.y0, d.x1, d.y1]) expect(Math.abs(parseFloat(v))).toBeLessThanOrEqual(2);
      expect(d.x0 !== d.x1 || d.y0 !== d.y1).toBe(true);
      seen.add(`${d.x1},${d.y1}`);
    }
    expect(seen.size).toBeGreaterThan(4);
  });
});

describe('shapesFor', () => {
  it('groups by category with finished chores first', () => {
    const got = shapesFor([chore(1, 'bonus'), chore(2, 'required'), chore(3, 'required', 'approved')]);
    expect(got.map((s) => [s.cat, s.done])).toEqual([['essential', true], ['essential', false], ['bonus', false]]);
  });
});
