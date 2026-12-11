// Settings → Farm pets: turn the optional farm pets on or off. The first
// time they're turned on, a starter set of pet-care rewards is added.
// Choose the Classic or New ruleset (docs/pets.md); New has its own tunables.
import React, { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import clsx from 'clsx';
import { api, APIError } from '../../api';
import { PET_JOY_CHOICES, type Pet, type PetGrave, type PetJoyChoice, type PetNewRules } from '../../types';
import { FarmAnimal, petPicture } from '../../pages/kid/farm/FarmAnimal';
import { Tombstone, graveDate } from '../../pages/kid/farm/Tombstone';
import { FormMessage } from './FormMessage';
import { JOY_ITEM_DAYS, RULE_GROUPS, draftChanged, fromDraft, toDraft, type RulesDraft } from './FarmPetsSection.data';
import ui from './ui.module.css';
import fp from './FarmPetsSection.module.css';

export const FarmPetsSection: React.FC = () => {
  const { t, i18n } = useTranslation();
  const [enabled, setEnabled] = useState<boolean | null>(null);
  const [pets, setPets] = useState<Pet[]>([]);
  const [graves, setGraves] = useState<PetGrave[]>([]);
  // Pet deaths: 0 = animals never die; otherwise days in a row sick.
  const [deathDays, setDeathDays] = useState(0);
  const [daysDraft, setDaysDraft] = useState('7');
  const [confirmingGrave, setConfirmingGrave] = useState<number | null>(null);
  const [confirming, setConfirming] = useState<number | null>(null);
  const [confirmingReset, setConfirmingReset] = useState<number | null>(null);
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState<{ type: 'success' | 'error'; text: string } | null>(null);
  // Ruleset: Classic (the default) or New, and the New tunables.
  const [ruleset, setRuleset] = useState<'classic' | 'new'>('classic');
  const [newRules, setNewRules] = useState<PetNewRules | null>(null);

  const load = useCallback(() => {
    api.pets.farm().then(f => {
      setEnabled(f.enabled);
      setPets(f.pets);
      setGraves(f.graves ?? []);
      setRuleset(f.ruleset === 'new' ? 'new' : 'classic');
      setNewRules(f.new_rules ?? null);
      const d = f.death_days ?? 0;
      setDeathDays(d);
      if (d > 0) setDaysDraft(String(d));
    }).catch(() => setEnabled(false));
  }, []);
  useEffect(load, [load]);

  const remove = async (p: Pet) => {
    if (confirming !== p.id) {
      setConfirming(p.id);
      return;
    }
    setConfirming(null);
    try {
      await api.pets.remove(p.user_id);
      setMessage({ type: 'success', text: t('admin.settingsTab.pets.removed', { name: p.name, owner: p.owner_name ?? '' }) });
      load();
    } catch {
      setMessage({ type: 'error', text: t('admin.settingsTab.pets.failed') });
    }
  };

  const reset = async (p: Pet) => {
    if (confirmingReset !== p.id) {
      setConfirmingReset(p.id);
      return;
    }
    setConfirmingReset(null);
    try {
      await api.pets.reset(p.user_id);
      setMessage({ type: 'success', text: t('admin.settingsTab.pets.resetDone', { name: p.name }) });
      load();
    } catch {
      setMessage({ type: 'error', text: t('admin.settingsTab.pets.failed') });
    }
  };

  const approvePicture = async (p: Pet, approved: boolean) => {
    try {
      await api.pets.approvePicture(p.user_id, approved, p.sprite);
      setMessage({ type: 'success', text: t(approved ? 'admin.settingsTab.pets.approved' : 'admin.settingsTab.pets.unapproved', { name: p.name }) });
      load();
    } catch (e) {
      // 409: the kid changed the picture while this page was open.
      setMessage({ type: 'error', text: e instanceof APIError && e.status === 409 ? t('admin.settingsTab.pets.pictureChanged') : t('admin.settingsTab.pets.failed') });
      load();
    }
  };

  const removePicture = async (p: Pet) => {
    try {
      await api.pets.removePicture(p.user_id);
      setMessage({ type: 'success', text: t('admin.settingsTab.pets.pictureRemoved', { name: p.name }) });
      load();
    } catch {
      setMessage({ type: 'error', text: t('admin.settingsTab.pets.failed') });
    }
  };

  const saveDeathDays = async (n: number) => {
    setSaving(true);
    setMessage(null);
    try {
      const res = await api.pets.setDeathDays(n);
      setDeathDays(res.death_days);
      setMessage({ type: 'success', text: res.death_days > 0 ? t('admin.settingsTab.pets.deathsOn', { count: res.death_days }) : t('admin.settingsTab.pets.deathsOff') });
      load();
    } catch {
      setMessage({ type: 'error', text: t('admin.settingsTab.pets.failed') });
    }
    setSaving(false);
  };

  const removeGrave = async (g: PetGrave) => {
    if (confirmingGrave !== g.id) {
      setConfirmingGrave(g.id);
      return;
    }
    setConfirmingGrave(null);
    try {
      await api.pets.removeGrave(g.id);
      setMessage({ type: 'success', text: t('admin.settingsTab.pets.graveRemoved', { name: g.name }) });
      load();
    } catch {
      setMessage({ type: 'error', text: t('admin.settingsTab.pets.failed') });
    }
  };

  const switchRuleset = async (next: 'classic' | 'new') => {
    if (next === ruleset) return;
    setSaving(true);
    setMessage(null);
    try {
      const res = await api.pets.setRules({ ruleset: next });
      setRuleset(res.ruleset);
      setNewRules(res.new_rules);
      setMessage({ type: 'success', text: t(res.ruleset === 'new' ? 'admin.settingsTab.pets.rules.nowNew' : 'admin.settingsTab.pets.rules.nowClassic') });
      load();
    } catch (e) {
      setMessage({ type: 'error', text: e instanceof APIError ? e.message : t('admin.settingsTab.pets.failed') });
    }
    setSaving(false);
  };

  const draftDays = Number(daysDraft);
  const draftValid = Number.isInteger(draftDays) && draftDays >= 2 && draftDays <= 60;

  const toggle = async (on: boolean) => {
    setSaving(true);
    setMessage(null);
    try {
      const res = await api.pets.setEnabled(on);
      setEnabled(res.enabled);
      load();
      setMessage({
        type: 'success',
        text: res.rewards_added > 0
          ? t('admin.settingsTab.pets.addedRewards', { count: res.rewards_added })
          : on ? t('admin.settingsTab.pets.on') : t('admin.settingsTab.pets.off'),
      });
    } catch {
      setMessage({ type: 'error', text: t('admin.settingsTab.pets.failed') });
    }
    setSaving(false);
  };

  return (
    <section className={clsx(ui.card, ui.section)}>
      <h3 className={ui.sectionTitle}>{t('admin.settingsTab.pets.title')}</h3>
      <p className={ui.sectionDesc}>{t('admin.settingsTab.pets.description')}</p>
      <label className={ui.check}>
        <input
          type="checkbox"
          checked={!!enabled}
          disabled={enabled === null || saving}
          onChange={e => toggle(e.target.checked)}
        />
        <span className={ui.checkLabel}>{t('admin.settingsTab.pets.toggle')}</span>
      </label>
      {enabled && (
        <fieldset className={fp.ruleset}>
          <legend className={fp.subTitle}>{t('admin.settingsTab.pets.rules.title')}</legend>
          {(['classic', 'new'] as const).map(r => (
            <label key={r} className={ui.check}>
              <input type="radio" name="pet-ruleset" checked={ruleset === r} disabled={saving} onChange={() => switchRuleset(r)} />
              <span className={ui.checkLabel}>
                <strong>{t(`admin.settingsTab.pets.rules.${r}`)}</strong> {t(`admin.settingsTab.pets.rules.${r}Help`)}
              </span>
            </label>
          ))}
          <p className={ui.help}>{t('admin.settingsTab.pets.rules.keeps')}</p>
        </fieldset>
      )}
      {enabled && ruleset === 'new' && newRules && (
        <NewRulesForm saved={newRules} onSaved={r => { setNewRules(r); load(); }} />
      )}
      {enabled && ruleset === 'classic' && (
        <div className={fp.deaths}>
          <label className={ui.check}>
            <input
              type="checkbox"
              checked={deathDays > 0}
              disabled={saving || (deathDays === 0 && !draftValid)}
              onChange={e => saveDeathDays(e.target.checked ? draftDays : 0)}
            />
            <span className={ui.checkLabel}>{t('admin.settingsTab.pets.deathsToggle')}</span>
          </label>
          <div className={fp.deathDays}>
            <label htmlFor="pet-death-days">{t('admin.settingsTab.pets.deathDaysLabel')}</label>
            <input
              id="pet-death-days"
              className={clsx(ui.input, fp.daysInput)}
              type="number"
              inputMode="numeric"
              min={2}
              max={60}
              value={daysDraft}
              onChange={e => setDaysDraft(e.target.value)}
            />
            <span>{t('admin.settingsTab.pets.deathDaysUnit')}</span>
            {deathDays > 0 && draftValid && draftDays !== deathDays && (
              <button type="button" className={ui.btnGhost} disabled={saving} onClick={() => saveDeathDays(draftDays)}>
                {t('common.save')}
              </button>
            )}
          </div>
          <p className={ui.help}>{t('admin.settingsTab.pets.deathsHelp')}</p>
        </div>
      )}
      {enabled && pets.length > 0 && (
        <ul className={ui.list}>
          {pets.map(p => (
            <li key={p.id} className={fp.row}>
              <FarmAnimal species={p.species} color={p.color} mood={p.mood} accessory={p.accessory} {...petPicture(p)} className={fp.thumb} />
              <span className={fp.text}>
                <strong>{p.name}</strong> · {p.owner_name} · {t(`kid.farm.mood.${p.mood}`, { name: p.name })}
              </span>
              <button
                type="button"
                className={confirmingReset === p.id ? ui.btnDanger : ui.btnGhost}
                title={t('admin.settingsTab.pets.resetTitle')}
                onClick={() => reset(p)}
              >
                {confirmingReset === p.id ? t('admin.settingsTab.pets.confirmReset') : t('admin.settingsTab.pets.reset')}
              </button>
              <button type="button" className={confirming === p.id ? ui.btnDanger : ui.btnGhost} onClick={() => remove(p)}>
                {confirming === p.id ? t('admin.settingsTab.pets.confirmRemove') : t('admin.settingsTab.pets.remove')}
              </button>
              {p.sprite && (
                <div className={fp.picture}>
                  <label className={ui.check} title={t('admin.settingsTab.pets.approveTitle')}>
                    <input type="checkbox" checked={!!p.sprite_approved} onChange={e => approvePicture(p, e.target.checked)} />
                    <span className={ui.checkLabel}>{t('admin.settingsTab.pets.approve')}</span>
                  </label>
                  <button type="button" className={ui.btnGhost} onClick={() => removePicture(p)}>
                    {t('admin.settingsTab.pets.removePicture')}
                  </button>
                </div>
              )}
            </li>
          ))}
        </ul>
      )}
      {enabled && graves.length > 0 && (
        <>
          <h4 className={fp.subTitle}>{t('admin.settingsTab.pets.gravesTitle')}</h4>
          <ul className={ui.list}>
            {graves.map(g => (
              <li key={g.id} className={fp.row}>
                <Tombstone name={g.name} className={fp.graveThumb} />
                <span className={fp.text}>
                  <strong>{g.name}</strong> · {g.owner_name} · {t('admin.settingsTab.pets.diedOn', { date: graveDate(g.died_on, i18n.language) })}
                </span>
                <button type="button" className={confirmingGrave === g.id ? ui.btnDanger : ui.btnGhost} onClick={() => removeGrave(g)}>
                  {confirmingGrave === g.id ? t('admin.settingsTab.pets.confirmRemove') : t('admin.settingsTab.pets.removeGrave')}
                </button>
              </li>
            ))}
          </ul>
        </>
      )}
      <FormMessage msg={message} />
    </section>
  );
};

/** The New ruleset's tunables: Health, Food, Joy, free items and how long they last. */
const NewRulesForm: React.FC<{ saved: PetNewRules; onSaved: (r: PetNewRules) => void }> = ({ saved, onSaved }) => {
  const { t } = useTranslation();
  const [draft, setDraft] = useState<RulesDraft>(() => toDraft(saved));
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState<{ type: 'success' | 'error'; text: string } | null>(null);
  useEffect(() => setDraft(toDraft(saved)), [saved]);

  const changed = draftChanged(draft, saved);
  const set = (key: keyof RulesDraft, value: string) => setDraft(d => ({ ...d, [key]: value }));
  const toggleItem = (item: PetJoyChoice, on: boolean) => setDraft(d => ({
    ...d,
    free_joy_items: on ? PET_JOY_CHOICES.filter(c => c === item || d.free_joy_items.includes(c)) : d.free_joy_items.filter(c => c !== item),
  }));

  const save = async () => {
    const parsed = fromDraft(draft);
    if ('bad' in parsed) {
      setMessage({ type: 'error', text: parsed.bad === 'free_joy_items'
        ? t('admin.settingsTab.pets.rules.needOneItem')
        : t('admin.settingsTab.pets.rules.badField', { field: t(`admin.settingsTab.pets.rules.field.${parsed.bad}`) }) });
      return;
    }
    setSaving(true);
    setMessage(null);
    try {
      const res = await api.pets.setRules({ new_rules: parsed.rules });
      setMessage({ type: 'success', text: t('admin.settingsTab.pets.rules.saved') });
      onSaved(res.new_rules);
    } catch (e) {
      // The server's own check (e.g. "comeback_multiplier must be 1-5").
      setMessage({ type: 'error', text: e instanceof APIError ? e.message : t('admin.settingsTab.pets.failed') });
    }
    setSaving(false);
  };

  const numberField = (key: keyof RulesDraft & string, min: number, max: number) => (
    <label key={key} className={fp.ruleField}>
      <span>{t(`admin.settingsTab.pets.rules.field.${key}`)}</span>
      <input
        className={clsx(ui.input, fp.daysInput)}
        type="number"
        inputMode="numeric"
        min={min}
        max={max}
        value={draft[key] as string}
        onChange={e => set(key, e.target.value)}
      />
    </label>
  );

  return (
    <div className={fp.newRules} data-testid="pet-new-rules">
      {RULE_GROUPS.map(g => (
        <fieldset key={g.group} className={fp.ruleGroup}>
          <legend className={fp.subTitle}>{t(`admin.settingsTab.pets.rules.group.${g.group}`)}</legend>
          <p className={ui.help}>{t(`admin.settingsTab.pets.rules.group.${g.group}Help`)}</p>
          {g.fields.map(f => numberField(f.key, f.min, f.max))}
        </fieldset>
      ))}
      <fieldset className={fp.ruleGroup}>
        <legend className={fp.subTitle}>{t('admin.settingsTab.pets.rules.group.items')}</legend>
        <p className={ui.help}>{t('admin.settingsTab.pets.rules.group.itemsHelp')}</p>
        <div className={ui.chips}>
          {PET_JOY_CHOICES.map(c => {
            const on = draft.free_joy_items.includes(c);
            return (
              <label key={c} className={ui.checkChip}>
                <input type="checkbox" checked={on} disabled={on && draft.free_joy_items.length === 1}
                  onChange={e => toggleItem(c, e.target.checked)} />
                {t(`admin.settingsTab.pets.rules.item.${c}`)}
              </label>
            );
          })}
        </div>
        {numberField(JOY_ITEM_DAYS.key, JOY_ITEM_DAYS.min, JOY_ITEM_DAYS.max)}
      </fieldset>
      <div className={ui.actions}>
        <button type="button" className={ui.btnPrimary} disabled={!changed || saving} onClick={save}>{t('common.save')}</button>
      </div>
      <FormMessage msg={message} />
    </div>
  );
};
