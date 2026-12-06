// Settings → Wall people: who is listed in the wall's chore list, and whose
// own screen shows the word of the day and the joke or riddle.
import React, { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import clsx from 'clsx';
import { api, APIError } from '../../api';
import type { User, WallPrefs } from '../../types';
import { Icon } from '../../design';
import { FormMessage, type Msg } from './FormMessage';
import ui from './ui.module.css';

export const WallPeopleSection: React.FC = () => {
  const { t } = useTranslation();
  const k = (key: string) => t(`admin.settingsTab.wallPeople.${key}`);
  const [users, setUsers] = useState<User[]>([]);
  const [prefs, setPrefs] = useState<Record<number, WallPrefs>>({});
  const [message, setMessage] = useState<Msg>(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    const [u, p] = await Promise.all([api.users.list(), api.wallPrefs.list()]);
    setUsers(u.filter((x) => !x.paused));
    setPrefs(Object.fromEntries(p.map((x) => [x.user_id, x])));
  }, []);

  useEffect(() => { load().catch(() => {}); }, [load]);

  const change = async (id: number, c: Partial<Pick<WallPrefs, 'show_on_wall' | 'show_extras'>>) => {
    setBusy(true);
    setMessage(null);
    try {
      await api.wallPrefs.set(id, c);
      await load();
      setMessage({ type: 'success', text: k('saved') });
    } catch (e) {
      setMessage({ type: 'error', text: e instanceof APIError ? e.message : k('failed') });
    } finally {
      setBusy(false);
    }
  };

  if (users.length === 0) return null;

  return (
    <section className={clsx(ui.card, ui.section)} aria-labelledby="settings-wall-people">
      <h3 className={ui.sectionTitle} id="settings-wall-people"><Icon name="screen" /> {k('title')}</h3>
      <p className={ui.sectionDesc}>{k('description')}</p>
      <fieldset className={ui.field} style={{ border: 0, padding: 0, margin: 0, minWidth: 0 }}>
        <legend className={ui.label}>{k('onWall')}</legend>
        {users.map((u) => (
          <label key={u.id} className={ui.check}>
            <input type="checkbox" checked={prefs[u.id]?.show_on_wall ?? true} disabled={busy} onChange={(e) => change(u.id, { show_on_wall: e.target.checked })} />
            <span className={ui.checkLabel}>{u.name}</span>
          </label>
        ))}
        <span className={ui.help}>{k('onWallHelp')}</span>
      </fieldset>
      <fieldset className={ui.field} style={{ border: 0, padding: 0, margin: 0, minWidth: 0 }}>
        <legend className={ui.label}>{k('extras')}</legend>
        {users.map((u) => (
          <label key={u.id} className={ui.check}>
            <input type="checkbox" checked={prefs[u.id]?.show_extras ?? false} disabled={busy} onChange={(e) => change(u.id, { show_extras: e.target.checked })} />
            <span className={ui.checkLabel}>{u.name}</span>
          </label>
        ))}
        <span className={ui.help}>{k('extrasHelp')}</span>
      </fieldset>
      <FormMessage msg={message} />
    </section>
  );
};
