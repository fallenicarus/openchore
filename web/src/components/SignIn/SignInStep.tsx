import { useTranslation } from 'react-i18next';
import { api } from '../../api';
import { Button, Icon } from '../../design';
import PinPad from '../PinPad/PinPad';
import { PersonAvatar } from '../PersonAvatar/PersonAvatar';
import type { SignInFlow } from './useSignIn';
import styles from './SignIn.module.css';

/** The chosen person and whatever their sign-in asks for. */
export function SignInStep({ flow }: { flow: SignInFlow }) {
  const { t } = useTranslation();
  const {
    pendingUser, step, error, busy, legacyPasscode, newPin, confirmPin, linkedProviders,
    providerName, attemptLogin, handleClaim, setLegacyPasscode, setNewPin, setConfirmPin,
  } = flow;
  if (!pendingUser || !step) return null;
  return (
    <div className={styles.signInBody}>
      <PersonAvatar user={pendingUser} size="lg" />
      <h1 className={styles.signInName}>{pendingUser.name}</h1>

      {step.kind === 'pin' && (
        <PinPad
          prompt={t('profile.enterPin')}
          error={error}
          length={pendingUser.pin_length}
          pictures={pendingUser.pin_pictures}
          onSubmit={(pin) => attemptLogin(pendingUser, { pin })}
        />
      )}

      {step.kind === 'oidc' && (
        <p className={styles.hint}>{t('profile.signInWithLinked')}</p>
      )}

      {linkedProviders.length > 0 && (
        <div className={styles.oidc}>
          {step.kind === 'pin' && <div className={styles.divider}><span>{t('profile.or')}</span></div>}
          {linkedProviders.map(id => (
            <a key={id} className={styles.oidcBtn} href={api.auth.oidcLoginURL(id, pendingUser.id)}>
              {t('profile.continueWith', { provider: providerName(id) })}
              <Icon name="chev" />
            </a>
          ))}
        </div>
      )}

      {step.kind !== 'pin' && error && (
        <p className={styles.error} role="alert">{error}</p>
      )}

      {step.kind === 'claim' && (
        <form className={styles.claim} onSubmit={handleClaim}>
          <p className={styles.hint}>
            {step.legacyPasscode ? t('profile.claim.introLegacy') : t('profile.claim.intro')}
          </p>
          {step.legacyPasscode && (
            <label className={styles.field}>
              <span>{t('profile.claim.legacyPasscode')}</span>
              <input
                type="password"
                autoComplete="current-password"
                value={legacyPasscode}
                onChange={e => setLegacyPasscode(e.target.value)}
                required
              />
            </label>
          )}
          <label className={styles.field}>
            <span>{t('profile.claim.newPin')}</span>
            <input
              type="password"
              inputMode="numeric"
              autoComplete="new-password"
              value={newPin}
              onChange={e => setNewPin(e.target.value.replace(/\D/g, '').slice(0, 8))}
              required
            />
          </label>
          <label className={styles.field}>
            <span>{t('profile.claim.confirmPin')}</span>
            <input
              type="password"
              inputMode="numeric"
              autoComplete="new-password"
              value={confirmPin}
              onChange={e => setConfirmPin(e.target.value.replace(/\D/g, '').slice(0, 8))}
              required
            />
          </label>
          <Button type="submit" block disabled={busy}>
            {t('profile.claim.submit')}
          </Button>
        </form>
      )}
    </div>
  );
}
