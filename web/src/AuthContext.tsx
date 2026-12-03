import React, { createContext, useContext, useState, useEffect, useCallback, useRef } from 'react';
import { api, SESSION_EXPIRED_EVENT } from './api';
import type { AuthSession, SessionInfo, SignInOptions, User } from './types';
import { clearAutoSignIn } from './signInRedirect';

interface AuthContextType {
  user: User | null;
  session: SessionInfo | null;
  isLoading: boolean;
  isAdmin: boolean;
  // How the household signs in (Manage → Settings → Sign-in).
  signInOptions: SignInOptions;
  reloadSignInOptions: () => Promise<void>;
  // True after signing out on this page, so the app doesn't send the person
  // straight back to a sign-in provider that might sign them in again.
  signedOutHere: boolean;
  // Adopt a session the server just issued (login, setup).
  signIn: (auth: AuthSession) => void;
  // Update the signed-in user's profile after an edit (theme, avatar, PIN...).
  setUser: (user: User) => void;
  // Re-read the session from the server (e.g. after returning from an OIDC
  // provider).
  refresh: () => Promise<void>;
  signOut: () => Promise<void>;
}

const AuthContext = createContext<AuthContextType | undefined>(undefined);

const DEFAULT_SIGN_IN_OPTIONS: SignInOptions = { pin_sign_in: true, start_page: 'picker' };

// The session itself lives in an HttpOnly cookie; this context only mirrors
// what the server reports from /api/auth/me.
export const AuthProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const [user, setUserState] = useState<User | null>(null);
  const [session, setSession] = useState<SessionInfo | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [signInOptions, setSignInOptions] = useState<SignInOptions>(DEFAULT_SIGN_IN_OPTIONS);
  const [signedOutHere, setSignedOutHere] = useState(false);

  // Counts sign-ins and sign-outs, so a /me reply that was already on its way
  // can't bring the previous person back after a switch.
  const epoch = useRef(0);

  const refresh = useCallback(async () => {
    const startedAt = epoch.current;
    try {
      const me = await api.auth.me();
      if (startedAt !== epoch.current) return;
      setUserState(me.user);
      setSession(me.session);
      setSignedOutHere(false);
      clearAutoSignIn();
    } catch {
      if (startedAt !== epoch.current) return;
      setUserState(null);
      setSession(null);
    }
  }, []);

  const reloadSignInOptions = useCallback(async () => {
    try {
      setSignInOptions(await api.auth.options());
    } catch {
      // Keep the defaults (or the last known options).
    }
  }, []);

  useEffect(() => {
    // Profiles used to be remembered client-side; that key is meaningless now.
    try { localStorage.removeItem('openchore_user'); } catch { /* ignore */ }
    Promise.all([refresh(), reloadSignInOptions()]).finally(() => setIsLoading(false));
  }, [refresh, reloadSignInOptions]);

  useEffect(() => {
    const onExpired = () => {
      setUserState(null);
      setSession(null);
    };
    window.addEventListener(SESSION_EXPIRED_EVENT, onExpired);
    return () => window.removeEventListener(SESSION_EXPIRED_EVENT, onExpired);
  }, []);

  const signIn = useCallback((auth: AuthSession) => {
    epoch.current += 1;
    setUserState(auth.user);
    setSession(auth.session);
    setSignedOutHere(false);
    clearAutoSignIn();
  }, []);

  // Only ever updates the person signed in: a save that finishes after a
  // switch is dropped here.
  const setUser = useCallback((u: User) => setUserState(cur => (cur?.id === u.id ? u : cur)), []);

  const signOut = useCallback(async () => {
    epoch.current += 1;
    const startedAt = epoch.current;
    try {
      await api.auth.logout();
    } catch {
      // The cookie is cleared server-side; nothing else to do.
    }
    // Someone signed in while this was on its way: leave them be.
    if (startedAt !== epoch.current) return;
    setUserState(null);
    setSession(null);
    setSignedOutHere(true);
  }, []);

  return (
    <AuthContext.Provider value={{
      user, session, isLoading, isAdmin: user?.role === 'admin',
      signInOptions, reloadSignInOptions, signedOutHere,
      signIn, setUser, refresh, signOut,
    }}>
      {children}
    </AuthContext.Provider>
  );
};

export const useAuth = () => {
  const context = useContext(AuthContext);
  if (!context) throw new Error('useAuth must be used within AuthProvider');
  return context;
};
