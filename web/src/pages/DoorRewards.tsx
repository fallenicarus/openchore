import { useTranslation } from 'react-i18next';
import { Icon } from '../design';
import type { ProfileReward } from '../types';
import { rewardIcon } from '../components/RewardConfirm/RewardConfirm';
import { rewardTiers } from './ProfileSelection.data';
import s from './DoorRewards.module.css';

interface Props {
  person: string;
  rewards: ProfileReward[];
  balance: number;
  disabled: boolean;
  onPick: (r: ProfileReward) => void;
}

/** A kid's card: every reward they can get now, then the next steps up. */
export function DoorRewards({ person, rewards, balance, disabled, onPick }: Props) {
  const { t } = useTranslation();
  const { ready, next } = rewardTiers(rewards, balance);
  if (ready.length === 0 && next.length === 0) return null;
  return (
    <div className={s.rewards}>
      {ready.length > 0 && (
        <>
          <p className={s.badge}><Icon name="gift" />{t('entry.picker.rewards.ready')}</p>
          <ul className={s.ready} aria-label={t('entry.picker.rewards.readyFor', { name: person })}>
            {ready.map(r => (
              <li key={r.id}>
                <button type="button" className={s.pick} disabled={disabled} onClick={() => onPick(r)}>
                  <Icon name={rewardIcon(r.icon)} />
                  <span className={s.pickName}>{r.name}</span>
                  <span className={s.cost}>
                    {r.saved ? t('entry.picker.rewards.saved') : <><Icon name="star" fill />{r.cost}</>}
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </>
      )}
      {next.length > 0 && (
        <ul className={s.steps} aria-label={t('entry.picker.rewards.nextFor', { name: person })}>
          {next.map(({ reward: r, fill }) => (
            <li key={r.id} className={s.step}>
              <span className={s.bar} aria-hidden><i style={{ width: `${Math.round(fill * 100)}%` }} /></span>
              <Icon name={rewardIcon(r.icon)} />
              <span className={s.stepName}>{r.name}</span>
              <span className={s.cost}><Icon name="star" fill />{r.cost}</span>
              <span className="oc-visually-hidden">{t('entry.picker.rewards.toGo', { count: r.cost - balance })}</span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
