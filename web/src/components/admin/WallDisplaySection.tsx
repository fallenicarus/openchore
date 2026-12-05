// Settings → Wall display: the style of the shared wall screen, and where
// the wallpaper style gets its pictures.
import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import clsx from 'clsx';
import { api, fetchPublicUserData } from '../../api';
import type { WallSettings } from '../../types';
import { Icon } from '../../design';
import { FormMessage, type Msg } from './FormMessage';
import ui from './ui.module.css';

type Choice = Pick<WallSettings, 'style' | 'source'>;

export const WallDisplaySection: React.FC = () => {
  const { t } = useTranslation();
  const [choice, setChoice] = useState<Choice | null>(null);
  const [message, setMessage] = useState<Msg>(null);

  useEffect(() => {
    // Without the current values, showing defaults would misreport them.
    fetchPublicUserData<WallSettings>('/wallpapers').then(setChoice).catch(() => {});
  }, []);

  const save = async (key: keyof Choice, value: string) => {
    const prev = choice;
    setChoice({ ...choice!, [key]: value } as Choice);
    setMessage(null);
    try {
      await api.admin.setSetting(`wall_${key}`, value);
      setMessage({ type: 'success', text: t('admin.settingsTab.wall.saved') });
    } catch {
      setChoice(prev);
      setMessage({ type: 'error', text: t('admin.settingsTab.wall.failed') });
    }
  };

  if (!choice) return null;

  const options = (key: keyof Choice, legend: string, values: { value: string; label: string; help: string }[]) => (
    <fieldset className={ui.field} style={{ border: 0, padding: 0, margin: 0, minWidth: 0 }}>
      <legend className={ui.label}>{legend}</legend>
      {values.map((v) => (
        <div key={v.value}>
          <label className={ui.check}>
            <input type="radio" name={`wall-${key}`} checked={choice[key] === v.value} onChange={() => save(key, v.value)} />
            <span className={ui.checkLabel}>{v.label}</span>
          </label>
          <span className={ui.help}>{v.help}</span>
        </div>
      ))}
    </fieldset>
  );

  return (
    <section className={clsx(ui.card, ui.section)} aria-labelledby="settings-wall">
      <h3 className={ui.sectionTitle} id="settings-wall"><Icon name="screen" /> {t('admin.settingsTab.wall.title')}</h3>
      <p className={ui.sectionDesc}>{t('admin.settingsTab.wall.description')}</p>
      {options('style', t('admin.settingsTab.wall.styleLegend'), [
        { value: 'classic', label: t('admin.settingsTab.wall.style_classic'), help: t('admin.settingsTab.wall.style_classicHelp') },
        { value: 'wallpaper', label: t('admin.settingsTab.wall.style_wallpaper'), help: t('admin.settingsTab.wall.style_wallpaperHelp') },
      ])}
      {choice.style === 'wallpaper' && options('source', t('admin.settingsTab.wall.sourceLegend'), [
        { value: 'bundled', label: t('admin.settingsTab.wall.source_bundled'), help: t('admin.settingsTab.wall.source_bundledHelp') },
        { value: 'bing', label: t('admin.settingsTab.wall.source_bing'), help: t('admin.settingsTab.wall.source_bingHelp') },
      ])}
      <FormMessage msg={message} />
    </section>
  );
};
