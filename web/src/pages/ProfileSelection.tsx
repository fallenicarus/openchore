import React, { useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import clsx from 'clsx';
import { api, APIError } from '../api';
import { useAuth } from '../AuthContext';
import type { AuthProvider, ProfileReward, User } from '../types';
import {
  DayProgress, FamilyMember, HouseScope, Icon, SkinScope,
  resolveSkin, salutationFor, useMinuteClock, type Skin,
} from '../design';
import { BrandMark } from '../components/BrandMark/BrandMark';
import { HomeButton } from '../components/HomeButton/HomeButton';
import { PersonAvatar } from '../components/PersonAvatar/PersonAvatar';
import { PinGate } from '../components/PinPad/PinGate';
import { RewardConfirm } from '../components/RewardConfirm/RewardConfirm';
import { DoorRewards } from './DoorRewards';
import { SignInStep } from '../components/SignIn/SignInStep';
import { isLocked, useSignIn } from '../components/SignIn/useSignIn';
import {
  dayFraction, findUserBySlug, orderFamily, stripMembers, useFamilyToday, type PersonToday,
} from './ProfileSelection.data';
import styles from './ProfileSelection.module.css';

const AUTH_ERROR_KEYS: Record<string, string> = {
  not_linked: 'profile.authError.notLinked',
  wrong_account: 'profile.authError.wrongAccount',
  provider_error: 'profile.authError.providerError',
  provider_unavailable: 'profile.authError.providerUnavailable',
  invalid_state: 'profile.authError.invalidState',
  exchange_failed: 'profile.authError.exchangeFailed',
  session_required: 'profile.authError.sessionRequired',
  linked_to_other_profile: 'profile.authError.linkedToOther',
};

/* ---------------- Doors ---------------- */

// Hero sizing is layout, not theme: each skin's hero has its own footprint.
const HERO_CLASS: Record<Skin, string> = {
  sunroom: styles.heroArc,
  blocks: styles.heroShapes,
  tint: styles.heroRing,
};

function DoorMeta({ user, today }: { user: User; today?: PersonToday }) {
  const { t } = useTranslation();
  let left: string | null = null;
  let allDone = false;
  if (user.paused) left = t('entry.picker.paused');
  else if (today && today.total === 0) left = t('entry.picker.nothingToday');
  else if (today && today.done >= today.total) { left = t('entry.picker.allDone'); allDone = true; }
  else if (today) left = t('entry.picker.toGo', { count: today.total - today.done });
  const balance = today?.balance;
  if (left == null && balance == null) return <p className={styles.doorMeta} />;
  return (
    <p className={styles.doorMeta}>
      {left != null && <span className={clsx(allDone && styles.allDone)}>{left}</span>}
      {left != null && balance != null && <span aria-hidden>·</span>}
      {balance != null && (
        <span className={styles.balance} role="img" aria-label={t('design.points.label', { count: balance })}>
          <Icon name="star" fill />
          {balance}
        </span>
      )}
    </p>
  );
}

interface DoorProps {
  user: User;
  today?: PersonToday;
  now: number;
  disabled: boolean;
  onSelect: (u: User) => void;
  onReward: (u: User, r: ProfileReward) => void;
}

/** One person's door: drawn in their own skin inside the House frame. */
function Door({ user, today, now, disabled, onSelect, onReward }: DoorProps) {
  const { t } = useTranslation();
  const skin = resolveSkin(user.theme, user.age);
  return (
    <li className={styles.doorSlot}>
      <SkinScope skin={skin} color={user.color} door className={styles.door}>
        <PersonAvatar user={user} size="lg" />
        <h2 className={styles.doorName}>
          <button
            type="button"
            className={styles.doorBtn}
            onClick={() => onSelect(user)}
            disabled={disabled}
            aria-label={t('profile.selectProfile', { name: user.name })}
          >
            {user.name}
          </button>
          {isLocked(user) && (
            <span className={styles.lock} role="img" aria-label={t('profile.pinProtected')}>
              <Icon name="lock" />
            </span>
          )}
        </h2>
        <DoorMeta user={user} today={today} />
        {!user.paused && today?.rewards && today.balance != null && (
          <DoorRewards
            person={user.name}
            rewards={today.rewards}
            balance={today.balance}
            disabled={disabled}
            onPick={(r) => onReward(user, r)}
          />
        )}
        {/* Hold the hero's room while today's chores load, so the doors
            don't grow (and push the row below) when they arrive. */}
        {!user.paused && (!today || today.total > 0) && (
          <div className={styles.heroZone}>
            {today && (
              <div className={clsx(styles.hero, HERO_CLASS[skin])}>
                <DayProgress items={today.items} now={now} />
              </div>
            )}
          </div>
        )}
      </SkinScope>
    </li>
  );
}

interface GrownUpsDoorProps {
  parents: User[];
  disabled: boolean;
  onSelect: (u: User) => void;
}

/** The grown-ups share one House-styled door; each parent signs in from it. */
function GrownUpsDoor({ parents, disabled, onSelect }: GrownUpsDoorProps) {
  const { t } = useTranslation();
  return (
    <li className={clsx(styles.doorSlot, styles.grown)}>
      <span className={styles.stack} aria-hidden>
        {parents.slice(0, 3).map((p) => <PersonAvatar key={p.id} user={p} size="lg" />)}
      </span>
      <h2 className={clsx(styles.doorName, styles.grownName)}>
        <Icon name="lock" />
        {t('entry.picker.grownUps')}
      </h2>
      <p className={styles.doorMeta}>{t('entry.picker.grownUpsHint')}</p>
      <div className={styles.parents}>
        {parents.map((p) => (
          <button
            key={p.id}
            type="button"
            className={styles.parentBtn}
            onClick={() => onSelect(p)}
            disabled={disabled}
            aria-label={t('profile.selectProfile', { name: p.name })}
          >
            <PersonAvatar user={p} size="sm" />
            <span className={styles.parentName}>{p.name}</span>
            <Icon name="chev" />
          </button>
        ))}
      </div>
    </li>
  );
}

/* ---------------- Page ---------------- */

export const ProfileSelection: React.FC = () => {
  const { t, i18n } = useTranslation();
  const [users, setUsers] = useState<User[]>([]);
  const [providers, setProviders] = useState<AuthProvider[]>([]);
  const { user: me, signIn, session, signInOptions } = useAuth();
  const navigate = useNavigate();
  // /u/:slug: a link to one person's list (e.g. from a home dashboard).
  const { slug } = useParams<{ slug: string }>();
  const slugHandled = useRef(false);
  const [searchParams, setSearchParams] = useSearchParams();
  const clock = useMinuteClock();
  const [version, setVersion] = useState(0);
  const today = useFamilyToday(users, version);
  // Getting a reward straight from a kid's card.
  const [picked, setPicked] = useState<{ user: User; reward: ProfileReward } | null>(null);
  const [getting, setGetting] = useState(false);
  const [rewardError, setRewardError] = useState('');
  const [got, setGot] = useState('');
  useEffect(() => {
    if (!got) return;
    const timer = setTimeout(() => setGot(''), 6000);
    return () => clearTimeout(timer);
  }, [got]);
  // A personal (OIDC) session follows the system setting; a shared device
  // (or no session yet) follows the evening schedule.
  const persistent = session?.persistent ?? false;

  // Errors bounced back from an OIDC provider (/login?auth_error=...).
  const authError = searchParams.get('auth_error');
  const authErrorProvider = searchParams.get('provider');

  useEffect(() => {
    api.users.list().then(data => {
      setUsers(data);
      if (data.length === 0) {
        navigate('/setup');
      }
    }).catch(console.error);
    api.auth.providers().then(setProviders).catch(() => setProviders([]));
  }, [navigate]);

  const flow = useSignIn(providers, (auth) => {
    signIn(auth);
    navigate('/');
  });
  const { pendingUser, step, error, busy, providerName, reset } = flow;
  const startProvider = signInOptions.start_page === 'provider'
    ? providers.find(p => p.id === signInOptions.start_provider)
    : undefined;

  const handleSelect = (user: User) => {
    if (authError) setSearchParams({}, { replace: true });
    flow.select(user);
  };

  const pickReward = (user: User, reward: ProfileReward) => {
    setGot('');
    setRewardError('');
    setPicked({ user, reward });
  };
  const getReward = async () => {
    if (!picked || getting) return;
    const { user, reward } = picked;
    setGetting(true);
    setRewardError('');
    try {
      await api.rewards.redeemFromProfile(user.id, reward.id);
      setPicked(null);
      setGot(t('entry.picker.rewards.got', { person: user.name, name: reward.name }));
      setVersion(v => v + 1);
    } catch (e) {
      const code = e instanceof APIError ? e.data?.code : undefined;
      if (code === 'oidc_required') {
        // Only a linked account can say it's them: sign in first.
        setPicked(null);
        handleSelect(user);
      } else if (code === 'locked_out') {
        setRewardError(t('profile.lockedOut', { seconds: (e as APIError).data?.retry_after_seconds ?? 30 }));
      } else if (code !== 'pin_required') { // that one: they closed the PIN pad
        setRewardError(e instanceof APIError ? e.message : t('kid.errors.redemptionFailed'));
      }
    } finally {
      setGetting(false);
    }
  };

  // Open a /u/:slug link once: signed in as that person already, go to their
  // list; otherwise start their usual sign-in (straight in, PIN or linked
  // account), switching from whoever is on a shared device. A personal-device
  // (persistent) session, or an unknown slug, shows the picker instead, so a
  // parent's own phone isn't signed out by opening a kid's link.
  useEffect(() => {
    if (!slug || slugHandled.current || users.length === 0) return;
    slugHandled.current = true;
    const target = findUserBySlug(users, slug);
    if (!target) return;
    if (me?.id === target.id) navigate('/', { replace: true });
    else if (!me || !persistent) handleSelect(target);
  }, [slug, users, me, persistent, navigate]);

  const { kids, parents } = useMemo(() => orderFamily(users), [users]);

  if (users.length === 0) return null; // Let the redirect handle it

  /* ----- Signing in as one person ----- */
  if (pendingUser && step) {
    const content = (
      <div className={styles.signIn}>
        <button type="button" className={styles.back} onClick={reset}>
          <Icon name="back" />
          {t('profile.back')}
        </button>
        <SignInStep flow={flow} />
      </div>
    );

    // A kid signs in inside their own skin; grown-ups in the House frame.
    return pendingUser.role === 'child' ? (
      <SkinScope
        skin={resolveSkin(pendingUser.theme, pendingUser.age)}
        color={pendingUser.color}
        className={styles.screen}
      >
        {content}
      </SkinScope>
    ) : (
      <HouseScope persistent={persistent} className={styles.screen}>{content}</HouseScope>
    );
  }

  /* ----- Who's here? ----- */
  const now = dayFraction(clock);
  const locale = i18n.resolvedLanguage || undefined;
  const dateLabel = t('entry.picker.dateTime', {
    date: clock.toLocaleDateString(locale, { weekday: 'long', month: 'long', day: 'numeric' }),
    time: clock.toLocaleTimeString(locale, { hour: 'numeric', minute: '2-digit' }),
  });
  // Until today's chores arrive, hold the strip's room with the kids (who
  // nearly always have chores) so it doesn't push the footer down when it fills.
  const todayLoading = users.length > 0 && Object.keys(today).length === 0;
  const strip = todayLoading ? kids.filter(u => !u.paused) : stripMembers([...kids, ...parents], today);

  return (
    <HouseScope persistent={persistent} className={styles.screen}>
      <div className={styles.page}>
        <header className={styles.top}>
          <BrandMark />
          <time className={styles.date} dateTime={clock.toISOString()}>{dateLabel}</time>
        </header>

        <h1 className={styles.hello}>
          {t(`entry.picker.hello.${salutationFor(clock)}`)}{' '}
          <span>{t('entry.picker.whosHere')}</span>
        </h1>

        {authError && (
          <p className={styles.banner} role="alert">
            {t(AUTH_ERROR_KEYS[authError] ?? 'profile.authError.generic', {
              provider: authErrorProvider ? providerName(authErrorProvider) : '',
            })}
          </p>
        )}
        {error && (
          <p className={styles.banner} role="alert">{error}</p>
        )}

        {got && <p className={clsx(styles.banner, styles.good)} role="status">{got}</p>}

        <ul className={styles.doors} aria-label={t('entry.picker.doorsLabel')}>
          {kids.map(u => (
            <Door key={u.id} user={u} today={today[u.id]} now={now} disabled={busy} onSelect={handleSelect} onReward={pickReward} />
          ))}
          {parents.length > 0 && (
            <GrownUpsDoor parents={parents} disabled={busy} onSelect={handleSelect} />
          )}
        </ul>

        {strip.length > 0 && (
          <section
            className={clsx(styles.family, todayLoading && styles.familyPending)}
            aria-labelledby="family-today"
            aria-hidden={todayLoading || undefined}
          >
            <h2 id="family-today" className={styles.familyTitle}>{t('entry.picker.familyToday')}</h2>
            {todayLoading
              ? strip.map(u => <div key={u.id} className="oc-member" />)
              : strip.map(u => (
                <FamilyMember
                  key={u.id}
                  name={u.name}
                  color={u.color}
                  src={u.avatar_url || null}
                  done={today[u.id].done}
                  total={today[u.id].total}
                />
              ))}
          </section>
        )}

        <footer className={styles.foot}>
          {startProvider && (
            <a className={styles.wall} href={api.auth.oidcLoginURL(startProvider.id)}>
              <Icon name="lock" />
              {t('profile.continueWith', { provider: startProvider.name })}
            </a>
          )}
          <HomeButton signOut={false} />
        </footer>
      </div>
      {picked && (
        <SkinScope skin={resolveSkin(picked.user.theme, picked.user.age)} color={picked.user.color} glow={false}>
          <RewardConfirm
            offer={{
              name: picked.reward.name,
              icon: picked.reward.icon,
              cost: picked.reward.cost,
              pay: picked.reward.saved ? 'saved' : 'points',
              balance: today[picked.user.id]?.balance ?? 0,
            }}
            busy={getting}
            error={rewardError}
            onConfirm={getReward}
            onClose={() => { if (!getting) setPicked(null); }}
          />
          <PinGate />
        </SkinScope>
      )}
    </HouseScope>
  );
};
