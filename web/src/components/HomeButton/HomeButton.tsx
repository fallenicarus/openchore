// "Home": a visible button on every signed-in screen that signs the person
// out and shows the wall. Kid screens leave at once; the parent pages
// (Manage, Reports) ask first, because they hold forms and edits.
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Icon } from '../../design';
import Modal from '../Modal/Modal';
import ui from '../admin/ui.module.css';
import { useGoHome } from './useGoHome';
import s from './HomeButton.module.css';

export function HomeButton({ confirm = false, signOut = true, className }: {
  /** Ask "Leave and sign out?" before going (parent pages). */
  confirm?: boolean;
  /** False on the sign-in picker: nobody is signed in, so it only opens the wall. */
  signOut?: boolean;
  className?: string;
}) {
  const { t } = useTranslation();
  const goHome = useGoHome(signOut);
  const [asking, setAsking] = useState(false);

  return (
    <>
      <button
        type="button"
        className={className ? `${s.home} ${className}` : s.home}
        aria-label={t('home.label')}
        title={t('home.label')}
        onClick={() => (confirm ? setAsking(true) : goHome())}
      >
        <Icon name="home" />
      </button>
      {asking && (
        <Modal isOpen onClose={() => setAsking(false)} title={t('home.confirmTitle')} maxWidth="420px">
          <div className={ui.formGrid}>
            <p>{t('home.confirmBody')}</p>
            <div className={ui.actions}>
              <button type="button" className={ui.btnPrimary} onClick={goHome}>{t('home.confirmYes')}</button>
              <button type="button" className={ui.btnGhost} onClick={() => setAsking(false)}>{t('home.stay')}</button>
            </div>
          </div>
        </Modal>
      )}
    </>
  );
}
