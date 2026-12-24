// Settings → Holidays: days on which weekdays use Saturday's or Sunday's chores.
import React, { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import clsx from 'clsx';
import { api, APIError } from '../../api';
import type { Chore, ChoreSchedule, Holiday, HolidayInput, User } from '../../types';
import { Icon } from '../../design';
import { localDateStr, toggleInArray } from '../../utils';
import { FormMessage, type Msg } from './FormMessage';
import { weekendOnlyChores } from './HolidaysSection.data';
import ui from './ui.module.css';

type Draft = HolidayInput & { id: number };

const plain: React.CSSProperties = { border: 0, padding: 0, margin: 0, minWidth: 0 };

const emptyDraft = (today: string): Draft => ({
  id: 0, name: '', start_date: today, end_date: today, use_day: 'saturday', no_penalties: true, everyone: true, user_ids: [], skip_chore_ids: [],
});

export const HolidaysSection: React.FC = () => {
  const { t, i18n } = useTranslation();
  const k = (key: string, vars: Record<string, unknown> = {}) => t(`admin.settingsTab.holidays.${key}`, vars) as string;
  const today = localDateStr(new Date());
  const [holidays, setHolidays] = useState<Holiday[] | null>(null);
  const [users, setUsers] = useState<User[]>([]);
  const [chores, setChores] = useState<Chore[]>([]);
  const [schedules, setSchedules] = useState<ChoreSchedule[]>([]);
  const [draft, setDraft] = useState<Draft>(() => emptyDraft(today));
  const [message, setMessage] = useState<Msg>(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    const [h, u, c, s] = await Promise.all([api.holidays.list(), api.users.list(), api.chores.list(), api.chores.listAllSchedules()]);
    setHolidays(h);
    setUsers(u);
    setChores(c);
    setSchedules(s);
  }, []);

  useEffect(() => { load().catch(() => {}); }, [load]);

  if (!holidays) return null;

  const run = async (change: () => Promise<unknown>, done: string) => {
    setBusy(true);
    setMessage(null);
    try {
      await change();
      setDraft(emptyDraft(today));
      setMessage({ type: 'success', text: k(done) });
      await load().catch(() => {});
    } catch (e) {
      setMessage({ type: 'error', text: e instanceof APIError ? e.message : k('failed') });
    } finally {
      setBusy(false);
    }
  };

  const save = () => {
    const { id, ...input } = draft;
    // Only what the list still offers: another day or person may have changed it.
    input.skip_chore_ids = input.skip_chore_ids.filter((x) => repeating.some((c) => c.id === x));
    if (!input.everyone && input.user_ids.length === 0) {
      setMessage({ type: 'error', text: k('nobody') });
      return;
    }
    void run(() => (id ? api.holidays.update(id, input) : api.holidays.create(input)), 'saved');
  };

  const day = (d: string) => new Date(`${d}T00:00:00`).toLocaleDateString(i18n.language, { weekday: 'short', day: 'numeric', month: 'short' });
  const running = (h: Pick<Holiday, 'start_date'>) => h.start_date <= today;
  const repeating = weekendOnlyChores(chores, schedules, draft, today);
  const begun = draft.id !== 0 && draft.start_date < today;

  return (
    <section className={clsx(ui.card, ui.section)} aria-labelledby="settings-holidays">
      <h3 className={ui.sectionTitle} id="settings-holidays"><Icon name="cal" /> {k('title')}</h3>
      <p className={ui.sectionDesc}>{k('description')}</p>

      {holidays.map((h) => (
        <div key={h.id} className={ui.field} role="group" aria-label={h.name}>
          <div className={ui.actions}>
            <strong>{h.name}</strong>
            {running(h) && <span className={ui.badge}>{k('on')}</span>}
            <button type="button" className={ui.btn} disabled={busy} aria-label={k('editNamed', { name: h.name })}
              onClick={() => { setMessage(null); setDraft({ ...h }); }}>
              {k('edit')}
            </button>
            <button type="button" className={ui.btn} disabled={busy} aria-label={k(running(h) ? 'endNamed' : 'deleteNamed', { name: h.name })}
              onClick={() => {
                if (window.confirm(k(running(h) ? 'confirmEnd' : 'confirmDelete', { name: h.name }))) void run(() => api.holidays.end(h.id), running(h) ? 'ended' : 'deleted');
              }}>
              {k(running(h) ? 'end' : 'delete')}
            </button>
          </div>
          <span className={ui.help}>
            {[
              h.start_date === h.end_date ? day(h.start_date) : `${day(h.start_date)} – ${day(h.end_date)}`,
              h.everyone ? k('everyone') : users.filter((u) => h.user_ids.includes(u.id)).map((u) => u.name).join(', '),
              k(h.use_day),
              k(h.no_penalties ? 'penaltiesOff' : 'penaltiesOn'),
            ].join(' · ')}
          </span>
        </div>
      ))}

      <form className={ui.section} aria-label={k(draft.id ? 'formEdit' : 'formNew')} onSubmit={(e) => { e.preventDefault(); save(); }}>
        <h4 className={ui.eyebrow}>{k(draft.id ? 'formEdit' : 'formNew')}</h4>
        <label className={ui.field}>
          <span className={ui.label}>{k('name')}</span>
          <input className={ui.input} maxLength={60} required placeholder={k('namePlaceholder')} value={draft.name} onChange={(e) => setDraft({ ...draft, name: e.target.value })} />
        </label>
        <label className={ui.field}>
          <span className={ui.label}>{k('first')}</span>
          <input type="date" className={ui.input} required min={begun ? undefined : today} disabled={begun} value={draft.start_date}
            onChange={(e) => {
              const start = e.target.value;
              setDraft({ ...draft, start_date: start, end_date: draft.end_date < start ? start : draft.end_date });
            }} />
        </label>
        <label className={ui.field}>
          <span className={ui.label}>{k('last')}</span>
          <input type="date" className={ui.input} required min={draft.start_date > today ? draft.start_date : today} value={draft.end_date}
            onChange={(e) => setDraft({ ...draft, end_date: e.target.value })} />
        </label>
        {begun && <span className={ui.help}>{k('begunHelp')}</span>}
        <label className={ui.field}>
          <span className={ui.label}>{k('useDay')}</span>
          <select className={ui.input} value={draft.use_day} onChange={(e) => setDraft({ ...draft, use_day: e.target.value as Holiday['use_day'] })}>
            <option value="saturday">{k('saturday')}</option>
            <option value="sunday">{k('sunday')}</option>
          </select>
        </label>
        <fieldset className={ui.field} style={plain}>
          <legend className={ui.label}>{k('who')}</legend>
          <label className={ui.check}>
            <input type="checkbox" checked={draft.everyone} onChange={(e) => setDraft({ ...draft, everyone: e.target.checked })} />
            <span className={ui.checkLabel}>{k('everyone')}</span>
          </label>
          {!draft.everyone && users.map((u) => (
            <label key={u.id} className={ui.check}>
              <input type="checkbox" checked={draft.user_ids.includes(u.id)} onChange={() => setDraft({ ...draft, user_ids: toggleInArray(draft.user_ids, u.id) })} />
              <span className={ui.checkLabel}>{u.name}</span>
            </label>
          ))}
        </fieldset>
        <label className={ui.check}>
          <input type="checkbox" checked={draft.no_penalties} onChange={(e) => setDraft({ ...draft, no_penalties: e.target.checked })} />
          <span className={ui.checkLabel}>{k('noPenalties')}</span>
        </label>
        <span className={ui.help}>{k('noPenaltiesHelp')}</span>
        {repeating.length > 0 && (
          <fieldset className={ui.field} style={plain}>
            <legend className={ui.label}>{k('repeat')}</legend>
            {repeating.map((c) => (
              <label key={c.id} className={ui.check}>
                <input type="checkbox" checked={!draft.skip_chore_ids.includes(c.id)} onChange={() => setDraft({ ...draft, skip_chore_ids: toggleInArray(draft.skip_chore_ids, c.id) })} />
                <span className={ui.checkLabel}>{c.title}{c.points_value > 0 && ` (${t('design.points.label', { count: c.points_value })})`}</span>
              </label>
            ))}
            <span className={ui.help}>{k('repeatHelp')}</span>
          </fieldset>
        )}
        <div className={ui.actions}>
          <button type="submit" className={clsx(ui.btn, ui.btnPrimary)} disabled={busy}>{k(draft.id ? 'save' : 'add')}</button>
          {draft.id !== 0 && <button type="button" className={ui.btn} disabled={busy} onClick={() => setDraft(emptyDraft(today))}>{k('cancel')}</button>}
        </div>
      </form>
      <FormMessage msg={message} />
    </section>
  );
};
