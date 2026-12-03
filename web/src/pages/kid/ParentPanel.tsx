// On a signed-in parent's own Today screen: chores waiting for them, and
// (unless turned off in Settings) the family's behaviours, one tap each.
// Everything here is also in Manage; this just saves the trip.
import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router-dom';
import { api } from '../../api';
import type { Behaviour, BehaviourRequest, PendingCompletion, User } from '../../types';
import { Avatar, isPersonColor } from '../../design';
import { ApprovalList } from '../../components/admin/ApprovalList';
import { BehaviourChips } from '../../components/Behaviours/BehaviourChips';
import { RequestList } from '../../components/Behaviours/RequestList';
import s from './ParentPanel.module.css';

const SHOWN = 3;

interface Props {
  me: User;
  showBehaviours: boolean;
  /** Bumped by the app when it comes back on screen: reload. */
  refreshKey: number;
  /** After an approval or a behaviour changed points (the parent's own included). */
  onChanged: () => void;
}

export function ParentPanel({ me, showBehaviours, refreshKey, onChanged }: Props) {
  const { t } = useTranslation();
  const [pending, setPending] = useState<PendingCompletion[] | null>(null);
  const [requests, setRequests] = useState<BehaviourRequest[]>([]);
  const [people, setPeople] = useState<User[]>([]);
  const [behaviours, setBehaviours] = useState<Behaviour[]>([]);
  const [expanded, setExpanded] = useState(false);
  const [forId, setForId] = useState<number | null>(null);

  const loadPending = useCallback(() => {
    api.chores.listPending().then(setPending).catch(() => setPending(prev => prev ?? []));
    api.behaviours.pendingRequests().then(setRequests).catch(() => {});
  }, []);

  useEffect(() => {
    loadPending();
    api.users.list().then(setPeople).catch(() => {});
    if (showBehaviours) api.behaviours.list().then(setBehaviours).catch(() => {});
  }, [loadPending, showBehaviours, refreshKey]);

  // Kids finish chores while the tablet sits on this screen.
  useEffect(() => {
    const id = setInterval(loadPending, 60_000);
    return () => clearInterval(id);
  }, [loadPending]);

  // Behaviours are mostly for the kids: pick the first one who isn't me.
  const others = people.filter(p => !p.paused);
  const target = others.find(p => p.id === forId) ?? others.find(p => p.id !== me.id) ?? others[0];

  const waiting = pending ?? [];
  const shown = expanded ? waiting : waiting.slice(0, SHOWN);
  const behavioursOn = showBehaviours && behaviours.length > 0 && !!target;
  if (waiting.length === 0 && requests.length === 0 && !behavioursOn) return null;

  return (
    <div className={s.panel}>
      {waiting.length > 0 && (
        <section className={s.card} aria-labelledby="parent-approvals">
          <div className={s.head}>
            <h2 className={s.title} id="parent-approvals">
              {t('kid.parent.approvalsTitle')} <span className={s.count}>{waiting.length}</span>
            </h2>
            <Link className={s.link} to="/admin/dashboard?tab=approvals">{t('kid.parent.manage')}</Link>
          </div>
          <ApprovalList pending={shown} users={people} onChanged={() => { loadPending(); onChanged(); }} />
          {waiting.length > SHOWN && (
            <button type="button" className={s.more} onClick={() => setExpanded(e => !e)} aria-expanded={expanded}>
              {expanded ? t('kid.parent.showFewer') : t('kid.parent.showAll', { count: waiting.length })}
            </button>
          )}
        </section>
      )}

      {requests.length > 0 && (
        <section className={s.card} aria-labelledby="parent-requests">
          <div className={s.head}>
            <h2 className={s.title} id="parent-requests">
              {t('behaviours.requests.title')} <span className={s.count}>{requests.length}</span>
            </h2>
            <Link className={s.link} to="/admin/dashboard?tab=approvals">{t('kid.parent.manage')}</Link>
          </div>
          <RequestList requests={requests} users={people} onChanged={() => { loadPending(); onChanged(); }} />
        </section>
      )}

      {behavioursOn && (
        <section className={s.card} aria-labelledby="parent-behaviours">
          <h2 className={s.title} id="parent-behaviours">{t('behaviours.panelTitle')}</h2>
          <div className={s.people} role="group" aria-label={t('behaviours.panelPerson')}>
            {others.map(p => (
              <button
                key={p.id}
                type="button"
                className={s.person}
                aria-pressed={p.id === target.id}
                onClick={() => setForId(p.id)}
              >
                <Avatar name={p.name} color={isPersonColor(p.color) ? p.color : null} src={p.avatar_url || null} size="sm" />
                <span>{p.name.split(' ')[0]}</span>
              </button>
            ))}
          </div>
          <BehaviourChips behaviours={behaviours} userId={target.id} userName={target.name} onChanged={onChanged} />
        </section>
      )}
    </div>
  );
}
