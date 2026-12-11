// Settings → Wall AI: the daily note, coach notes, word of the day, and the
// joke or riddle, and when answers may be shown.
import React, { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import clsx from 'clsx';
import { api, APIError } from '../../api';
import type { WallAIStatus } from '../../types';
import { Icon } from '../../design';
import { FormMessage, type Msg } from './FormMessage';
import ui from './ui.module.css';

const KEYS = ['wallai_summary', 'wallai_coach', 'wallai_word', 'wallai_titles', 'wallai_time', 'wallai_fun', 'wallai_reveal', 'wallai_reveal_time', 'wallai_summary_rewrites_per_day', 'wallai_new_per_day'] as const;
type Key = (typeof KEYS)[number];
type Values = Record<Key, string>;

const DEFAULTS: Values = {
  wallai_summary: 'true', wallai_coach: 'true', wallai_word: 'true', wallai_titles: 'false',
  wallai_time: '06:30', wallai_fun: 'alternate', wallai_reveal: 'anytime', wallai_reveal_time: '16:00',
  wallai_summary_rewrites_per_day: '3', wallai_new_per_day: '5',
};
/** The most either daily limit can be set to (the server agrees). */
const MAX_PER_DAY = 50;
/** The most auto-write times a day (the server agrees). */
const MAX_TIMES = 6;

export const WallAISection: React.FC = () => {
  const { t, i18n } = useTranslation();
  const [values, setValues] = useState<Values | null>(null);
  const [status, setStatus] = useState<WallAIStatus | null>(null);
  const [message, setMessage] = useState<Msg>(null);
  const [writing, setWriting] = useState(false);
  const [lastTimes, setLastTimes] = useState('');

  const k = (key: string, vars?: Record<string, unknown>) => t(`admin.settingsTab.wallAI.${key}`, vars ?? {}) as string;

  const loadStatus = useCallback(() => api.wallAI.status().then(setStatus).catch(() => {}), []);

  useEffect(() => {
    // Without the saved values, showing defaults would misreport them.
    Promise.all(KEYS.map((key) => api.admin.getSetting(key).then((r) => r.value).catch(() => '')))
      .then((vals) => setValues(Object.fromEntries(KEYS.map((key, i) => [key, vals[i] || DEFAULTS[key]])) as Values))
      .catch(() => {});
    loadStatus();
  }, [loadStatus]);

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
  const flag = (key: Key, label: string, help?: string) => (
    <div className={ui.field}>
      <label className={ui.check}>
        <input type="checkbox" checked={values[key] === 'true'} onChange={(e) => save(key, e.target.checked ? 'true' : 'false')} />
        <span className={ui.checkLabel}>{label}</span>
      </label>
      {help && <span className={ui.help}>{help}</span>}
    </div>
  );
  const choice = (key: Key, legend: string, options: string[], prefix: string) => (
    <fieldset className={ui.field} style={{ border: 0, padding: 0, margin: 0, minWidth: 0 }}>
      <legend className={ui.label}>{legend}</legend>
      {options.map((o) => (
        <label key={o} className={ui.check}>
          <input type="radio" name={`wallai-${key}`} checked={values[key] === o} onChange={() => save(key, o)} />
          <span className={ui.checkLabel}>{k(`${prefix}_${o}`)}</span>
        </label>
      ))}
    </fieldset>
  );
  const timeField = (key: Key, label: string) => (
    <div className={ui.field}>
      <label className={ui.label} htmlFor={`wallai-${key}`}>{label}</label>
      <input id={`wallai-${key}`} type="time" className={ui.input} style={{ maxWidth: '10rem' }} defaultValue={values[key]}
        onChange={(e) => { if (/^\d{2}:\d{2}$/.test(e.target.value)) save(key, e.target.value); }} />
    </div>
  );

  // Auto-write times: "off", or up to MAX_TIMES times like "06:30,12:00".
  const autoOn = values.wallai_time !== 'off';
  const times = autoOn ? values.wallai_time.split(',').map((x) => x.trim()).filter(Boolean) : [];
  const saveTimes = (list: string[]) => {
    const clean = Array.from(new Set(list.filter((x) => /^\d{2}:\d{2}$/.test(x)))).sort();
    if (clean.length) save('wallai_time', clean.join(','));
  };
  const addTime = () => {
    const last = times[times.length - 1] ?? '06:30';
    const h = Math.min(23, Number(last.slice(0, 2)) + 3);
    saveTimes([...times, `${String(h).padStart(2, '0')}:00`]);
  };
  const timesField = (
    <div className={ui.field}>
      <label className={ui.check}>
        <input type="checkbox" checked={autoOn}
          onChange={(e) => {
            if (e.target.checked) save('wallai_time', lastTimes || DEFAULTS.wallai_time);
            else { setLastTimes(values.wallai_time); save('wallai_time', 'off'); }
          }} />
        <span className={ui.checkLabel}>{k('autoWrite')}</span>
      </label>
      <span className={ui.help}>{k('autoWriteHelp')}</span>
      {autoOn && (
        <fieldset style={{ border: 0, padding: 0, margin: '0.5rem 0 0', minWidth: 0 }}>
          <legend className={ui.label}>{k('times')}</legend>
          {times.map((tm, i) => (
            <div key={`${i}-${tm}`} style={{ display: 'flex', gap: '0.5rem', alignItems: 'center', marginBottom: '0.35rem' }}>
              <input type="time" className={ui.input} style={{ maxWidth: '10rem' }} defaultValue={tm} aria-label={`${k('times')} ${i + 1}`}
                onBlur={(e) => { if (/^\d{2}:\d{2}$/.test(e.target.value) && e.target.value !== tm) saveTimes(times.map((x, j) => (j === i ? e.target.value : x))); }} />
              {times.length > 1 && (
                <button type="button" className={ui.btn} aria-label={k('removeTime', { time: tm })}
                  onClick={() => saveTimes(times.filter((_, j) => j !== i))}>✕</button>
              )}
            </div>
          ))}
          {times.length < MAX_TIMES && <button type="button" className={ui.btn} onClick={addTime}>{k('addTime')}</button>}
          <span className={ui.help}>{k('timesHelp', { max: MAX_TIMES })}</span>
        </fieldset>
      )}
    </div>
  );

  const countField = (key: Key, label: string, help: string) => (
    <div className={ui.field}>
      <label className={ui.label} htmlFor={`wallai-${key}`}>{label}</label>
      <input id={`wallai-${key}`} type="number" inputMode="numeric" min={0} max={MAX_PER_DAY} step={1} className={ui.input} style={{ maxWidth: '7rem' }}
        defaultValue={values[key]}
        onBlur={(e) => {
          const v = e.target.value.trim();
          const n = Number(v);
          if (v === '' || !Number.isInteger(n) || n < 0 || n > MAX_PER_DAY) {
            e.target.value = values[key];
            setMessage({ type: 'error', text: k('countInvalid', { max: MAX_PER_DAY }) });
            return;
          }
          if (String(n) !== values[key]) save(key, String(n)).then(loadStatus);
        }} />
      <span className={ui.help}>{help}</span>
    </div>
  );

  const writeNow = async () => {
    setWriting(true);
    setMessage(null);
    try {
      const r = await api.wallAI.write();
      const text = k(`ran_${r.summary}`);
      setMessage({ type: r.summary === 'failed' ? 'error' : 'success', text });
      await loadStatus();
    } catch (e) {
      setMessage({ type: 'error', text: e instanceof APIError ? e.message : k('failed') });
    } finally {
      setWriting(false);
    }
  };

  const openToday = !!status?.reveal_open_today;
  const setOpenToday = async (open: boolean) => {
    setMessage(null);
    try {
      await api.wallAI.openToday(open);
      await loadStatus();
      setMessage({ type: 'success', text: k('saved') });
    } catch {
      setMessage({ type: 'error', text: k('failed') });
    }
  };

  return (
    <section className={clsx(ui.card, ui.section)} aria-labelledby="settings-wallai">
      <h3 className={ui.sectionTitle} id="settings-wallai"><Icon name="screen" /> {k('title')}</h3>
      <p className={ui.sectionDesc}>{k('description')}</p>
      {status && !status.ai_configured && <p className={ui.help} role="status">{k('needsAI')}</p>}

      {flag('wallai_summary', k('summary'), k('summaryHelp'))}
      {flag('wallai_coach', k('coach'), k('coachHelp'))}
      {timesField}
      {flag('wallai_titles', k('titles'), k('titlesHelp'))}
      <p className={ui.help}>{k('privacy')}</p>
      <div className={ui.actions}>
        <button type="button" className={ui.btn} disabled={writing} onClick={writeNow}>{writing ? k('writing') : k('writeNow')}</button>
        <span className={ui.help}>
          {status?.summary_written_at
            ? k('lastWritten', { time: new Date(status.summary_written_at.replace(' ', 'T') + 'Z').toLocaleTimeString(i18n.language, { timeStyle: 'short' }), tokens: status.summary_tokens ?? 0 })
            : k('notWritten')}
        </span>
      </div>

      {values.wallai_summary !== 'false' && countField('wallai_summary_rewrites_per_day', k('rewritesPerDay'), k('rewritesPerDayHelp'))}

      {flag('wallai_word', k('word'), k('wordHelp'))}
      {choice('wallai_fun', k('funLegend'), ['joke', 'riddle', 'alternate', 'off'], 'fun')}
      {values.wallai_fun !== 'off' && (
        <>
          {choice('wallai_reveal', k('revealLegend'), ['anytime', 'time', 'parent'], 'reveal')}
          {values.wallai_reveal === 'time' && timeField('wallai_reveal_time', k('revealAt'))}
          {values.wallai_reveal === 'parent' && (
            <div className={ui.field}>
              <label className={ui.check}>
                <input type="checkbox" checked={openToday} onChange={(e) => setOpenToday(e.target.checked)} />
                <span className={ui.checkLabel}>{k('openToday')}</span>
              </label>
            </div>
          )}
          {countField('wallai_new_per_day', k('newPerDay'), k('newOneHelp'))}
        </>
      )}
      <FormMessage msg={message} />
    </section>
  );
};
