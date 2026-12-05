import { describe, expect, it } from 'vitest';
import type { ScheduledChore, Wallpaper } from '../types';
import { shapesFor, wallpaperAt } from './WallpaperWall.data';

const pic = (id: string): Wallpaper => ({ id, url: `/${id}`, title: id, credit: '' });
const chore = (id: number, category: string, status?: string) =>
  ({ schedule_id: id, chore_id: id, category, completed: !!status, completion_status: status }) as unknown as ScheduledChore;

describe('wallpaperAt', () => {
  const list = [pic('a'), pic('b'), pic('c')];

  it('holds a picture for the hour, then moves to the next and wraps', () => {
    const at = (h: number, m = 0) => wallpaperAt(list, new Date(Date.UTC(1970, 0, 1, h, m)))?.id;
    expect([at(0), at(0, 59), at(1), at(2), at(3)]).toEqual(['a', 'a', 'b', 'c', 'a']);
  });

  it('copes with an empty list', () => {
    expect(wallpaperAt([], new Date())).toBeUndefined();
  });
});

describe('shapesFor', () => {
  it('groups by category with finished chores first', () => {
    const got = shapesFor([chore(1, 'bonus'), chore(2, 'required'), chore(3, 'required', 'approved')]);
    expect(got.map((s) => [s.cat, s.done])).toEqual([['essential', true], ['essential', false], ['bonus', false]]);
  });
});
