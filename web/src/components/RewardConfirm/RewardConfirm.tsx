import { useTranslation } from 'react-i18next';
import { Icon, resolveChoreIcon } from '../../design';
import { Sheet } from '../../pages/kid/Sheet';
import kid from '../../pages/kid/kid.module.css';
import s from './RewardConfirm.module.css';

export interface RewardOffer {
  name: string;
  icon?: string;
  cost: number;
  /** What pays for it: spendable points, a filled savings goal, or the animal's joy. */
  pay: 'points' | 'saved' | 'joy';
  /** Spendable points now. */
  balance: number;
}

/** A reward's icon; anything without a match is a gift. */
export const rewardIcon = (icon?: string) => {
  const name = resolveChoreIcon(icon, 'bonus');
  return name === 'spark' ? 'gift' : name;
};

interface Props {
  offer: RewardOffer;
  busy?: boolean;
  error?: string;
  onConfirm: () => void;
  onClose: () => void;
}

/** "Get this reward?": what it is, what it costs and what's left. */
export function RewardConfirm({ offer, busy, error, onConfirm, onClose }: Props) {
  const { t } = useTranslation();
  const { name, icon, cost, pay, balance } = offer;
  return (
    <Sheet title={t('kid.confirmReward.title')} onClose={onClose}>
      <div className={s.what}>
        <span className={s.icon}><Icon name={rewardIcon(icon)} size={34} /></span>
        <p className={s.name}>{name}</p>
        {pay === 'points' && (
          <dl className={s.sums}>
            <div><dt>{t('kid.confirmReward.have')}</dt><dd>{balance}</dd></div>
            <div><dt>{t('kid.confirmReward.costs')}</dt><dd>−{cost}</dd></div>
            <div className={s.left}><dt>{t('kid.confirmReward.left')}</dt><dd>{balance - cost}</dd></div>
          </dl>
        )}
        {pay === 'saved' && <p className={s.line}>{t('kid.confirmReward.saved')}</p>}
        {pay === 'joy' && <p className={s.line}>{t('kid.confirmReward.joy', { count: cost })}</p>}
      </div>
      {error && <p className={kid.errorLine} role="alert">{error}</p>}
      <div className={kid.sheetActions}>
        <button type="button" className={kid.secondaryAction} onClick={onClose} disabled={busy}>{t('kid.confirmReward.cancel')}</button>
        <button type="button" className={kid.primaryAction} onClick={onConfirm} disabled={busy}>
          <Icon name="check" />
          {t('kid.confirmReward.confirm')}
        </button>
      </div>
    </Sheet>
  );
}
