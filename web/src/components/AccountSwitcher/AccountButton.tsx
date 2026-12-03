import { useTranslation } from 'react-i18next';
import { useAuth } from '../../AuthContext';
import { PersonAvatar } from '../PersonAvatar/PersonAvatar';
import s from './AccountSwitcher.module.css';

/** The signed-in person's picture on Manage and Reports; opens "Switch person". */
export function AccountButton({ onClick }: { onClick: () => void }) {
  const { t } = useTranslation();
  const { user } = useAuth();
  if (!user) return null;
  return (
    <button type="button" className={s.account} onClick={onClick} aria-label={t('switcher.open', { name: user.name })}>
      <PersonAvatar key={user.avatar_url} user={user} size="sm" />
    </button>
  );
}
