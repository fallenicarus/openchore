import { describe, it, expect } from 'vitest';
import { funIndex, funList, hasAnswer, lockOf, offerWrite, regenState, showNewOne, stepFun, timeLabel } from './WallFun.data';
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
  it('is true when there is something to tap for, even while locked', () => {
    expect(hasAnswer({ kind: 'riddle', text: 'q', has_answer: true })).toBe(true);
  });
  it('is false for a joke with no punchline', () => {
    expect(hasAnswer({ kind: 'joke', text: 'A whole joke.', has_answer: false })).toBe(false);
  });
  it('is false when there is no joke', () => {
    expect(hasAnswer(undefined)).toBe(false);
  });
});

describe('funList', () => {
  const a = { kind: 'joke' as const, text: 'a', has_answer: true };
  const b = { kind: 'riddle' as const, text: 'b', has_answer: true };
  it("uses today's list in order", () => {
    expect(funList(wall({ fun: b, fun_today: [a, b] }))).toEqual([a, b]);
  });
  it('falls back to the current one', () => {
    expect(funList(wall({ fun: b }))).toEqual([b]);
  });
  it('is empty with no joke', () => {
    expect(funList(wall({}))).toEqual([]);
  });
});

describe('funIndex and stepFun', () => {
  it('defaults to the newest', () => {
    expect(funIndex(null, 3)).toBe(2);
    expect(funIndex(7, 3)).toBe(2);
    expect(funIndex(0, 3)).toBe(0);
    expect(funIndex(null, 0)).toBe(-1);
  });
  it('stops at both ends', () => {
    expect(stepFun(0, -1, 3)).toBe(0);
    expect(stepFun(1, -1, 3)).toBe(0);
    expect(stepFun(1, 1, 3)).toBe(2);
    expect(stepFun(2, 1, 3)).toBe(2);
  });
});

describe('regenState', () => {
  const st = (per: number, left: number, ai = true) => ({ ai_configured: ai, summary_rewrites_per_day: per, summary_rewrites_left: left });
  it('is hidden without a status, without AI, or when set to 0', () => {
    expect(regenState(null)).toEqual({ show: false });
    expect(regenState(st(3, 3, false))).toEqual({ show: false });
    expect(regenState(st(0, 0))).toEqual({ show: false });
  });
  it('shows what is left, even when none are', () => {
    expect(regenState(st(3, 2))).toEqual({ show: true, left: 2 });
    expect(regenState(st(3, 0))).toEqual({ show: true, left: 0 });
  });
});

describe('showNewOne', () => {
  it('hides for the wall and kids when the limit is 0', () => {
    expect(showNewOne({ new_per_day: 0 }, false)).toBe(false);
    expect(showNewOne({ new_per_day: 0 }, true)).toBe(true);
  });
  it('shows otherwise, including from an older server', () => {
    expect(showNewOne({ new_per_day: 5 }, false)).toBe(true);
    expect(showNewOne({}, false)).toBe(true);
  });
});

describe('offerWrite', () => {
  const w = { auto_write: false, ai_configured: true, summary_rewrites_per_day: 3 };
  it('offers Write with auto-write off, AI set up and no note yet', () => {
    expect(offerWrite(w)).toBe(true);
  });
  it('not once there is a note, with auto-write on, without AI, or at a 0 limit', () => {
    expect(offerWrite({ ...w, summary: 'Hi' })).toBe(false);
    expect(offerWrite({ ...w, auto_write: true })).toBe(false);
    expect(offerWrite({ ...w, ai_configured: false })).toBe(false);
    expect(offerWrite({ ...w, summary_rewrites_per_day: 0 })).toBe(false);
  });
});
