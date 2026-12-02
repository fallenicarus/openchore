// Today as tiles instead of rows: "grid" (big cards, easy on a tablet) and
// "big" (huge buttons with few words, for kids who don't read yet). A tap
// does what the row's check does; read aloud and photo proof are separate
// buttons in the corner.

import { useTranslation } from 'react-i18next';
import { CategoryHeader, Icon, catFromCategory, resolveChoreIcon } from '../../design';
import type { ScheduledChore } from '../../types';
import { isDone, type ChoreView } from './choreView';
import { choreDomId } from './ChoreItem';
import { CAT_ORDER, type ChoreGroupsProps } from './parts';
import s from './ChoreTiles.module.css';

interface TilesProps extends ChoreGroupsProps {
  size: 'grid' | 'big';
}

export function ChoreTiles({ chores, viewOf, togglingIds, tts, onToggle, onPhoto, onSpeak, size, headingLevel = 'h2' }: TilesProps) {
  const { t } = useTranslation();
  const tile = (c: ScheduledChore, view: ChoreView) => {
    const interactive = view.canToggle && view.state !== 'locked' && !!onToggle;
    const busy = !!togglingIds?.has(c.schedule_id);
    const stateText = view.state === 'done' ? t('kid.tiles.done')
      : view.state === 'waiting' ? t('kid.tiles.waiting')
      : view.state === 'locked' ? t('kid.tiles.locked') : t('kid.tiles.todo');
    const badge = view.state === 'done' ? 'check' : view.state === 'waiting' ? 'clock' : view.state === 'locked' ? 'lock' : null;
    // Little kids get the picture, the name and the points; the list's
    // times and notes stay for the grid.
    const meta = size === 'grid' ? view.meta : undefined;
    return (
      <div
        key={`${c.schedule_id}-${c.date}`}
        id={choreDomId(c)}
        className={s.tile}
        data-cat={view.cat}
        data-state={view.state}
        data-urgent={view.urgent || undefined}
      >
        <button
          type="button"
          className={s.face}
          data-chore-tap
          onClick={interactive && !busy ? () => onToggle!(c, view) : undefined}
          disabled={!interactive}
          aria-busy={busy || undefined}
          aria-pressed={view.state === 'done' || view.state === 'waiting'}
          aria-label={`${c.title}. ${stateText}${view.meta ? `. ${view.meta}` : ''}`}
        >
          <span className={s.well}><Icon name={resolveChoreIcon(c.icon, view.cat)} /></span>
          <span className={s.title}>{c.title}</span>
          {meta && <span className={s.meta}>{meta}</span>}
          {view.points ? (
            <span className={s.pts}><Icon name="star" fill />{view.points}</span>
          ) : null}
        </button>
        {badge && <span className={s.badge}><Icon name={badge} /></span>}
        {(tts || (view.needsPhotoProof && onPhoto)) && (
          <div className={s.corner}>
            {tts && onSpeak && (
              <button
                type="button"
                className={s.cornerBtn}
                aria-label={t('design.chore.readAloud', { title: c.title })}
                onClick={() => onSpeak(c.title + (c.description ? `. ${c.description}` : ''), c.tts_audio_url)}
              >
                <Icon name="sound" />
              </button>
            )}
            {view.needsPhotoProof && onPhoto && (
              <button type="button" className={s.cornerBtn} onClick={() => onPhoto(c)} aria-label={t('kid.chore.uploadPhotoProof')}>
                <Icon name="camera" />
              </button>
            )}
          </div>
        )}
      </div>
    );
  };

  if (size === 'big') {
    // One run of tiles in Must do → Every day → Bonus → Optional order, no headers.
    const ordered = CAT_ORDER.flatMap(cat => chores.filter(c => catFromCategory(c.category) === cat));
    return <div className={s.big}>{ordered.map(c => tile(c, viewOf(c)))}</div>;
  }

  return (
    <>
      {CAT_ORDER.map(cat => {
        const list = chores.filter(c => catFromCategory(c.category) === cat);
        if (!list.length) return null;
        const done = list.filter(isDone).length;
        const bonusPts = list.reduce((sum, c) => sum + (c.points_value || 0), 0);
        const count = cat === 'bonus'
          ? t('kid.today.bonusCount', { count: bonusPts })
          : t('design.progress.count', { done, total: list.length });
        return (
          <section key={cat}>
            <CategoryHeader cat={cat} count={count} as={headingLevel} />
            <div className={s.grid}>{list.map(c => tile(c, viewOf(c)))}</div>
          </section>
        );
      })}
    </>
  );
}

/** List / Grid switch for the Today screen, when the family lets people choose. */
export function LayoutSwitch({ value, onChange }: { value: 'list' | 'grid'; onChange: (v: 'list' | 'grid') => void }) {
  const { t } = useTranslation();
  return (
    <div className={s.switch} role="group" aria-label={t('kid.tiles.layout')}>
      {(['list', 'grid'] as const).map(v => (
        <button key={v} type="button" aria-pressed={value === v} onClick={() => onChange(v)}>
          {t(`kid.tiles.${v}`)}
        </button>
      ))}
    </div>
  );
}
