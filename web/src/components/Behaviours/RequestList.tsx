// Behaviours people have asked for, waiting for a grown-up: approve or
// decline, with an optional note the person will see.
import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { X } from 'lucide-react';
import { api } from '../../api';
import { Icon } from '../../design';
import type { BehaviourRequest, User } from '../../types';
import { PersonName } from '../admin/pickers';
import ui from '../admin/ui.module.css';
import list from '../admin/ApprovalList.module.css';
import { Points, withPoints } from './Points';
import { useBonusPrompt } from './BonusPrompt';
import s from './RequestList.module.css';

interface Props {
  requests: BehaviourRequest[];
  users: User[];
  /** Called after a decision so the parent can reload. */
  onChanged: () => void;
}

export const RequestList: React.FC<Props> = ({ requests, users, onChanged }) => {
  const { t } = useTranslation();
  const [busy, setBusy] = useState<number | null>(null);
  const [notes, setNotes] = useState<Record<number, string | undefined>>({});
  const [error, setError] = useState('');
  const { check, prompt } = useBonusPrompt(onChanged);

  const decide = async (id: number, decision: 'approve' | 'decline') => {
    setBusy(id);
    setError('');
    try {
      await api.behaviours.decide(id, decision, notes[id]?.trim());
      // Approving a negative one can leave them under a target they were paid for.
      const r = requests.find(x => x.id === id);
      if (decision === 'approve' && r && r.points < 0) {
        await check(r.user_id, users.find(u => u.id === r.user_id)?.name);
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
    setBusy(null);
    onChanged();
  };

  return (
    <div className={list.list}>
      {prompt}
      {error && <p className={ui.msgError} role="alert">{error}</p>}
      {requests.map(r => {
        const who = users.find(u => u.id === r.user_id);
        const name = who?.name ?? '';
        const note = notes[r.id];
        return (
          <article key={r.id} className={list.card} aria-label={t('behaviours.requests.cardLabel', { title: r.name, name })}>
            <PersonName user={who} name={name} />
            <div className={s.what}>
              <h3 className={list.title}>{r.name}</h3>
              <Points value={r.points} />
            </div>
            {r.current_points == null ? (
              <p className={s.changed}>{t('behaviours.requests.removed')}</p>
            ) : r.current_points !== r.points && (
              <p className={s.changed}>{withPoints(r.current_points, points => t('behaviours.requests.nowWorth', { points }))}</p>
            )}
            {note === undefined ? (
              <button type="button" className={s.addNote} onClick={() => setNotes(n => ({ ...n, [r.id]: '' }))}>
                {t('behaviours.requests.addNote')}
              </button>
            ) : (
              <label className={ui.field}>
                <span className={ui.label}>{t('behaviours.requests.noteLabel', { name })}</span>
                <input
                  className={ui.input}
                  value={note}
                  maxLength={200}
                  autoFocus
                  onChange={e => setNotes(n => ({ ...n, [r.id]: e.target.value }))}
                />
              </label>
            )}
            <div className={list.actions}>
              <button type="button" className={ui.btnPrimary} onClick={() => decide(r.id, 'approve')} disabled={busy === r.id}>
                <Icon name="check" /> {t('behaviours.requests.approve')}
              </button>
              <button type="button" className={ui.btnGhost} onClick={() => decide(r.id, 'decline')} disabled={busy === r.id}>
                <X aria-hidden /> {t('behaviours.requests.decline')}
              </button>
            </div>
          </article>
        );
      })}
    </div>
  );
};
