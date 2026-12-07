import React, { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, APIError } from '../../api';
import type { Behaviour, PointTransaction } from '../../types';
import { Points, withPoints } from './Points';
import { signedPoints } from './signedPoints';
import { useBonusPrompt } from './BonusPrompt';
import s from './BehaviourChips.module.css';

interface Props {
  behaviours: Behaviour[];
  userId: number;
  userName: string;
  /** After a tap or an undo changed someone's points. */
  onChanged?: () => void;
}

interface Applied { tx: PointTransaction; name: string }

/**
 * One tap per behaviour: writes a ledger row for the person straight away,
 * then offers Undo for a few seconds (a mistaken tap on a busy tablet).
 */
export const BehaviourChips: React.FC<Props> = ({ behaviours, userId, userName, onChanged }) => {
  const { t } = useTranslation();
  const [busy, setBusy] = useState<number | null>(null);
  const [applied, setApplied] = useState<Applied | null>(null);
  const [error, setError] = useState('');
  const { check, clear, prompt } = useBonusPrompt(onChanged);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  useEffect(() => () => clearTimeout(timer.current), []);
  // Switching person clears the last tap's Undo.
  useEffect(() => { setApplied(null); setError(''); clear(); }, [userId, clear]);

  if (behaviours.length === 0) {
    return <p className={s.empty}>{t('behaviours.none')}</p>;
  }

  const apply = async (b: Behaviour) => {
    setBusy(b.id);
    setError('');
    try {
      const tx = await api.behaviours.apply(b.id, userId);
      setApplied({ tx, name: b.name });
      clearTimeout(timer.current);
      timer.current = setTimeout(() => setApplied(null), 8000);
      onChanged?.();
      // A negative one may leave them under a target they were paid for.
      if (b.points < 0) check(userId, userName);
    } catch (e) {
      setError(e instanceof APIError ? e.message : t('behaviours.failed'));
    } finally {
      setBusy(null);
    }
  };

  const undo = async () => {
    if (!applied) return;
    const { tx } = applied;
    setApplied(null);
    try {
      await api.points.undo(tx.id);
      onChanged?.();
      check(userId, userName);
    } catch (e) {
      setError(e instanceof APIError ? e.message : t('behaviours.failed'));
    }
  };

  return (
    <div>
      <div className={s.chips} role="group" aria-label={t('behaviours.forPerson', { name: userName })}>
        {behaviours.map(b => (
          <button
            key={b.id}
            type="button"
            className={s.chip}
            disabled={busy !== null}
            onClick={() => apply(b)}
            aria-label={t('behaviours.applyLabel', { name: b.name, points: signedPoints(b.points), person: userName })}
          >
            <span>{b.name}</span>
            <span aria-hidden><Points value={b.points} /></span>
          </button>
        ))}
      </div>
      {prompt}
      <div className={s.feedback} role="status">
        {applied && (
          <>
            <span>{withPoints(applied.tx.amount, points => t('behaviours.applied', { points, name: applied.name, person: userName }))}</span>
            <button type="button" className={s.undo} onClick={undo}>{t('behaviours.undo')}</button>
          </>
        )}
        {error && <span role="alert">{error}</span>}
      </div>
    </div>
  );
};
