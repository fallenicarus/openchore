import { describe, it, expect } from 'vitest';
import { hasAnswer, lockOf, timeLabel } from './WallFun.data';
import type { WallAI } from '../../types';

const wall = (over: Partial<WallAI>): WallAI => ({ day: '2026-12-06', reveal_open: true, reveal_mode: 'anytime', ...over });

describe('lockOf', () => {
  it('is open when answers are allowed', () => {
    expect(lockOf(wall({}))).toBeNull();
  });
  it('says when a timed rule opens', () => {
    expect(lockOf(wall({ reveal_open: false, reveal_mode: 'time', opens_at: '16:00' }))).toEqual({ kind: 'time', at: '16:00' });
  });
  it('asks for a parent when they decide', () => {
    expect(lockOf(wall({ reveal_open: false, reveal_mode: 'parent' }))).toEqual({ kind: 'parent' });
  });
});

describe('timeLabel', () => {
  it('formats a time of day', () => {
    expect(timeLabel('16:00', 'en-US')).toMatch(/4:00\s?PM/i);
  });
  it('leaves nonsense alone', () => {
    expect(timeLabel('soon', 'en-US')).toBe('soon');
  });
});

describe('hasAnswer', () => {
  it('is true for a riddle with an answer', () => {
    expect(hasAnswer({ kind: 'riddle', text: 'q', answer: 'a' }, wall({}))).toBe(true);
  });
  it('is true while locked, since the server holds the answer back', () => {
    expect(hasAnswer({ kind: 'riddle', text: 'q' }, wall({ reveal_open: false, reveal_mode: 'parent' }))).toBe(true);
  });
  it('is false for a joke with no punchline', () => {
    expect(hasAnswer({ kind: 'joke', text: 'A whole joke.' }, wall({}))).toBe(false);
  });
});
