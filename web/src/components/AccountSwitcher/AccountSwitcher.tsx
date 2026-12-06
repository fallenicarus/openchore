// "Switch person": change who is signed in from any signed-in screen. A
// profile with no PIN switches in one tap; the others ask for theirs, and the
// current person stays signed in until the new sign-in succeeds.
import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { api } from '../../api';
import { useAuth } from '../../AuthContext';
import { useGoHome } from '../HomeButton/useGoHome';
import { Icon, type IconName } from '../../design';
import type { AuthProvider, User } from '../../types';
import { orderFamily } from '../../pages/ProfileSelection.data';
import { Sheet } from '../../pages/kid/Sheet';
import k from '../../pages/kid/kid.module.css';
import { PersonAvatar } from '../PersonAvatar/PersonAvatar';
import { TextSizePicker } from '../TextSize/TextSizePicker';
import { SignInStep } from '../SignIn/SignInStep';
import { isLocked, useSignIn } from '../SignIn/useSignIn';
import s from './AccountSwitcher.module.css';

interface AccountSwitcherProps {
  onClose: () => void;
  /** Shows "My settings"; only a person's own screens have them. */
  onSettings?: () => void;
}

export function AccountSwitcher({ onClose, onSettings }: AccountSwitcherProps) {
  const { t } = useTranslation();
  const { user: me, signIn } = useAuth();
  const navigate = useNavigate();
  const [users, setUsers] = useState<User[]>([]);
  const [providers, setProviders] = useState<AuthProvider[] | null>(null);
  const [loadFailed, setLoadFailed] = useState(false);

  useEffect(() => {
    api.users.list().then(setUsers).catch(() => setLoadFailed(true));
    api.auth.providers().then(setProviders).catch(() => setProviders([]));
  }, []);

  const flow = useSignIn(providers ?? [], (auth) => {
    signIn(auth);
    onClose();
    navigate('/');
  });
  const { pendingUser, error, busy } = flow;

  // Closing mid-request would look like cancelling, but the server may
  // already have switched, so the sheet stays until it answers.
  const close = () => { if (!busy) onClose(); };

  const toWall = useGoHome();

  if (pendingUser && flow.step) {
    return (
      <Sheet
        key="signIn"
        title={t('switcher.title')}
        onClose={close}
        leading={(
          <button type="button" className={k.backBtn} onClick={flow.reset} disabled={busy} aria-label={t('kid.sheet.back')}>
            <Icon name="back" />
          </button>
        )}
      >
        <div className={s.signIn}>
          <SignInStep flow={flow} />
        </div>
      </Sheet>
    );
  }

  const { kids, parents } = orderFamily(users);
  const action = (icon: IconName, label: string, hint: string, onClick: () => void) => (
    <button type="button" className={k.settingRow} onClick={onClick} disabled={busy}>
      <Icon name={icon} />
      <span className={k.settingText}>{label}<small>{hint}</small></span>
      <Icon name="chev" />
    </button>
  );

  return (
    <Sheet key="list" title={t('switcher.title')} onClose={close}>
      {(error || loadFailed) && (
        <p className={s.error} role="alert">{error || t('switcher.loadError')}</p>
      )}
      {users.length > 0 && (
        <ul className={`${k.settingsList} ${s.list}`} aria-label={t('switcher.people')}>
          {[...kids, ...parents].map((u) => {
            const current = u.id === me?.id;
            return (
              <li key={u.id}>
                <button
                  type="button"
                  className={`${k.settingRow} ${s.row}`}
                  // Which sign-in a profile gets depends on the providers.
                  disabled={busy || (!current && providers === null)}
                  aria-current={current || undefined}
                  onClick={() => (current ? close() : flow.select(u))}
                >
                  <PersonAvatar user={u} size="sm" />
                  <span className={k.settingText}>
                    {u.name}
                    {current && <small>{t('switcher.signedIn')}</small>}
                  </span>
                  {current ? <Icon name="check" /> : isLocked(u) ? (
                    <span className={s.lock} role="img" aria-label={t('profile.pinProtected')}><Icon name="lock" /></span>
                  ) : <Icon name="chev" />}
                </button>
              </li>
            );
          })}
        </ul>
      )}
      <div className={`${k.settingsList} ${s.actions}`}>
        {onSettings && action('pencil', t('switcher.mySettings'), t('switcher.mySettingsHint'), onSettings)}
        {action('screen', t('switcher.wall'), t('switcher.wallHint'), toWall)}
      </div>
      <TextSizePicker />
    </Sheet>
  );
}
