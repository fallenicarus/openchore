// @vitest-environment jsdom
import { act, cleanup, renderHook, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { api } from './api';
import { AuthProvider, useAuth } from './AuthContext';
import type { AuthSession, User } from './types';

const session = (id: number, name: string) =>
  ({ user: { id, name } as User, session: { persistent: false } }) as unknown as AuthSession;

async function setup() {
  vi.spyOn(api.auth, 'options').mockResolvedValue({ pin_sign_in: true, start_page: 'picker' });
  const me = vi.spyOn(api.auth, 'me').mockResolvedValue(session(1, 'Emma'));
  const hook = renderHook(() => useAuth(), { wrapper: AuthProvider });
  await waitFor(() => expect(hook.result.current.user?.name).toBe('Emma'));
  return { ...hook, me };
}

describe('switching person', () => {
  afterEach(() => { cleanup(); vi.restoreAllMocks(); });

  it('ignores a /me reply that was on its way before the switch', async () => {
    const { result, me } = await setup();
    let reply!: (s: AuthSession) => void;
    me.mockReturnValue(new Promise<AuthSession>((r) => { reply = r; }));
    let pending!: Promise<void>;
    act(() => { pending = result.current.refresh(); });
    act(() => result.current.signIn(session(2, 'Lily')));
    await act(async () => { reply(session(1, 'Emma')); await pending; });
    expect(result.current.user?.name).toBe('Lily');
  });

  it('keeps a sign-in made while a sign-out was still on its way', async () => {
    const { result } = await setup();
    let done!: () => void;
    vi.spyOn(api.auth, 'logout').mockReturnValue(new Promise((r) => { done = () => r(undefined); }));
    let pending!: Promise<void>;
    act(() => { pending = result.current.signOut(); });
    act(() => result.current.signIn(session(2, 'Lily')));
    await act(async () => { done(); await pending; });
    expect(result.current.user?.name).toBe('Lily');
  });

  it('drops a profile save that finishes after the switch', async () => {
    const { result } = await setup();
    const emma = result.current.user!;
    act(() => result.current.signIn(session(2, 'Lily')));
    act(() => result.current.setUser({ ...emma, color: 'mint' }));
    expect(result.current.user?.name).toBe('Lily');
  });
});
