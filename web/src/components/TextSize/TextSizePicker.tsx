// "Screen size": how big the whole app is drawn on this device.
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { getSizePref, setSizePref, SIZE_PREFS, type SizePref } from '../../uiScale';
import css from './TextSizePicker.module.css';

export function TextSizePicker() {
  const { t } = useTranslation();
  const [pref, setPref] = useState<SizePref>(getSizePref);
  const choose = (next: SizePref) => { setPref(next); setSizePref(next); };

  return (
    <fieldset className={css.box}>
      <legend className={css.legend}>{t('switcher.textSize')}</legend>
      <div className={css.options}>
        {SIZE_PREFS.map((p) => (
          <label key={p} className={css.option} data-checked={pref === p || undefined}>
            <input type="radio" name="ui-size" checked={pref === p} onChange={() => choose(p)} />
            <span>{t(`switcher.size.${p}`)}</span>
          </label>
        ))}
      </div>
      <small className={css.hint}>{t('switcher.textSizeHint')}</small>
    </fieldset>
  );
}
