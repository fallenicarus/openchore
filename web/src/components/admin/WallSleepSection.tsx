// Settings → Wall sleep: when the wall display dims and goes black overnight.
import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import clsx from 'clsx';
import { api } from '../../api';
import { Icon } from '../../design';
import { FormMessage, type Msg } from './FormMessage';
import ui from './ui.module.css';

const KEYS = [
  'wall_sleep', 'wall_sleep_start', 'wall_sleep_wake', 'wall_sleep_weekend_start', 'wall_sleep_weekend_wake',
  'wall_sleep_dim', 'wall_sleep_dim_start',
] as const;
type Key = (typeof KEYS)[number];
type Values = Record<Key, string>;

const DEFAULTS: Values = {
  wall_sleep: 'false', wall_sleep_start: '22:00', wall_sleep_wake: '06:00',
  wall_sleep_weekend_start: '23:00', wall_sleep_weekend_wake: '07:30',
  wall_sleep_dim: 'true', wall_sleep_dim_start: '20:00',
};

export const WallSleepSection: React.FC = () => {
  const { t } = useTranslation();
  const [values, setValues] = useState<Values | null>(null);
  const [message, setMessage] = useState<Msg>(null);
  const k = (key: string) => t(`admin.settingsTab.wallSleep.${key}`) as string;

  useEffect(() => {
    // Without the saved values, showing defaults would misreport them.
    Promise.all(KEYS.map((key) => api.admin.getSetting(key).then((r) => r.value).catch(() => '')))
      .then((vals) => setValues(Object.fromEntries(KEYS.map((key, i) => [key, vals[i] || DEFAULTS[key]])) as Values))
      .catch(() => {});
  }, []);

  if (!values) return null;

  const save = async (key: Key, value: string) => {
    const prev = values;
    setValues({ ...values, [key]: value });
    setMessage(null);
    try {
      await api.admin.setSetting(key, value);
      setMessage({ type: 'success', text: k('saved') });
    } catch {
      setValues(prev);
      setMessage({ type: 'error', text: k('failed') });
    }
  };
  const flag = (key: Key, label: string) => (
    <div className={ui.field}>
      <label className={ui.check}>
        <input type="checkbox" checked={values[key] === 'true'} onChange={(e) => save(key, e.target.checked ? 'true' : 'false')} />
        <span className={ui.checkLabel}>{label}</span>
      </label>
    </div>
  );
  const timeField = (key: Key, label: string) => (
    <div className={ui.field}>
      <label className={ui.label} htmlFor={`wallsleep-${key}`}>{label}</label>
      <input id={`wallsleep-${key}`} type="time" className={ui.input} style={{ maxWidth: '10rem' }} defaultValue={values[key]}
        onChange={(e) => { if (/^\d{2}:\d{2}$/.test(e.target.value)) save(key, e.target.value); }} />
    </div>
  );

  return (
    <section className={clsx(ui.card, ui.section)} aria-labelledby="settings-wallsleep">
      <h3 className={ui.sectionTitle} id="settings-wallsleep"><Icon name="screen" /> {k('title')}</h3>
      <p className={ui.sectionDesc}>{k('description')}</p>

      {flag('wall_sleep', k('enabled'))}
      {values.wall_sleep === 'true' && (
        <>
          <fieldset className={ui.field} style={{ border: 0, padding: 0, margin: 0, minWidth: 0 }}>
            <legend className={ui.label}>{k('weekdays')}</legend>
            {timeField('wall_sleep_start', k('start'))}
            {timeField('wall_sleep_wake', k('wake'))}
          </fieldset>
          <fieldset className={ui.field} style={{ border: 0, padding: 0, margin: 0, minWidth: 0 }}>
            <legend className={ui.label}>{k('weekends')}</legend>
            {timeField('wall_sleep_weekend_start', k('start'))}
            {timeField('wall_sleep_weekend_wake', k('wake'))}
          </fieldset>
          {flag('wall_sleep_dim', k('dim'))}
          {values.wall_sleep_dim === 'true' && timeField('wall_sleep_dim_start', k('dimStart'))}
          <p className={ui.help}>{k('note')}</p>
        </>
      )}
      <FormMessage msg={message} />
    </section>
  );
};
