// A paid daily bonus doesn't change by itself when a parent undoes points or
// gives a negative behaviour afterwards. This asks the parent: keep it, or
// take it back.
import { useCallback, useState } from 'react';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { api, APIError } from '../../api';
import type { BonusStatus } from '../../types';
import { signedPoints } from './signedPoints';
import s from './BonusPrompt.module.css';

interface Prompt { status: BonusStatus; userId: number; name?: string }

/**
 * `check(userId)` after anything that may have lowered someone's day; shows
 * `prompt` where the hook is used. `onChanged` runs after a bonus is taken back.
 */
export function useBonusPrompt(onChanged?: () => void): { check: (userId: number, name?: string) => Promise<void>; clear: () => void; prompt: ReactNode } {
  const { t } = useTranslation();
  const [open, setOpen] = useState<Prompt | null>(null);
  const [error, setError] = useState('');

  const check = useCallback(async (userId: number, name?: string) => {
    try {
      const status = await api.behaviourGoals.bonusStatus(userId);
      setError('');
      setOpen(status.below_target && status.bonus_transaction_id ? { status, userId, name } : null);
    } catch {
      // Not a parent, or offline: nothing to ask.
      setOpen(null);
    }
  }, []);

  const clear = useCallback(() => { setOpen(null); setError(''); }, []);

  const takeBack = async () => {
    if (!open?.status.bonus_transaction_id) return;
    try {
      await api.points.undo(open.status.bonus_transaction_id);
      setOpen(null);
      onChanged?.();
    } catch (e) {
      setError(e instanceof APIError ? e.message : t('behaviours.failed'));
    }
  };

  const prompt = open && (
    <div className={s.prompt} role="alert">
      <p className={s.text}>
        {t('behaviours.bonusPrompt.text', {
          name: open.name ?? t('behaviours.bonusPrompt.someone'),
          bonus: signedPoints(open.status.bonus_amount),
          counted: open.status.counted,
          target: open.status.target,
        })}
      </p>
      <div className={s.actions}>
        <button type="button" className={s.button} onClick={() => setOpen(null)}>{t('behaviours.bonusPrompt.keep')}</button>
        <button type="button" className={`${s.button} ${s.primary}`} onClick={takeBack}>{t('behaviours.bonusPrompt.takeBack')}</button>
      </div>
      {error && <p className={s.error}>{error}</p>}
    </div>
  );
  return { check, clear, prompt };
}
