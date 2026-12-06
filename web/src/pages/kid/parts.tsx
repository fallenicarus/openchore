// Small pieces shared by the Today, Week and Rewards screens.
import React from 'react';
import { useTranslation } from 'react-i18next';
import { Avatar, CategoryHeader, Icon, PointsChip, catFromCategory, isPersonColor, type Cat, type IconName } from '../../design';
import type { ScheduledChore, User, UserStreakData } from '../../types';
import { isDone, type ChoreView } from './choreView';
import { ChoreItem } from './ChoreItem';
import { HomeButton } from '../../components/HomeButton/HomeButton';
import s from './kid.module.css';

export const CAT_ORDER: readonly Cat[] = ['essential', 'daily', 'bonus', 'optional'];

/** The row at the top of every personal screen: me (opens "Switch person"), Manage, balance. */
export function TopBar({ user, balance, onSwitch, onManage }: {
  user: User;
  balance: number;
  onSwitch: () => void;
  /** Grown-ups only: jump to the admin screens. */
  onManage?: () => void;
}) {
  const { t, i18n } = useTranslation();
  const weekday = new Date().toLocaleDateString(i18n.language, { weekday: 'long' });
  return (
    <div className={s.topbar}>
      <div className={s.topbarStart}>
        <button type="button" className={s.me} onClick={onSwitch} aria-label={t('switcher.open', { name: user.name })}>
          <Avatar name={user.name} color={isPersonColor(user.color) ? user.color : null} src={user.avatar_url || null} />
          <span className={s.meText}>
            <span className={s.meFirst}>{user.name.split(' ')[0]}</span>
            <span className={s.meDay}>{weekday}</span>
          </span>
        </button>
        <HomeButton />
      </div>
      <div className={s.topbarEnd}>
        {onManage && (
          <button type="button" className={s.manage} onClick={onManage}>
            <Icon name="people" />
            <span>{t('kid.me.manage')}</span>
          </button>
        )}
        <PointsChip points={balance} />
      </div>
    </div>
  );
}

export interface ChoreGroupsProps {
  chores: ScheduledChore[];
  viewOf: (c: ScheduledChore) => ChoreView;
  togglingIds?: Set<number>;
  tts?: boolean;
  onToggle?: (c: ScheduledChore, view: ChoreView) => void;
  onPhoto?: (c: ScheduledChore) => void;
  onSpeak?: (text: string, audioUrl?: string) => void;
  headingLevel?: 'h2' | 'h3';
}

/** Chores under their category headers, always Must do → Every day → Bonus. */
export function ChoreGroups({ chores, viewOf, togglingIds, tts, onToggle, onPhoto, onSpeak, headingLevel = 'h2' }: ChoreGroupsProps) {
  const { t } = useTranslation();
  return (
    <>
      {CAT_ORDER.map(cat => {
        const list = chores.filter(c => catFromCategory(c.category) === cat);
        if (!list.length) return null;
        const views = list.map(viewOf);
        // Same rule as the day progress (a sibling's waiting take isn't done).
        const done = list.filter(isDone).length;
        const bonusPts = list.reduce((sum, c) => sum + (c.points_value || 0), 0);
        const count = cat === 'bonus'
          ? t('kid.today.bonusCount', { count: bonusPts })
          : t('design.progress.count', { done, total: list.length });
        return (
          <section key={cat} className={s.group}>
            <CategoryHeader cat={cat} count={count} as={headingLevel} />
            {list.map((c, i) => (
              <ChoreItem
                key={`${c.schedule_id}-${c.date}`}
                chore={c}
                view={views[i]}
                busy={togglingIds?.has(c.schedule_id)}
                tts={tts}
                onToggle={onToggle ? () => onToggle(c, views[i]) : undefined}
                onPhoto={onPhoto ? () => onPhoto(c) : undefined}
                onSpeak={onSpeak}
              />
            ))}
          </section>
        );
      })}
    </>
  );
}

/** "Add a task" + "My tasks", under the chore lists. */
export function OwnTaskEntry({ onAdd, onList }: { onAdd: () => void; onList: () => void }) {
  const { t } = useTranslation();
  return (
    <div className={s.ownEntry}>
      <button type="button" className={s.secondaryAction} onClick={onAdd}>
        <Icon name="plus" /> {t('kid.own.add')}
      </button>
      <button type="button" className={s.linkBtn} onClick={onList}>{t('kid.own.myTasks')}</button>
    </div>
  );
}

/** A quiet centred message: empty lists, breaks, nothing to redeem. */
export function Notice({ icon, title, children }: { icon: IconName; title: string; children?: React.ReactNode }) {
  return (
    <div className={s.notice}>
      <span className={s.noticeWell}><Icon name={icon} size={28} /></span>
      <h2 className={s.noticeTitle}>{title}</h2>
      {children && <p className={s.noticeText}>{children}</p>}
    </div>
  );
}

/** A paused profile: chores are off, nothing decays. */
export function PausedNotice() {
  const { t } = useTranslation();
  return <Notice icon="moon" title={t('kid.paused.title')}>{t('kid.paused.text')}</Notice>;
}

/**
 * The streak: days in a row, the best run, and the next milestone with its
 * bonus. On Week, and on Today where the day actually happens.
 */
export function StreakBar({ streak, compact }: { streak: UserStreakData | null; compact?: boolean }) {
  const { t } = useTranslation();
  return (
    <section className={compact ? `${s.streak} ${s.streakCompact}` : s.streak} aria-label={t('kid.week.streak')}>
      <span className={s.streakIcon}><Icon name="flame" fill size={26} /></span>
      <div className={s.streakMain}>
        <span className={s.streakNum}>{t('kid.week.streakDays', { count: streak?.current_streak ?? 0 })}</span>
        <span className={s.streakSub}>{t('kid.week.best', { count: streak?.longest_streak ?? 0 })}</span>
      </div>
      {streak?.next_reward && (
        <p className={s.streakNext}>
          {t('kid.week.nextMilestone', {
            count: streak.next_reward.days_remaining,
            label: streak.next_reward.label,
            points: streak.next_reward.bonus_points,
          })}
        </p>
      )}
    </section>
  );
}
