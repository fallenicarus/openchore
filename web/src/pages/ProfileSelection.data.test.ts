import { describe, expect, it } from 'vitest';
import type { ScheduledChore, User } from '../types';
import { dayFraction, findUserBySlug, orderFamily, slugify, stripMembers, summarizeDay, rewardTiers } from './ProfileSelection.data';
import { firstFreeColor } from './SetupWizard.data';

function chore(category: ScheduledChore['category'], completed: boolean, completed_at?: string): ScheduledChore {
  return { category, completed, completed_at } as ScheduledChore;
}

function user(id: number, name: string, role: User['role'], paused = false): User {
  return { id, name, role, paused } as User;
}

describe('dayFraction', () => {
  it('maps 7 am – 9 pm onto 0–1 and clamps outside it', () => {
    expect(dayFraction(new Date(2026, 8, 24, 7, 0))).toBe(0);
    expect(dayFraction(new Date(2026, 8, 24, 14, 0))).toBeCloseTo(0.5);
    expect(dayFraction(new Date(2026, 8, 24, 21, 0))).toBe(1);
    expect(dayFraction(new Date(2026, 8, 24, 5, 0))).toBe(0);
    expect(dayFraction(new Date(2026, 8, 24, 23, 0))).toBe(1);
  });
});

describe('summarizeDay', () => {
  it('leaves a rejected chore to do', () => {
    const rejected = { ...chore('required', true, new Date().toISOString()), completion_status: 'rejected' } as ScheduledChore;
    const s = summarizeDay([rejected, chore('core', true)]);
    expect(s.done).toBe(1);
    expect(s.items[0]).toEqual({ cat: s.items[0].cat, done: false, at: undefined });
  });

  it('counts done chores and orders items Must do, Every day, Bonus', () => {
    const at = new Date(2026, 8, 24, 14, 0).toISOString();
    const s = summarizeDay([
      chore('bonus', false),
      chore('core', true, at),
      chore('required', true),
      chore('required', false),
    ], 40);
    expect(s.total).toBe(4);
    expect(s.done).toBe(2);
    expect(s.balance).toBe(40);
    expect(s.items.map((x) => x.cat)).toEqual(['essential', 'essential', 'daily', 'bonus']);
    const daily = s.items.find((x) => x.cat === 'daily');
    expect(daily?.done).toBe(true);
    expect(daily?.at).toBeCloseTo(0.5);
  });

  it('handles a day with no chores', () => {
    expect(summarizeDay([])).toEqual({ items: [], done: 0, total: 0, balance: null });
  });
});

describe('orderFamily and stripMembers', () => {
  const users = [
    user(1, 'Alex', 'admin'),
    user(4, 'Lily', 'child'),
    user(3, 'Emma', 'child'),
    user(2, 'Jamie', 'admin'),
    user(6, 'Zed', 'child', true),
  ];

  it('lists kids then grown-ups, each by name', () => {
    const { kids, parents } = orderFamily(users);
    expect(kids.map((u) => u.name)).toEqual(['Emma', 'Lily', 'Zed']);
    expect(parents.map((u) => u.name)).toEqual(['Alex', 'Jamie']);
  });

  it('shows everyone not paused who has chores today, parents included', () => {
    const { kids, parents } = orderFamily(users);
    const day = (total: number) => ({ items: [], done: 0, total, balance: null });
    const strip = stripMembers([...kids, ...parents], { 1: day(3), 2: day(0), 3: day(5), 4: day(2), 6: day(4) });
    expect(strip.map((u) => u.name)).toEqual(['Emma', 'Lily', 'Alex']);
  });
});

describe('firstFreeColor', () => {
  it('picks the first colour nobody has', () => {
    expect(firstFreeColor([])).toBe('coral');
    expect(firstFreeColor(['coral', 'mint'])).toBe('butter');
    expect(firstFreeColor(['mint', undefined])).toBe('coral');
  });

  it('falls back to the first colour when all are taken', () => {
    expect(firstFreeColor(['coral', 'mint', 'butter', 'sky', 'rose', 'leaf', 'lilac', 'sand'])).toBe('coral');
  });
});

describe('slugify', () => {
  it('lowercases, drops accents and joins words with dashes', () => {
    expect(slugify('Emma')).toBe('emma');
    expect(slugify('Mary Jo')).toBe('mary-jo');
    expect(slugify('  José  ')).toBe('jose');
    expect(slugify("O'Brien-Smith")).toBe('o-brien-smith');
    expect(slugify('!!!')).toBe('');
  });
});

describe('findUserBySlug', () => {
  const family = [user(1, 'Emma', 'child'), user(2, 'Mary Jo', 'child'), user(3, 'Alex', 'admin')];

  it('finds a person whatever the case or spacing of the link', () => {
    expect(findUserBySlug(family, 'emma')?.id).toBe(1);
    expect(findUserBySlug(family, 'EMMA')?.id).toBe(1);
    expect(findUserBySlug(family, 'mary-jo')?.id).toBe(2);
    expect(findUserBySlug(family, 'Mary Jo')?.id).toBe(2);
    expect(findUserBySlug(family, 'alex')?.id).toBe(3);
  });

  it('finds nobody for an unknown or empty slug', () => {
    expect(findUserBySlug(family, 'zed')).toBeUndefined();
    expect(findUserBySlug(family, '')).toBeUndefined();
  });

  it('finds nobody when two people share a slug', () => {
    const twins = [...family, user(4, 'emma', 'child')];
    expect(findUserBySlug(twins, 'emma')).toBeUndefined();
  });
});

describe('rewardTiers', () => {
  const r = (id: number, cost: number, saved = false) => ({ id, name: `R${id}`, cost, saved });
  const all = [r(1, 20), r(2, 50), r(3, 100), r(4, 150), r(5, 200), r(6, 300), r(7, 500)];

  it('lists all they can get, dearest first, then the next four', () => {
    const { ready, next } = rewardTiers(all, 110);
    expect(ready.map((x) => x.id)).toEqual([3, 2, 1]);
    expect(next.map((x) => x.reward.id)).toEqual([4, 5, 6, 7]);
    expect(next.map((x) => x.fill)).toEqual([0.2, 0, 0, 0]);
  });

  it('still offers what is affordable after spending', () => {
    // 110 - 50 = 60: the 50 one is on offer again.
    expect(rewardTiers(all, 60).ready.map((x) => x.id)).toEqual([2, 1]);
  });

  it('copes with debt, equal prices and saved-up rewards', () => {
    const { ready, next } = rewardTiers([r(1, 20), r(2, 20), r(3, 90, true)], -5);
    expect(ready.map((x) => x.id)).toEqual([3]);
    expect(next.map((x) => x.fill)).toEqual([0, 0]);
  });
});
