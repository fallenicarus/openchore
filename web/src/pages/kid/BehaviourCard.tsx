// On the Today screen of someone with behaviours switched on: a collapsible
// card with what each behaviour gives or takes, a way to ask a grown-up for
// one, and what happened to the asking. Points only move when a parent approves.
import { useCallback, useEffect, useRef, useState } from 'react';
import clsx from 'clsx';
import { useTranslation } from 'react-i18next';
import { api, APIError } from '../../api';
import type { Behaviour, BehaviourRequest, BehaviourToday, User } from '../../types';
import { Points, PointsTally, withPoints } from '../../components/Behaviours/Points';
import { signedPoints } from '../../components/Behaviours/signedPoints';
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
  const [today, setToday] = useState<BehaviourToday | null>(null);
  const [open, setOpen] = useState(() => readOpen(me.id));
  // The "could earn" / "could lose" lists start folded.
  const [listOpen, setListOpen] = useState<Record<string, boolean>>({});
  const [askingId, setAskingId] = useState<number | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const seen = useRef<string | null>(null);
  const changed = useRef(onChanged);
  changed.current = onChanged;

  const load = useCallback(async () => {
    try {
      const [b, r, d] = await Promise.all([api.behaviours.mine(), api.behaviours.myRequests(), api.behaviours.today()]);
      setBehaviours(b);
      setRequests(r);
      // The server's day: it starts over at midnight on the family's clock.
      setToday(d);
      const outcome = r.filter(x => x.status !== 'pending').map(x => `${x.id}:${x.status}:${x.undone}`).join();
      if (seen.current !== null && seen.current !== outcome) changed.current();
      seen.current = outcome;
    } catch (e) {
      // Switched off since this screen loaded: show nothing.
      if (e instanceof APIError && e.status === 403) { setBehaviours([]); setRequests([]); setToday(null); }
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
          <span className={s.titleBlock}>
            <span>{t('behaviours.panelTitle')}</span>
            {today && today.target > 0 && (
              <span className={s.sub}>
                {today.bonus > 0
                  ? t('behaviours.today.collapsedTarget', { counted: today.counted, target: today.target, bonus: signedPoints(today.bonus) })
                  : t('behaviours.today.collapsedTargetNoBonus', { counted: today.counted, target: today.target })}
              </span>
            )}
          </span>
          {waiting > 0 && <span className={s.waiting}>{t('behaviours.mine.waiting', { count: waiting })}</span>}
          {today && (
            <span className={s.tallies}>
              <PointsTally kind="good" value={today.positive} />
              <PointsTally kind="bad" value={today.negative} />
            </span>
          )}
          <span className={clsx(s.chevron, open && s.chevronOpen)} aria-hidden>▾</span>
        </button>
      </h2>
      {open && (
        <div className={s.body}>
          {today && <TodayTarget today={today} />}
          {today && today.log.length > 0 && (
            <section>
              <h3 className={s.subtitle}>{t('behaviours.today.given')}</h3>
              <ul className={clsx(chips.chips, s.log)} aria-label={t('behaviours.today.given')}>
                {today.log.map(l => (
                  <li key={l.name} className={clsx(s.logChip, l.points > 0 ? s.logGood : s.logBad)}>
                    {t('behaviours.today.chip', { name: l.name, count: l.count, points: signedPoints(l.points) })}
                  </li>
                ))}
              </ul>
            </section>
          )}
          {[
            { key: 'couldEarn', list: behaviours.filter(b => b.points > 0) },
            { key: 'couldLose', list: behaviours.filter(b => b.points < 0) },
          ].filter(g => g.list.length > 0).map(g => (
            <section key={g.key} aria-label={t(`behaviours.today.${g.key}`)}>
              <h3 className={s.subtitle}>
                <button
                  type="button"
                  className={s.listToggle}
                  aria-expanded={!!listOpen[g.key]}
                  onClick={() => {
                    setListOpen(o => ({ ...o, [g.key]: !o[g.key] }));
                    if (listOpen[g.key] && g.list.some(b => b.id === askingId)) setAskingId(null);
                  }}
                >
                  <span>{t(`behaviours.today.${g.key}`)}</span>
                  <span className={s.listCount}>{g.list.length}</span>
                  <span className={clsx(s.chevron, listOpen[g.key] && s.chevronOpen)} aria-hidden>▾</span>
                </button>
              </h3>
              {listOpen[g.key] && (
                <ul className={s.rows}>
                  {g.list.map(b => (
                    <li key={b.id} className={s.row}>
                      <span className={s.rowName}>{b.name}</span>
                      <Points value={b.points} />
                      {b.parent_only ? (
                        <span className={s.grownUp}>{t('behaviours.grownUpOnly')}</span>
                      ) : (
                        <button
                          type="button"
                          className={clsx(s.button, s.primary)}
                          aria-pressed={asking?.id === b.id}
                          disabled={busy}
                          onClick={() => { setAskingId(b.id); setError(''); }}
                          aria-label={t('behaviours.today.askFor', { name: b.name })}
                        >
                          {t('behaviours.mine.ask')}
                        </button>
                      )}
                    </li>
                  ))}
                </ul>
              )}
            </section>
          ))}
          {asking && (
            <div className={s.confirm}>
              <p>{withPoints(asking.points, points => t('behaviours.mine.confirm', { name: asking.name, points }))}</p>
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
                      <span>{r.name} <Points value={r.points} /></span>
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

/** Today's target: the bar, how far to go, and what reaching it pays. */
function TodayTarget({ today }: { today: BehaviourToday }) {
  const { t } = useTranslation();
  if (today.target <= 0) return null;
  const toGo = Math.max(0, today.target - today.counted);
  const pct = Math.max(0, Math.min(100, Math.round((today.counted / today.target) * 100)));
  return (
    <section className={s.target}>
      <div className={s.targetTop}>
        <span className={s.targetName}>{t('behaviours.today.target', { target: today.target })}</span>
        <span className={s.targetLeft}>{toGo === 0 ? t('behaviours.today.reached') : t('behaviours.today.toGo', { count: toGo })}</span>
      </div>
      <div className={s.bar} role="progressbar" aria-valuemin={0} aria-valuemax={today.target} aria-valuenow={Math.min(Math.max(today.counted, 0), today.target)} aria-label={t('behaviours.today.target', { target: today.target })}>
        <div className={s.barFill} style={{ width: `${pct}%` }} />
      </div>
      {today.bonus > 0 && (
        <p className={s.targetNote}>
          {today.bonus_paid
            ? t('behaviours.today.bonusPaid', { bonus: signedPoints(today.bonus) })
            : t('behaviours.today.bonusLine', { bonus: signedPoints(today.bonus) })}
          {today.include_chores && ` ${t('behaviours.today.choresCount')}`}
        </p>
      )}
    </section>
  );
}
