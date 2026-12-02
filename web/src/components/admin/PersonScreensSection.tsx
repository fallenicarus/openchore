// Settings → Person screens: how the Today layout is chosen, and whether a
// signed-in parent sees the behaviours panel on their own Today screen.
import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import clsx from 'clsx';
import { api } from '../../api';
import type { DisplaySettings } from '../../types';
import { Icon } from '../../design';
import { FormMessage, type Msg } from './FormMessage';
import ui from './ui.module.css';

export const PersonScreensSection: React.FC = () => {
  const { t } = useTranslation();
  const [settings, setSettings] = useState<DisplaySettings | null>(null);
  const [message, setMessage] = useState<Msg>(null);

  useEffect(() => {
    api.displaySettings().then(setSettings).catch(() => setSettings({ today_layout_mode: 'parent', behaviours_on_today: true }));
  }, []);

  const save = async (next: DisplaySettings) => {
    const prev = settings;
    setSettings(next);
    setMessage(null);
    try {
      await Promise.all([
        api.admin.setSetting('today_layout_mode', next.today_layout_mode),
        api.admin.setSetting('behaviours_on_today', next.behaviours_on_today ? 'true' : 'false'),
      ]);
      setMessage({ type: 'success', text: t('admin.settingsTab.screens.saved') });
    } catch {
      setSettings(prev);
      setMessage({ type: 'error', text: t('admin.settingsTab.screens.failed') });
    }
  };

  if (!settings) return null;
  return (
    <section className={clsx(ui.card, ui.section)} aria-labelledby="settings-screens">
      <h3 className={ui.sectionTitle} id="settings-screens"><Icon name="screen" /> {t('admin.settingsTab.screens.title')}</h3>
      <p className={ui.sectionDesc}>{t('admin.settingsTab.screens.description')}</p>

      <fieldset className={ui.field} style={{ border: 0, padding: 0, margin: 0, minWidth: 0 }}>
        <legend className={ui.label}>{t('admin.settingsTab.screens.layoutLegend')}</legend>
        {(['parent', 'toggle'] as const).map(mode => (
          <div key={mode}>
            <label className={ui.check}>
              <input
                type="radio"
                name="today-layout-mode"
                checked={settings.today_layout_mode === mode}
                onChange={() => save({ ...settings, today_layout_mode: mode })}
              />
              <span className={ui.checkLabel}>{t(`admin.settingsTab.screens.mode_${mode}`)}</span>
            </label>
            <span className={ui.help}>{t(`admin.settingsTab.screens.mode_${mode}Help`)}</span>
          </div>
        ))}
      </fieldset>

      <div>
        <label className={ui.check}>
          <input
            type="checkbox"
            checked={settings.behaviours_on_today}
            onChange={e => save({ ...settings, behaviours_on_today: e.target.checked })}
          />
          <span className={ui.checkLabel}>{t('admin.settingsTab.screens.behavioursOnToday')}</span>
        </label>
        <span className={ui.help}>{t('admin.settingsTab.screens.behavioursOnTodayHelp')}</span>
      </div>

      <FormMessage msg={message} />
    </section>
  );
};
