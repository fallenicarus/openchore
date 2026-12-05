// Settings → Calendars: the read-only feeds, and whose own screen shows them.
import React, { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import clsx from 'clsx';
import { api, APIError } from '../../api';
import type { CalendarFeed, CalendarFeedInput, User } from '../../types';
import { Icon } from '../../design';
import { FormMessage, type Msg } from './FormMessage';
import ui from './ui.module.css';

const NEW_COLOR = '#8fc3f5';

export const CalendarSection: React.FC = () => {
  const { t, i18n } = useTranslation();
  const [feeds, setFeeds] = useState<CalendarFeed[] | null>(null);
  const [users, setUsers] = useState<User[]>([]);
  const [viewers, setViewers] = useState<Record<number, boolean>>({});
  const [message, setMessage] = useState<Msg>(null);
  const [busy, setBusy] = useState(false);
  const [draft, setDraft] = useState({ label: '', url: '', color: NEW_COLOR, user_id: 0 });
  const [replacing, setReplacing] = useState<{ id: number; url: string } | null>(null);

  const load = useCallback(async () => {
    const [f, u, v] = await Promise.all([api.calendar.feeds(), api.users.list(), api.calendar.viewers()]);
    setFeeds(f);
    setUsers(u);
    setViewers(Object.fromEntries(v.map((x) => [x.user_id, x.visible])));
  }, []);

  useEffect(() => { load().catch(() => {}); }, [load]);

  /** Runs a change, then re-reads what's saved. */
  const run = async (change: () => Promise<unknown>) => {
    setBusy(true);
    setMessage(null);
    try {
      await change();
      await load();
      setMessage({ type: 'success', text: t('admin.settingsTab.calendar.saved') });
      return true;
    } catch (e) {
      setMessage({ type: 'error', text: e instanceof APIError ? e.message : t('admin.settingsTab.calendar.failed') });
      return false;
    } finally {
      setBusy(false);
    }
  };

  if (!feeds) return null;

  const k = (key: string, vars?: Record<string, unknown>) => t(`admin.settingsTab.calendar.${key}`, vars ?? {}) as string;
  const update = (id: number, data: CalendarFeedInput) => run(() => api.calendar.update(id, data));
  const status = (f: CalendarFeed) => {
    if (f.last_error) return k('error', { error: f.last_error });
    if (!f.last_ok_at) return k('waiting');
    return k('readAt', { time: new Date(f.last_ok_at).toLocaleString(i18n.language, { dateStyle: 'short', timeStyle: 'short' }) });
  };
  const owner = (value: number, onChange: (id: number) => void, label: string) => (
    <select className={ui.input} aria-label={label} value={value} onChange={(e) => onChange(Number(e.target.value))}>
      <option value={0}>{k('family')}</option>
      {users.map((u) => <option key={u.id} value={u.id}>{u.name}</option>)}
    </select>
  );

  return (
    <section className={clsx(ui.card, ui.section)} aria-labelledby="settings-calendar">
      <h3 className={ui.sectionTitle} id="settings-calendar"><Icon name="screen" /> {k('title')}</h3>
      <p className={ui.sectionDesc}>{k('description')}</p>

      {feeds.map((f) => (
        <div key={f.id} className={ui.field} role="group" aria-label={f.label}>
          <div className={ui.actions}>
            <input type="color" aria-label={`${k('colour')}: ${f.label}`} key={f.color} defaultValue={f.color} onBlur={(e) => { if (e.target.value !== f.color) update(f.id, { color: e.target.value }); }} />
            <strong>{f.label}</strong>
            {owner(f.user_id ?? 0, (id) => update(f.id, { user_id: id }), `${k('owner')}: ${f.label}`)}
            <label className={ui.check}>
              <input type="checkbox" checked={f.enabled} disabled={busy} onChange={(e) => update(f.id, { enabled: e.target.checked })} />
              <span className={ui.checkLabel}>{k('enabled')}</span>
            </label>
            <button type="button" className={ui.btn} onClick={() => setReplacing(replacing?.id === f.id ? null : { id: f.id, url: '' })}>{k('replace')}</button>
            <button type="button" className={ui.btn} disabled={busy} aria-label={k('remove', { name: f.label })}
              onClick={() => { if (window.confirm(k('confirmRemove', { name: f.label }))) run(() => api.calendar.delete(f.id)); }}>
              <Icon name="trash" />
            </button>
          </div>
          <span className={ui.help}>{status(f)}</span>
          {replacing?.id === f.id && (
            <div className={ui.actions}>
              <input type="password" autoComplete="off" className={ui.input} aria-label={k('newAddress')} value={replacing.url}
                onChange={(e) => setReplacing({ id: f.id, url: e.target.value })} />
              <button type="button" className={ui.btn} disabled={busy || !replacing.url.trim()}
                onClick={async () => { if (await update(f.id, { url: replacing.url })) setReplacing(null); }}>
                {k('saveAddress')}
              </button>
            </div>
          )}
        </div>
      ))}

      {feeds.length > 0 && (
        <div className={ui.actions}>
          <button type="button" className={ui.btn} disabled={busy} onClick={() => run(() => api.calendar.refresh())}>{k('refresh')}</button>
        </div>
      )}

      <form className={ui.field} onSubmit={async (e) => {
        e.preventDefault();
        if (await run(() => api.calendar.create(draft))) setDraft({ label: '', url: '', color: NEW_COLOR, user_id: 0 });
      }}>
        <label className={ui.label} htmlFor="calendar-name">{k('name')}</label>
        <input id="calendar-name" className={ui.input} maxLength={40} required value={draft.label} onChange={(e) => setDraft({ ...draft, label: e.target.value })} />
        <label className={ui.label} htmlFor="calendar-url">{k('address')}</label>
        <input id="calendar-url" type="password" autoComplete="off" className={ui.input} required value={draft.url} onChange={(e) => setDraft({ ...draft, url: e.target.value })} />
        <span className={ui.help}>{k('addressHelp')}</span>
        <div className={ui.actions}>
          <input type="color" aria-label={k('colour')} value={draft.color} onChange={(e) => setDraft({ ...draft, color: e.target.value })} />
          {owner(draft.user_id, (id) => setDraft({ ...draft, user_id: id }), k('owner'))}
          <button type="submit" className={clsx(ui.btn, ui.btnPrimary)} disabled={busy}>{k('add')}</button>
        </div>
      </form>

      <fieldset className={ui.field} style={{ border: 0, padding: 0, margin: 0, minWidth: 0 }}>
        <legend className={ui.label}>{k('viewers')}</legend>
        {users.map((u) => (
          <label key={u.id} className={ui.check}>
            <input type="checkbox" checked={!!viewers[u.id]} disabled={busy} onChange={(e) => run(() => api.calendar.setViewer(u.id, e.target.checked))} />
            <span className={ui.checkLabel}>{u.name}</span>
          </label>
        ))}
        <span className={ui.help}>{k('viewersHelp')}</span>
      </fieldset>

      <FormMessage msg={message} />
    </section>
  );
};
