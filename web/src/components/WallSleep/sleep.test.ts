import { describe, expect, it } from 'vitest';
import type { WallSleep } from '../../types';
import { sleepModeAt } from './sleep';

const cfg: WallSleep = {
  enabled: true, start: '22:00', wake: '06:00', weekend_start: '23:00', weekend_wake: '07:30', dim: true, dim_start: '20:00',
};
// 2026-12-07 is a Monday.
const at = (day: number, hhmm: string) => new Date(`2026-12-${String(day).padStart(2, '0')}T${hhmm}:00`);

describe('sleepModeAt', () => {
  it('is awake when switched off', () => {
    expect(sleepModeAt({ ...cfg, enabled: false }, at(7, '23:30'))).toBe('awake');
    expect(sleepModeAt(null, at(7, '23:30'))).toBe('awake');
  });
  it('dims in the evening, then goes black, then wakes', () => {
    expect(sleepModeAt(cfg, at(7, '12:00'))).toBe('awake');
    expect(sleepModeAt(cfg, at(7, '20:00'))).toBe('dim');
    expect(sleepModeAt(cfg, at(7, '21:59'))).toBe('dim');
    expect(sleepModeAt(cfg, at(7, '22:00'))).toBe('asleep');
    expect(sleepModeAt(cfg, at(8, '02:00'))).toBe('asleep');
    expect(sleepModeAt(cfg, at(8, '05:59'))).toBe('asleep');
    expect(sleepModeAt(cfg, at(8, '06:00'))).toBe('awake');
  });
  it('does not dim when dimming is off', () => {
    expect(sleepModeAt({ ...cfg, dim: false }, at(7, '21:00'))).toBe('awake');
  });
  it('uses the weekend times for Friday and Saturday nights', () => {
    // Fri 2026-12-11: bedtime 23:00; Sat morning wakes at 07:30.
    expect(sleepModeAt(cfg, at(11, '22:30'))).toBe('dim');
    expect(sleepModeAt(cfg, at(11, '23:00'))).toBe('asleep');
    expect(sleepModeAt(cfg, at(12, '07:00'))).toBe('asleep');
    expect(sleepModeAt(cfg, at(12, '07:30'))).toBe('awake');
    // Sat night to Sunday morning is weekend too.
    expect(sleepModeAt(cfg, at(12, '23:30'))).toBe('asleep');
    expect(sleepModeAt(cfg, at(13, '07:29'))).toBe('asleep');
    expect(sleepModeAt(cfg, at(13, '07:30'))).toBe('awake');
    // Sunday night is a weekday night again: bed at 22:00, up at 06:00 Monday.
    expect(sleepModeAt(cfg, at(13, '22:00'))).toBe('asleep');
    expect(sleepModeAt(cfg, at(14, '06:00'))).toBe('awake');
  });
  it('handles a window that starts after midnight', () => {
    const late = { ...cfg, start: '00:30', wake: '06:00' };
    expect(sleepModeAt(late, at(8, '00:29'))).toBe('dim');
    expect(sleepModeAt(late, at(8, '00:30'))).toBe('asleep');
    expect(sleepModeAt(late, at(8, '05:59'))).toBe('asleep');
  });
  it('never sleeps when start equals wake', () => {
    expect(sleepModeAt({ ...cfg, start: '06:00', wake: '06:00' }, at(7, '03:00'))).toBe('awake');
  });
});
