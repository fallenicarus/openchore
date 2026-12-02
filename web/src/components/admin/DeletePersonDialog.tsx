import React, { useEffect, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Pause, Trash2 } from 'lucide-react';
import Modal from '../Modal/Modal';
import { api, APIError } from '../../api';
import type { User } from '../../types';
import ui from './ui.module.css';

interface Props {
  user: User;
  onClose: () => void;
  /** After the person was deleted or paused: reload the list. */
  onDone: () => void;
}

/**
 * Deleting a person can't be undone and takes their whole history with
 * them, so it asks first, says what goes, offers Pause as the gentler
 * option, and wants the name typed so a stray tap on a shared tablet
 * can't do it.
 */
export const DeletePersonDialog: React.FC<Props> = ({ user, onClose, onDone }) => {
  const { t } = useTranslation();
  const [typed, setTyped] = useState('');
  const [balance, setBalance] = useState<number | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const inputId = useId();

  useEffect(() => {
    api.points.getForUser(user.id).then(p => setBalance(p.balance)).catch(() => setBalance(null));
  }, [user.id]);

  const matches = typed.trim().toLocaleLowerCase() === user.name.trim().toLocaleLowerCase();

  const remove = async () => {
    if (!matches) {
      setError(t('admin.usersTab.deleteTypeNameError', { name: user.name }));
      return;
    }
    setBusy(true);
    setError('');
    try {
      await api.users.delete(user.id);
      onDone();
      onClose();
    } catch (err) {
      setError(err instanceof APIError ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const pause = async () => {
    setBusy(true);
    setError('');
    try {
      await api.users.pause(user.id);
      onDone();
      onClose();
    } catch (err) {
      setError(err instanceof APIError ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal isOpen onClose={onClose} title={t('admin.usersTab.deleteConfirmTitle', { name: user.name })} maxWidth="460px">
      <div className={ui.formGrid}>
        <div>
          <p>{t('admin.usersTab.deleteConfirmBody', { name: user.name })}</p>
          <ul>
            <li>{t('admin.usersTab.deleteLosesHistory')}</li>
            <li>{!balance
              ? t('admin.usersTab.deleteLosesPointsUnknown')
              : t('admin.usersTab.deleteLosesPoints', { count: balance })}</li>
            <li>{t('admin.usersTab.deleteLosesRest')}</li>
          </ul>
        </div>
        {!user.paused && <p className={ui.help}>{t('admin.usersTab.deletePauseHint')}</p>}
        <label className={ui.field} htmlFor={inputId}>
          <span className={ui.label}>{t('admin.usersTab.deleteTypeName', { name: user.name })}</span>
          <input
            id={inputId}
            className={ui.input}
            value={typed}
            autoComplete="off"
            autoCapitalize="off"
            spellCheck={false}
            onChange={e => { setTyped(e.target.value); setError(''); }}
            onKeyDown={e => { if (e.key === 'Enter') { e.preventDefault(); remove(); } }}
          />
        </label>
        {error && <p className={ui.msgError} role="alert">{error}</p>}
        <div className={ui.actions}>
          <button type="button" className={ui.btnDanger} onClick={remove} disabled={busy}>
            <Trash2 aria-hidden /> {t('admin.usersTab.deleteConfirmBtn', { name: user.name })}
          </button>
          {!user.paused && (
            <button type="button" className={ui.btn} onClick={pause} disabled={busy}>
              <Pause aria-hidden /> {t('admin.usersTab.deletePauseInstead')}
            </button>
          )}
          <button type="button" className={ui.btnGhost} onClick={onClose} disabled={busy}>
            {t('admin.usersTab.deleteCancel', { name: user.name })}
          </button>
        </div>
      </div>
    </Modal>
  );
};
