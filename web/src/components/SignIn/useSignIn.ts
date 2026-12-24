// Signing in as one person: what their profile asks for (nothing, a PIN, a
// linked account, or a first PIN for a parent) and the request itself. Used
// by the family picker and the "Switch person" sheet.
import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, APIError } from '../../api';
import { useAuth } from '../../AuthContext';
import type { AuthProvider, AuthSession, User } from '../../types';

// What the tapped profile needs before it can sign in.
export type Step =
  | { kind: 'pin' }
  | { kind: 'oidc' }
  | { kind: 'claim'; legacyPasscode: boolean };

/** The PIN is asked for on opening the profile, not only for spending (User.PinLocksProfile on the server). */
const pinLocks = (u: User) => u.has_pin
  && (u.role === 'admin' || u.auth_providers.length > 0 || !!u.pin_for?.includes('open'));

export const isLocked = (u: User) => pinLocks(u) || u.auth_providers.length > 0;

export function useSignIn(providers: AuthProvider[], onSignedIn: (auth: AuthSession) => void) {
  const { t } = useTranslation();
  const { signInOptions } = useAuth();
  const [pendingUser, setPendingUser] = useState<User | null>(null);
  const [step, setStep] = useState<Step | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [legacyPasscode, setLegacyPasscode] = useState('');
  const [newPin, setNewPin] = useState('');
  const [confirmPin, setConfirmPin] = useState('');

  const providerName = useMemo(() => {
    const byId = new Map(providers.map(p => [p.id, p.name]));
    return (id: string) => byId.get(id) ?? id;
  }, [providers]);

  // A provider removed in Settings keeps its links (re-adding it restores
  // them), so only offer the ones that still exist.
  const usableProviders = (user: User) => user.auth_providers.filter(id => providers.some(p => p.id === id));
  const linkedProviders = pendingUser ? usableProviders(pendingUser) : [];
  // With PIN sign-in turned off, someone who can use a linked account must.
  const pinAllowed = (user: User) => signInOptions.pin_sign_in || usableProviders(user).length === 0;

  const reset = () => {
    // A request on its way may still sign them in: wait for its answer.
    if (busy) return;
    setPendingUser(null);
    setStep(null);
    setError('');
    setLegacyPasscode('');
    setNewPin('');
    setConfirmPin('');
  };

  const describeError = (e: unknown): string => {
    if (e instanceof APIError) {
      const code = e.data?.code;
      if (code === 'incorrect_pin') return t('profile.incorrectPin');
      if (code === 'incorrect_passcode') return t('profile.incorrectPasscode');
      if (code === 'locked_out') {
        return t('profile.lockedOut', { seconds: e.data?.retry_after_seconds ?? 30 });
      }
      return e.message;
    }
    return t('profile.couldNotVerifyPin');
  };

  const attemptLogin = async (user: User, extra: { pin?: string; legacy_passcode?: string; new_pin?: string } = {}) => {
    setBusy(true);
    // Clear first so a repeated error (a second wrong PIN) still resets the pad.
    setError('');
    try {
      const auth = await api.auth.login({ user_id: user.id, ...extra });
      onSignedIn(auth);
    } catch (e) {
      if (e instanceof APIError && e.status === 403 && e.data?.code === 'admin_setup_required') {
        setError('');
        setStep({ kind: 'claim', legacyPasscode: !!e.data?.legacy_passcode });
      } else if (e instanceof APIError && e.status === 403 && e.data?.code === 'oidc_required') {
        setError('');
        setStep({ kind: 'oidc' });
      } else {
        // A parent put the PIN back on opening the profile since the list loaded.
        if (e instanceof APIError && e.data?.code === 'incorrect_pin' && !extra.pin) {
          setStep({ kind: 'pin' });
          return;
        }
        setError(describeError(e));
      }
    } finally {
      setBusy(false);
    }
  };

  const select = (user: User) => {
    setError('');
    setStep(null);
    setPendingUser(user);
    if (pinLocks(user) && pinAllowed(user)) {
      setStep({ kind: 'pin' });
      return;
    }
    if (user.auth_providers.length > 0) {
      setStep({ kind: 'oidc' });
      return;
    }
    attemptLogin(user);
  };

  const handleClaim = (e: React.FormEvent) => {
    e.preventDefault();
    if (!pendingUser || !step || step.kind !== 'claim') return;
    if (!/^\d{4,8}$/.test(newPin)) {
      setError(t('profile.claim.pinFormat'));
      return;
    }
    if (newPin !== confirmPin) {
      setError(t('profile.claim.pinMismatch'));
      return;
    }
    attemptLogin(pendingUser, {
      new_pin: newPin,
      ...(step.legacyPasscode ? { legacy_passcode: legacyPasscode } : {}),
    });
  };

  return {
    pendingUser, step, error, busy, legacyPasscode, newPin, confirmPin, linkedProviders,
    providerName, select, reset, attemptLogin, handleClaim, setLegacyPasscode, setNewPin, setConfirmPin,
  };
}

export type SignInFlow = ReturnType<typeof useSignIn>;
