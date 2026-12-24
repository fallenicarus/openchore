// @vitest-environment jsdom
import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { fetchPublicUserData } from '../api';
import type { User } from '../types';
import { useFamilyToday } from './ProfileSelection.data';

vi.mock('../api', () => ({ fetchPublicUserData: vi.fn() }));

const users = [{ id: 1, name: 'Ava', role: 'child' }, { id: 2, name: 'Ben', role: 'child' }] as User[];
let failing: RegExp | null;
let balance: number;

const refresh = () => act(() => vi.advanceTimersByTimeAsync(60_000));

beforeEach(() => {
  vi.useFakeTimers();
  vi.setSystemTime(new Date(2026, 11, 23, 12, 0));
  failing = null;
  balance = 7;
  vi.mocked(fetchPublicUserData).mockImplementation(async (path: string) => {
    if (failing?.test(path)) throw new Error('offline');
    return (path.includes('/chores') ? [{ category: 'core', completed: true }] : { balance }) as never;
  });
});
afterEach(() => vi.useRealTimers());

describe('useFamilyToday', () => {
  it('keeps the last good value of whatever a refresh could not read', async () => {
    const { result } = renderHook(() => useFamilyToday(users));
    await act(() => vi.advanceTimersByTimeAsync(0));
    expect(result.current[1]).toMatchObject({ done: 1, total: 1, balance: 7 });

    failing = /./;
    await refresh();
    expect(result.current[1]).toMatchObject({ done: 1, total: 1, balance: 7 });
    expect(result.current[2]).toMatchObject({ done: 1, balance: 7 });

    // Only one person's chores fail: their points still move on.
    failing = /users\/1\/chores/;
    balance = 9;
    await refresh();
    expect(result.current[1]).toMatchObject({ done: 1, balance: 9 });

    failing = /points/;
    await refresh();
    expect(result.current[2]).toMatchObject({ done: 1, balance: 9 });
  });

  it("does not carry yesterday's ticks past midnight", async () => {
    vi.setSystemTime(new Date(2026, 11, 23, 23, 59, 30));
    const { result } = renderHook(() => useFamilyToday(users));
    await act(() => vi.advanceTimersByTimeAsync(0));
    failing = /chores/;
    await refresh();
    expect(result.current[1]).toBeUndefined();
  });
});
