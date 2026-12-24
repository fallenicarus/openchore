import { describe, expect, it } from 'vitest';
import type { Chore, ChoreSchedule } from '../../types';
import { weekendOnlyChores } from './HolidaysSection.data';

const chores = [{ id: 1, title: 'Teeth' }, { id: 2, title: 'Car' }, { id: 3, title: 'Garden' }, { id: 4, title: 'Old' }] as Chore[];
const row = (chore_id: number, assigned_to: number, day_of_week: number, extra = {}) =>
  ({ chore_id, assigned_to, day_of_week, ...extra }) as ChoreSchedule;
const schedules = [
  ...[0, 1, 2, 3, 4, 5, 6].map((d) => row(1, 10, d)),
  row(2, 10, 6), row(3, 11, 0), row(4, 10, 6, { end_date: '2026-01-01' }),
];
const names = (use_day: 'saturday' | 'sunday', user_ids?: number[]) =>
  weekendOnlyChores(chores, schedules, { use_day, everyone: !user_ids, user_ids: user_ids ?? [] }, '2026-06-01').map((c) => c.title);

describe('weekendOnlyChores', () => {
  it('lists chores that are only due on the chosen weekend day', () => {
    expect(names('saturday')).toEqual(['Car']);
    expect(names('sunday')).toEqual(['Garden']);
  });
  it('looks only at the people the holiday covers', () => {
    expect(names('saturday', [11])).toEqual([]);
    expect(names('sunday', [10])).toEqual([]);
  });
});
