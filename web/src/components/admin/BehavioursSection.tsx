import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Pencil, Trash2, X } from 'lucide-react';
import { api, APIError } from '../../api';
import type { Behaviour } from '../../types';
import { Icon } from '../../design';
import { Points } from '../Behaviours/Points';
import { signedPoints } from '../Behaviours/signedPoints';
import ui from './ui.module.css';

interface Props {
  behaviours: Behaviour[];
  onChanged: () => void;
}

interface Draft { id?: number; name: string; points: string; parentOnly: boolean }

/**
 * The family's list of good and bad behaviours, each worth a fixed number of
 * points. Editing or deleting one never changes points already given: the
 * history keeps the name and amount it had.
 */
export const BehavioursSection: React.FC<Props> = ({ behaviours, onChanged }) => {
  const { t } = useTranslation();
  const [draft, setDraft] = useState<Draft | null>(null);
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!draft) return;
    const points = parseInt(draft.points, 10);
    if (!draft.name.trim()) { setError(t('behaviours.nameRequired')); return; }
    if (!Number.isFinite(points) || points === 0) { setError(t('behaviours.pointsRequired')); return; }
    setSaving(true);
    setError('');
    try {
      const body = { name: draft.name.trim(), points, parent_only: draft.parentOnly };
      if (draft.id) await api.behaviours.update(draft.id, body);
      else await api.behaviours.create(body);
      setDraft(null);
      onChanged();
    } catch (err) {
      setError(err instanceof APIError ? err.message : String(err));
    } finally {
      setSaving(false);
    }
  };

  const remove = async (b: Behaviour) => {
    if (!confirm(t('behaviours.deleteConfirm', { name: b.name }))) return;
    try {
      await api.behaviours.delete(b.id);
      onChanged();
    } catch (err) {
      setError(err instanceof APIError ? err.message : String(err));
    }
  };

  return (
    <section className={ui.section} aria-labelledby="behaviours-heading">
      <div className={ui.sectionHead}>
        <h3 className={ui.sectionTitle} id="behaviours-heading">{t('behaviours.title')}</h3>
        {!draft && (
          <button type="button" className={ui.btnGhost} onClick={() => { setError(''); setDraft({ name: '', points: '', parentOnly: false }); }}>
            <Icon name="plus" /> {t('behaviours.add')}
          </button>
        )}
      </div>
      <p className={ui.sectionDesc}>{t('behaviours.desc')}</p>

      {draft && (
        <form className={ui.inset} onSubmit={save}>
          <div className={ui.formRow}>
            <label className={ui.field}>
              <span className={ui.label}>{t('behaviours.name')}</span>
              <input
                className={ui.input}
                value={draft.name}
                maxLength={60}
                onChange={e => setDraft({ ...draft, name: e.target.value })}
                placeholder={t('behaviours.namePlaceholder')}
                autoFocus
              />
            </label>
            <label className={ui.field}>
              <span className={ui.label}>{t('behaviours.points')}</span>
              <input
                className={ui.input}
                type="number"
                inputMode="numeric"
                min={-1000}
                max={1000}
                value={draft.points}
                onChange={e => setDraft({ ...draft, points: e.target.value })}
                placeholder={t('behaviours.pointsPlaceholder')}
              />
            </label>
          </div>
          <p className={ui.help}>{t('behaviours.pointsHelp')}</p>
          <label className={ui.check}>
            <input type="checkbox" checked={draft.parentOnly} onChange={e => setDraft({ ...draft, parentOnly: e.target.checked })} />
            <span className={ui.checkLabel}>{t('behaviours.parentOnly')}</span>
          </label>
          <p className={ui.help}>{t('behaviours.parentOnlyHelp')}</p>
          {error && <p className={ui.msgError} role="alert">{error}</p>}
          <div className={ui.actions}>
            <button type="submit" className={ui.btnPrimary} disabled={saving}>
              <Icon name="check" /> {draft.id ? t('behaviours.save') : t('behaviours.create')}
            </button>
            <button type="button" className={ui.btnGhost} onClick={() => { setDraft(null); setError(''); }}>
              <X aria-hidden /> {t('behaviours.cancel')}
            </button>
          </div>
        </form>
      )}

      {behaviours.length === 0 && !draft ? (
        <p className={ui.emptyInline}>{t('behaviours.emptyManage')}</p>
      ) : (
        <div className={ui.list}>
          {behaviours.map(b => (
            <div key={b.id} className={ui.row}>
              <div className={ui.rowMain}>
                <span className={ui.rowTitle}>{b.name}</span>
                <span className={ui.rowMeta}>
                  <Points value={b.points}>{t('behaviours.pointsValue', { points: signedPoints(b.points) })}</Points>
                  {b.parent_only && <> · {t('behaviours.parentOnlyTag')}</>}
                </span>
              </div>
              <div className={ui.rowActions}>
                <button
                  type="button"
                  className={ui.iconBtn}
                  aria-label={t('behaviours.editLabel', { name: b.name })}
                  title={t('behaviours.editLabel', { name: b.name })}
                  onClick={() => { setError(''); setDraft({ id: b.id, name: b.name, points: String(b.points), parentOnly: b.parent_only }); }}
                >
                  <Pencil aria-hidden />
                </button>
                <button
                  type="button"
                  className={`${ui.iconBtn} ${ui.iconBtnDanger}`}
                  aria-label={t('behaviours.deleteLabel', { name: b.name })}
                  title={t('behaviours.deleteLabel', { name: b.name })}
                  onClick={() => remove(b)}
                >
                  <Trash2 aria-hidden />
                </button>
              </div>
            </div>
          ))}
        </div>
      )}
      {error && !draft && <p className={ui.msgError} role="alert">{error}</p>}
    </section>
  );
};
