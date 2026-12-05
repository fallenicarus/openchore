import { describe, it, expect } from 'vitest';
import type { CalendarEvent, CalendarView } from '../types';
import { addDays, comingDays, endOn, shareRows, startOn, todayParts } from './WallCalendar.data';

const ev = (title: string, start_date: string, from?: string, to?: string, end_date = start_date): CalendarEvent => ({
  title, start_date, end_date, color: '#000000', user_id: null,
  all_day: !from, start: from && `${start_date}T${from}:00Z`, end: to && `${end_date}T${to}:00Z`,
});
const view = (events: CalendarEvent[]): CalendarView => ({ visible: true, configured: true, stale: false, today: '2026-12-05', events });

describe('calendar days', () => {
  it('splits today into next and the rest, dropping what is over', () => {
    const v = view([
      ev('Visit', '2026-12-04', undefined, undefined, '2026-12-06'),
      ev('Over', '2026-12-05', '08:00', '09:00'),
      ev('Running', '2026-12-05', '11:00', '13:00'),
      ev('Party', '2026-12-05', '14:00', '15:00'),
      ev('Dinner', '2026-12-05', '19:00', '20:00'),
    ]);
    const parts = todayParts(v, new Date('2026-12-05T12:00:00Z'));
    expect(parts.next?.title).toBe('Party');
    expect(parts.rest.map((e) => e.title)).toEqual(['Visit', 'Running', 'Dinner']);
  });

  it('lists six days, with long events on each day they cover', () => {
    const days = comingDays(view([ev('Visit', '2026-12-05', undefined, undefined, '2026-12-07')]));
    expect(days.map((d) => d.day)[5]).toBe('2026-12-11');
    expect(days.map((d) => d.events.length)).toEqual([1, 1, 0, 0, 0, 0]);
  });

  it('counts days across clock changes and gives no time to carried-over events', () => {
    expect(addDays('2027-03-13', 2)).toBe('2027-03-15');
    expect(startOn(ev('Night', '2026-12-04', '23:00', '01:00', '2026-12-05'), '2026-12-05')).toBeNull();
    expect(endOn(ev('Night', '2026-12-04', '23:00', '01:00', '2026-12-05'), '2026-12-05')?.toISOString()).toBe('2026-12-05T01:00:00.000Z');
    expect(endOn(ev('Long', '2026-12-04', '23:00', '01:00', '2026-12-06'), '2026-12-05')).toBeNull();
  });

  it('keeps every day on screen when some are busy', () => {
    expect(shareRows([3, 0, 5, 1, 2, 4], 9, 3)).toEqual([2, 0, 2, 1, 2, 1]);
    expect(shareRows([1, 0, 0, 0, 0, 3], 9, 3)).toEqual([1, 0, 0, 0, 0, 3]);
  });
});
