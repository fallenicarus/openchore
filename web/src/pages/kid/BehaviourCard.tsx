// On the Today screen of someone with behaviours switched on: a collapsible
// card with what each behaviour gives or takes, a way to ask a grown-up for
// one, and what happened to the asking. Points only move when a parent approves.
import { useCallback, useEffect, useRef, useState } from 'react';
import clsx from 'clsx';
import { useTranslation } from 'react-i18next';
import { api, APIError } from '../../api';
import type { Behaviour, BehaviourRequest, User } from '../../types';
import { signedPoints } from '../../components/Behaviours/BehaviourChips';
import chips from '../../components/Behaviours/BehaviourChips.module.css';
import panel from './ParentPanel.module.css';
import s from './BehaviourCard.module.css';

const openKey = (id: number) => `openchore_behaviours_open_${id}`;
function readOpen(id: number): boolean {
  try { return localStorage.getItem(openKey(id)) === '1'; } catch { return false; }
}

interface Props {
  me: User;
  /** Bumped by the app when it comes back on screen: reload. */
  refreshKey: number;
  /** A request was decided or undone, so points may have changed. */
  onChanged: () => void;
}

export function BehaviourCard({ me, refreshKey, onChanged }: Props) {
  const { t } = useTranslation();
  const [behaviours, setBehaviours] = useState<Behaviour[]>([]);
  const [requests, setRequests] = useState<BehaviourRequest[]>([]);
  const [open, setOpen] = useState(() => readOpen(me.id));
  const [askingId, setAskingId] = useState<number | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const seen = useRef<string | null>(null);
  const changed = useRef(onChanged);
  changed.current = onChanged;

  const load = useCallback(async () => {
    try {
      const [b, r] = await Promise.all([api.behaviours.mine(), api.behaviours.myRequests()]);
      setBehaviours(b);
      setRequests(r);
      const outcome = r.filter(x => x.status !== 'pending').map(x => `${x.id}:${x.status}:${x.undone}`).join();
      if (seen.current !== null && seen.current !== outcome) changed.current();
      seen.current = outcome;
    } catch (e) {
      // Switched off since this screen loaded: show nothing.
      if (e instanceof APIError && e.status === 403) { setBehaviours([]); setRequests([]); }
    }
  }, []);

  useEffect(() => { load(); }, [load, refreshKey]);
  // A parent may decide while the tablet sits on this screen.
  useEffect(() => {
    const id = setInterval(load, 60_000);
    return () => clearInterval(id);
  }, [load]);

  // Looked up each time, so the question shows what the behaviour is worth now.
  const asking = behaviours.find(b => b.id === askingId);

  if (behaviours.length === 0 && requests.length === 0) return null;

  const toggle = () => {
    setOpen(!open);
    setAskingId(null);
    try { localStorage.setItem(openKey(me.id), open ? '0' : '1'); } catch { /* storage blocked */ }
  };

  const run = async (action: () => Promise<unknown>) => {
    setBusy(true);
    setError('');
    try {
      await action();
      setAskingId(null);
    } catch (e) {
      setError(e instanceof APIError ? e.message : t('behaviours.failed'));
    }
    await load();
    setBusy(false);
  };

  const waiting = requests.filter(r => r.status === 'pending').length;
  const status = (r: BehaviourRequest) => t(`behaviours.mine.status.${r.undone ? 'undone' : r.status}`);

  return (
    <section className={clsx(panel.card, s.card)}>
      <h2 className={s.heading}>
        <button type="button" className={s.toggle} onClick={toggle} aria-expanded={open}>
          <span>{t('behaviours.panelTitle')}</span>
          {waiting > 0 && <span className={s.waiting}>{t('behaviours.mine.waiting', { count: waiting })}</span>}
          <span className={clsx(s.chevron, open && s.chevronOpen)} aria-hidden>▾</span>
        </button>
      </h2>
      {open && (
        <div className={s.body}>
          <div className={chips.chips} role="group" aria-label={t('behaviours.mine.listLabel')}>
            {behaviours.map(b => (
              <button
                key={b.id}
                type="button"
                className={clsx(chips.chip, b.points > 0 ? chips.good : chips.bad)}
                aria-pressed={asking?.id === b.id}
                disabled={busy}
                onClick={() => { setAskingId(b.id); setError(''); }}
              >
                <span>{b.name}</span>
                <span className={chips.pts}>{signedPoints(b.points)}</span>
              </button>
            ))}
          </div>
          {asking && (
            <div className={s.confirm}>
              <p>{t('behaviours.mine.confirm', { name: asking.name, points: signedPoints(asking.points) })}</p>
              <button type="button" className={clsx(s.button, s.primary)} disabled={busy} onClick={() => run(() => api.behaviours.ask(asking.id, asking.points))}>
                {t('behaviours.mine.ask')}
              </button>
              <button type="button" className={s.button} onClick={() => setAskingId(null)}>{t('behaviours.cancel')}</button>
            </div>
          )}
          {error && <p className={s.error} role="alert">{error}</p>}
          {requests.length > 0 && (
            <>
              <h3 className={s.subtitle}>{t('behaviours.mine.title')}</h3>
              <ul className={s.requests}>
                {requests.map(r => (
                  <li key={r.id} className={s.request}>
                    <div className={s.what}>
                      <span>{r.name} <strong>{signedPoints(r.points)}</strong></span>
                      <span className={s.status}>{status(r)}</span>
                      {r.parent_note && <span className={s.note}>{t('behaviours.mine.note', { note: r.parent_note })}</span>}
                    </div>
                    {r.status === 'pending' && (
                      <button
                        type="button"
                        className={s.button}
                        disabled={busy}
                        onClick={() => run(() => api.behaviours.cancelRequest(r.id))}
                        aria-label={t('behaviours.mine.cancelLabel', { name: r.name })}
                      >
                        {t('behaviours.cancel')}
                      </button>
                    )}
                  </li>
                ))}
              </ul>
            </>
          )}
        </div>
      )}
    </section>
  );
}
