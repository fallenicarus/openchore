// Settings → Wall photos: how the wallpaper wall rotates and times its
// pictures, and where they come from (Unsplash, a mounted photo folder).
import React, { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import clsx from 'clsx';
import { api } from '../../api';
import type { PhotoSet, WallPhotosStatus } from '../../types';
import { Icon } from '../../design';
import { FormMessage, type Msg } from './FormMessage';
import ui from './ui.module.css';

const SETS: PhotoSet[] = ['morning', 'day', 'evening', 'night'];
const INTERVALS = [2, 5, 10, 15, 30, 60];
const HOURS: Record<PhotoSet, string> = { morning: '05:00', day: '10:00', evening: '17:00', night: '21:00' };
const WORDS: Record<PhotoSet, string> = {
  morning: 'sunrise landscape, misty nature',
  day: 'bright nature landscape, mountains, ocean, city skyline',
  evening: 'sunset landscape, golden hour, dusk city',
  night: 'night sky stars, city lights at night',
};

interface Values {
  interval: string;
  pan: boolean;
  folder: boolean;
  hours: Record<PhotoSet, string>;
  words: Record<PhotoSet, string>;
}

const minutes = (hhmm: string) => Number(hhmm.slice(0, 2)) * 60 + Number(hhmm.slice(3, 5));

export const WallPhotosSection: React.FC = () => {
  const { t } = useTranslation();
  const [values, setValues] = useState<Values | null>(null);
  const [status, setStatus] = useState<WallPhotosStatus | null>(null);
  const [key, setKey] = useState('');
  const [message, setMessage] = useState<Msg>(null);
  const k = (name: string, vars?: Record<string, unknown>) => t(`admin.settingsTab.wallPhotos.${name}`, vars ?? {}) as string;

  const loadStatus = useCallback(() => api.wallPhotos.status().then(setStatus).catch(() => {}), []);

  useEffect(() => {
    const read = (name: string) => api.admin.getSetting(name).then((r) => r.value).catch(() => '');
    Promise.all([
      read('wall_photos_interval'), read('wall_photos_pan'), read('wall_folder'),
      ...SETS.map((s) => read(`wall_photos_${s}`)),
      ...SETS.map((s) => read(`wall_unsplash_${s}`)),
    ]).then((v) => {
      const hours = Object.fromEntries(SETS.map((s, i) => [s, v[3 + i] || HOURS[s]])) as Record<PhotoSet, string>;
      // Times that are not in order are not used by the wall; show what it uses.
      const ordered = SETS.every((s, i) => i === 0 || minutes(hours[s]) > minutes(hours[SETS[i - 1]]));
      setValues({
        interval: v[0] || '10', pan: v[1] !== 'false', folder: v[2] === 'true',
        hours: ordered ? hours : { ...HOURS },
        words: Object.fromEntries(SETS.map((s, i) => [s, v[7 + i]])) as Record<PhotoSet, string>,
      });
    });
    loadStatus();
  }, [loadStatus]);

  if (!values) return null;

  const put = async (name: string, value: string, ok = k('saved')) => {
    setMessage(null);
    try {
      await api.admin.setSetting(name, value);
      setMessage({ type: 'success', text: ok });
      return true;
    } catch {
      setMessage({ type: 'error', text: k('failed') });
      return false;
    }
  };
  // The server fetches in the background after a change; look again shortly.
  const lookAgain = () => { loadStatus(); setTimeout(loadStatus, 4000); };

  const intervals = INTERVALS.includes(Number(values.interval)) ? INTERVALS : [...INTERVALS, Number(values.interval)].sort((a, b) => a - b);

  const saveTimes = async () => {
    if (!SETS.every((s, i) => i === 0 || minutes(values.hours[s]) > minutes(values.hours[SETS[i - 1]]))) {
      setMessage({ type: 'error', text: k('timesOrder') });
      return;
    }
    for (const s of SETS) if (!(await put(`wall_photos_${s}`, values.hours[s]))) return;
  };
  const saveWords = async () => {
    for (const s of SETS) if (!(await put(`wall_unsplash_${s}`, values.words[s].trim()))) return;
    lookAgain();
  };
  const saveKey = async () => {
    if (await put('wall_unsplash_key', key.trim(), k('keySaved'))) { setKey(''); lookAgain(); }
  };
  const removeKey = async () => {
    if (await put('wall_unsplash_key', '', k('keyRemoved'))) lookAgain();
  };

  return (
    <section className={clsx(ui.card, ui.section)} aria-labelledby="settings-wallphotos">
      <h3 className={ui.sectionTitle} id="settings-wallphotos"><Icon name="screen" /> {k('title')}</h3>
      <p className={ui.sectionDesc}>{k('description')}</p>

      <div className={ui.field}>
        <label className={ui.label} htmlFor="wallphotos-interval">{k('interval')}</label>
        <select id="wallphotos-interval" className={ui.input} style={{ maxWidth: '12rem' }} value={values.interval}
          onChange={async (e) => { const v = e.target.value; setValues({ ...values, interval: v }); await put('wall_photos_interval', v); }}>
          {intervals.map((n) => <option key={n} value={n}>{k('minutes', { count: n })}</option>)}
        </select>
      </div>
      <div className={ui.field}>
        <label className={ui.check}>
          <input type="checkbox" checked={values.pan} onChange={async (e) => { setValues({ ...values, pan: e.target.checked }); await put('wall_photos_pan', String(e.target.checked)); }} />
          <span className={ui.checkLabel}>{k('pan')}</span>
        </label>
        <span className={ui.help}>{k('panHelp')}</span>
      </div>

      <fieldset className={ui.field} style={{ border: 0, padding: 0, margin: 0, minWidth: 0 }}>
        <legend className={ui.label}>{k('timesLegend')}</legend>
        {SETS.map((s) => (
          <div key={s} className={ui.field}>
            <label className={ui.label} htmlFor={`wallphotos-hour-${s}`}>{k(`set_${s}`)}</label>
            <input id={`wallphotos-hour-${s}`} type="time" className={ui.input} style={{ maxWidth: '10rem' }} value={values.hours[s]}
              onChange={(e) => { if (/^\d{2}:\d{2}$/.test(e.target.value)) setValues({ ...values, hours: { ...values.hours, [s]: e.target.value } }); }} />
          </div>
        ))}
        <div className={ui.actions}>
          <button type="button" className={ui.btn} onClick={saveTimes}>{k('saveTimes')}</button>
          <span className={ui.help}>{k('timesHelp')}</span>
        </div>
      </fieldset>

      <h4 className={ui.label}>{k('unsplashTitle')}</h4>
      <p className={ui.help}>{k('unsplashHelp')}</p>
      <div className={ui.field}>
        <label className={ui.label} htmlFor="wallphotos-key">{k('key')}</label>
        <input id="wallphotos-key" type="password" autoComplete="off" spellCheck={false} className={ui.input} style={{ maxWidth: '24rem' }}
          value={key} placeholder={status?.unsplash_key_set ? k('keyKept') : ''} onChange={(e) => setKey(e.target.value)} />
        <div className={ui.actions}>
          <button type="button" className={ui.btn} disabled={!key.trim()} onClick={saveKey}>{k('saveKey')}</button>
          {status?.unsplash_key_set && <button type="button" className={ui.btn} onClick={removeKey}>{k('removeKey')}</button>}
        </div>
      </div>
      {status?.unsplash_key_set && (
        <>
          {SETS.map((s) => (
            <div key={s} className={ui.field}>
              <label className={ui.label} htmlFor={`wallphotos-words-${s}`}>{k('words', { set: k(`set_${s}`) })}</label>
              <input id={`wallphotos-words-${s}`} type="text" className={ui.input} maxLength={120} value={values.words[s]} placeholder={WORDS[s]}
                onChange={(e) => setValues({ ...values, words: { ...values.words, [s]: e.target.value } })} />
            </div>
          ))}
          <div className={ui.actions}>
            <button type="button" className={ui.btn} onClick={saveWords}>{k('saveWords')}</button>
            <button type="button" className={ui.btn} onClick={lookAgain}>{k('check')}</button>
          </div>
          <p className={ui.help} role="status" data-testid="wallphotos-counts">
            {SETS.map((s) => `${k(`set_${s}`)}: ${status.unsplash[s] ?? 0}`).join(' · ')}
          </p>
          {status.unsplash_error && <p className={ui.help} role="alert">{k('lastProblem', { problem: status.unsplash_error })}</p>}
        </>
      )}

      <h4 className={ui.label}>{k('folderTitle')}</h4>
      <div className={ui.field}>
        <label className={ui.check}>
          <input type="checkbox" checked={values.folder} onChange={async (e) => { setValues({ ...values, folder: e.target.checked }); if (await put('wall_folder', String(e.target.checked))) lookAgain(); }} />
          <span className={ui.checkLabel}>{k('folder')}</span>
        </label>
        <span className={ui.help}>{k('folderHelp')}</span>
      </div>
      {values.folder && status && (
        <p className={ui.help} role="status" data-testid="wallphotos-folder">
          {status.folder_found ? k('folderFound', { count: status.folder_count }) : k('folderMissing')}
        </p>
      )}
      <FormMessage msg={message} />
    </section>
  );
};
