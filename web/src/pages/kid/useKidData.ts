// Data and actions behind a person's own screens (Today, Week, Rewards).
// The business rules live on the server; this keeps the old dashboard's
// client behaviour: double-tap guards, photo flow fallbacks,
// optimistic auto-save and the same error toasts.
import { useCallback, useEffect, useRef, useState, useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { api, APIError } from '../../api';
import type {
  Farm, FriendGift, GoalCelebration, Leaderboard, Pet, PetPick, PointsData, RedemptionHistory, Reward, ScheduledChore, User, UserStreakData,
} from '../../types';
import { lateTickFloor, localDateStr } from '../../utils';
import { siblingTook } from '../../choreRules';
import { sortChores } from './choreView';
import { choreGain, choreShare, isJoyCare, newRulesOf } from './farm/petRules.data';
import { errorText } from '../../components/PinPad/errorText';
import type { RewardOffer } from '../../components/RewardConfirm/RewardConfirm';
import type { ReactionEvent } from './farm/PetReaction';

export interface ToggleResult {
  /** The chore was finished (show the celebration). */
  finished?: boolean;
  /** A photo is needed first: open the photo sheet. */
  needsPhoto?: boolean;
  /** An earlier day ticked off late: it waits for a grown-up (kids). */
  late?: boolean;
}

/** Monday (YYYY-MM-DD) of the week holding `day`. */
function weekStart(day: string): string {
  const d = new Date(`${day}T00:00:00`);
  d.setDate(d.getDate() - ((d.getDay() + 6) % 7));
  return localDateStr(d);
}

export function useKidData(user: User | null, opts: {
  week: boolean;
  rewards: boolean;
  /** Also run when the app comes back on screen (e.g. parent's approvals). */
  onResume?: () => void;
}) {
  const { t } = useTranslation();
  const userId = user?.id;
  const [today, setToday] = useState(() => localDateStr(new Date()));
  const [chores, setChores] = useState<ScheduledChore[] | null>(null);
  const [weekChores, setWeekChores] = useState<ScheduledChore[] | null>(null);
  const [streak, setStreak] = useState<UserStreakData | null>(null);
  const [points, setPoints] = useState<PointsData | null>(null);
  const [rewards, setRewards] = useState<Reward[] | null>(null);
  const [redemptions, setRedemptions] = useState<RedemptionHistory[]>([]);
  const [people, setPeople] = useState<User[]>([]);
  const [farm, setFarm] = useState<Farm | null>(null);
  const [leaderboard, setLeaderboard] = useState<Leaderboard | null>(null);
  // Friend families' animals here on a playdate, treats sent today, and reached team goals.
  const [visitors, setVisitors] = useState<Pet[]>([]);
  const [gifts, setGifts] = useState<FriendGift[]>([]);
  const [goalCelebrations, setGoalCelebrations] = useState<GoalCelebration[]>([]);
  const [togglingIds, setTogglingIds] = useState<Set<number>>(new Set());
  const [toast, setToast] = useState<string | null>(null);
  const toastTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);

  const showToast = useCallback((message: string) => {
    setToast(message);
    clearTimeout(toastTimer.current);
    toastTimer.current = setTimeout(() => setToast(null), 3000);
  }, []);
  useEffect(() => () => clearTimeout(toastTimer.current), []);

  // Roll over at midnight so a tablet left on Today shows the new day.
  useEffect(() => {
    const id = setInterval(() => {
      const d = localDateStr(new Date());
      setToday(prev => (prev === d ? prev : d));
    }, 60_000);
    return () => clearInterval(id);
  }, []);

  const loadChores = useCallback(async () => {
    if (!userId) return;
    try {
      setChores(sortChores(await api.users.getChores(userId, 'daily', today)));
    } catch (e) {
      console.error(e);
      setChores(prev => prev ?? []);
    }
  }, [userId, today]);

  const loadWeek = useCallback(async () => {
    if (!userId) return;
    try {
      // On a Monday yesterday is last week, but it can still be put right:
      // the Week tab shows it ahead of this week.
      const floor = lateTickFloor(today);
      const [week, before] = await Promise.all([
        api.users.getChores(userId, 'weekly', today),
        floor < weekStart(today) ? api.users.getChores(userId, 'daily', floor) : Promise.resolve([]),
      ]);
      setWeekChores(sortChores([...before, ...week]));
    } catch (e) {
      console.error(e);
      setWeekChores(prev => prev ?? []);
    }
  }, [userId, today]);

  const loadExtras = useCallback(async (): Promise<Farm | null | undefined> => {
    if (!userId) return undefined;
    try {
      const [s, p, f, lb, v] = await Promise.all([
        api.streaks.getForUser(userId),
        api.points.getForUser(userId),
        api.pets.farm().catch(() => null),
        api.leaderboard.get().catch(() => null),
        api.friends.visitors().catch(() => null),
      ]);
      setVisitors(v?.visitors ?? []);
      setGifts(v?.gifts ?? []);
      setGoalCelebrations(v?.goal_celebrations ?? []);
      setStreak(s);
      setPoints(p);
      setFarm(f);
      setLeaderboard(lb);
      return f;
    } catch (e) {
      console.error(e);
      return undefined;
    }
  }, [userId]);

  const loadRewards = useCallback(async () => {
    if (!userId) return;
    try {
      const [r, h] = await Promise.all([api.rewards.list(), api.rewards.listRedemptions(userId)]);
      setRewards(r);
      setRedemptions(h);
    } catch (e) {
      console.error(e);
      setRewards(prev => prev ?? []);
    }
  }, [userId]);

  useEffect(() => { loadChores(); }, [loadChores]);
  useEffect(() => { loadExtras(); }, [loadExtras]);
  useEffect(() => { if (opts.week) loadWeek(); }, [opts.week, loadWeek]);
  useEffect(() => { if (opts.rewards) loadRewards(); }, [opts.rewards, loadRewards]);

  // Back on screen (tablet woken, PWA reopened, tab switched back): what's
  // shown may be hours old, so roll the day over and fetch everything the
  // open tab shows. Throttled: focus and visibilitychange often fire together.
  const resumeRef = useRef<() => void>(() => {});
  resumeRef.current = () => {
    if (!userId) return;
    const d = localDateStr(new Date());
    if (d !== today) {
      setToday(d); // the loaders follow the new day by themselves
      return;
    }
    loadChores();
    loadExtras();
    if (opts.week) loadWeek();
    if (opts.rewards) loadRewards();
    opts.onResume?.();
  };
  useEffect(() => {
    let last = 0;
    const resume = () => {
      if (document.visibilityState !== 'visible') return;
      const at = Date.now();
      if (at - last < 2000) return;
      last = at;
      resumeRef.current();
    };
    // pageshow covers a page restored from the back/forward cache.
    document.addEventListener('visibilitychange', resume);
    window.addEventListener('focus', resume);
    window.addEventListener('pageshow', resume);
    return () => {
      document.removeEventListener('visibilitychange', resume);
      window.removeEventListener('focus', resume);
      window.removeEventListener('pageshow', resume);
    };
  }, []);
  // Family pots show each contributor in their colour: the profile list is
  // public and carries everyone's colour key.
  const hasPot = !!points?.active_commitments.some(c => c.pool);
  useEffect(() => {
    if (!hasPot || people.length) return;
    api.users.list().then(setPeople).catch(() => {});
  }, [hasPot, people.length]);

  const reloadChores = useCallback(async () => {
    await Promise.all([loadChores(), opts.week ? loadWeek() : Promise.resolve()]);
  }, [loadChores, loadWeek, opts.week]);

  const refreshAll = useCallback(async () => {
    const [, f] = await Promise.all([reloadChores(), loadExtras()]);
    return f;
  }, [reloadChores, loadExtras]);

  // New pet rules: a ticked chore feeds and heals the animal; Today shows
  // what it gave (the meters' change, or the chore's share if unknown).
  const [petGain, setPetGain] = useState<ReactionEvent | null>(null);
  const farmRef = useRef(farm);
  farmRef.current = farm;
  const choresRef = useRef(chores);
  choresRef.current = chores;

  const togglingRef = useRef(togglingIds);
  togglingRef.current = togglingIds;

  /**
   * Tap on a chore's check. Completes or uncompletes it, and reports whether
   * the photo sheet or the celebration should open.
   */
  const toggle = useCallback(async (chore: ScheduledChore, opts2: { retry?: boolean } = {}): Promise<ToggleResult> => {
    // Today, or an earlier day remembered late (the server decides how far
    // back and whether it waits for a grown-up). Never a day still to come.
    if (chore.date > today) return {};
    const late = chore.date < today;
    // A first-come chore a sibling took is theirs: unchecking it here would
    // undo their work and points, so only they or a parent can, and while
    // theirs waits for a grown-up nobody else can do it.
    // (The row is read-only then; this is the backstop, retry included.)
    const sibling = siblingTook(chore);
    if (sibling) {
      showToast(t(sibling.waiting ? 'kid.chore.siblingTaking' : 'kid.chore.siblingDid', { name: sibling.name }));
      return {};
    }
    // Double-tap guard: drop taps while a request for this chore is in flight.
    if (togglingRef.current.has(chore.schedule_id)) return {};
    setTogglingIds(prev => new Set(prev).add(chore.schedule_id));
    try {
      if (chore.completed && !opts2.retry) {
        await api.chores.uncomplete(chore.schedule_id, chore.date);
        await refreshAll();
        return {};
      }
      if (opts2.retry) {
        // A grown-up said no: clear that try, then start a fresh one.
        await api.chores.uncomplete(chore.schedule_id, chore.date);
      }
      const needsPhoto = chore.requires_photo && (chore.photo_source || 'child') === 'child';
      try {
        // With a photo required this may still succeed: the server revives an
        // earlier completion from today (kept so an accidental uncheck and
        // recheck doesn't lose the photo). Otherwise it answers 400 "photo
        // required" and the photo sheet opens.
        await api.chores.complete(chore.schedule_id, chore.date);
      } catch (e) {
        if (needsPhoto && e instanceof APIError && e.status === 400) {
          if (opts2.retry) await refreshAll();
          return { needsPhoto: true };
        }
        throw e;
      }
      const before = farmRef.current;
      const rules = newRulesOf(before);
      const mineBefore = before?.pets.find(p => p.user_id === userId) ?? null;
      const after = await refreshAll();
      if (rules && mineBefore && !late) {
        const mineAfter = after?.pets.find(p => p.user_id === userId) ?? null;
        const todays = (choresRef.current ?? []).filter(c => c.date === chore.date);
        const share = choreShare(todays, chore.schedule_id, rules, mineBefore.health);
        // Only chores that count give anything (Optional and Bonus don't).
        const gain = share ? choreGain(mineBefore, mineAfter, share) : null;
        if (gain) setPetGain({ kind: 'chore', key: Date.now(), deltas: gain });
      }
      return { finished: true, late };
    } catch (err) {
      if (late && err instanceof APIError && err.status === 422) {
        // Too far back to tick off late: say so (the server's words).
        showToast(err.data?.error ? String(err.data.error) : t('kid.errors.couldntSave'));
      } else if (err instanceof APIError && (err.status === 400 || err.status === 422)) {
        // Validation errors surface through more specific paths (the photo sheet).
        console.error(err);
      } else {
        console.error(err);
        showToast(err instanceof APIError && err.data?.error ? String(err.data.error) : t('kid.errors.couldntSave'));
      }
      return {};
    } finally {
      setTogglingIds(prev => {
        if (!prev.has(chore.schedule_id)) return prev;
        const next = new Set(prev);
        next.delete(chore.schedule_id);
        return next;
      });
    }
  }, [today, refreshAll, showToast, t, userId]);

  // --- Rewards and goals ---

  const commitmentFor = useCallback(
    (rewardId: number) => points?.active_commitments.find(c => c.reward_id === rewardId) ?? null,
    [points],
  );

  const [redeemingId, setRedeemingId] = useState<number | null>(null);
  const [redeemedId, setRedeemedId] = useState<number | null>(null);
  const [savingTowardId, setSavingTowardId] = useState<number | null>(null);
  const [busyGoals, setBusyGoals] = useState<Set<number>>(new Set());

  const markGoal = (id: number, on: boolean) => setBusyGoals(prev => {
    const next = new Set(prev);
    if (on) next.add(id); else next.delete(id);
    return next;
  });

  // "Get this reward?": the pop-up that has to be answered first.
  const [confirming, setConfirming] = useState<{ offer: RewardOffer; answer: (yes: boolean) => void } | null>(null);
  const confirmReward = useCallback((offer: RewardOffer) => new Promise<boolean>(resolve => {
    setConfirming({ offer, answer: yes => { setConfirming(null); resolve(yes); } });
  }), []);

  /** Returns true when the reward was redeemed. */
  const redeem = useCallback(async (reward: Reward, pet?: PetPick): Promise<boolean> => {
    if (!points) return false;
    const commitment = commitmentFor(reward.id);
    const funded = commitment?.pool
      ? commitment.pool.amount_saved >= commitment.pool.target_cost
      : commitment ? commitment.amount_saved >= commitment.target_cost : false;
    // New pet rules: a treat or play is paid with joy, not points.
    const rules = newRulesOf(farm);
    const joyCare = isJoyCare(reward, rules);
    if (!joyCare && !commitment && points.balance < reward.effective_cost) return false;
    if (commitment && !funded) return false;
    // Rewards with something to pick were confirmed on their own sheet.
    if (!pet && !await confirmReward({
      name: reward.name,
      icon: reward.icon,
      cost: joyCare ? rules?.treat_play_cost ?? 0 : reward.effective_cost,
      pay: joyCare ? 'joy' : commitment ? 'saved' : 'points',
      balance: points.balance,
    })) return false;
    setRedeemingId(reward.id);
    try {
      await api.rewards.redeem(reward.id, pet);
      setRedeemedId(reward.id);
      // Pet care shows the animal's reaction instead.
      if (!reward.pet_action) showToast(t('kid.rewards.redeemedToast', { name: reward.name }));
      await Promise.all([loadExtras(), loadRewards()]);
      setTimeout(() => setRedeemedId(prev => (prev === reward.id ? null : prev)), 2000);
      return true;
    } catch (e) {
      console.error('Redeem error:', e);
      showToast(errorText(e, t, t('kid.errors.redemptionFailed')));
      return false;
    } finally {
      setRedeemingId(null);
    }
  }, [points, farm, commitmentFor, confirmReward, showToast, loadExtras, loadRewards, t]);

  const saveToward = useCallback(async (reward: Reward) => {
    if (!points) return;
    // Personal goals occupy a single slot; shared rewards stack freely.
    if (!reward.shareable && points.active_commitments.some(c => !c.shared_pool_id)) {
      showToast(t('kid.errors.alreadyHasGoal'));
      return;
    }
    setSavingTowardId(reward.id);
    try {
      await api.commitments.commit(reward.id, 0);
      showToast(reward.shareable
        ? t('kid.goal.joinedToast', { name: reward.name })
        : t('kid.goal.savingToast', { name: reward.name }));
      await loadExtras();
    } catch (e) {
      console.error('Save toward error:', e);
      showToast(errorText(e, t, t('kid.errors.couldNotStartSaving')));
    } finally {
      setSavingTowardId(null);
    }
  }, [points, showToast, loadExtras, t]);

  /** Returns true when the points went in. */
  const contribute = useCallback(async (commitmentId: number, raw: string): Promise<boolean> => {
    if (!points) return false;
    const amount = parseInt(raw, 10);
    if (!Number.isFinite(amount) || amount <= 0) {
      showToast(t('kid.errors.enterPoints'));
      return false;
    }
    if (amount > points.balance) {
      showToast(t('kid.errors.notEnoughPoints', { balance: points.balance }));
      return false;
    }
    markGoal(commitmentId, true);
    try {
      await api.commitments.contribute(commitmentId, amount);
      await loadExtras();
      showToast(t('kid.goal.savedMore', { count: amount }));
      return true;
    } catch (e) {
      console.error('Contribute error:', e);
      showToast(errorText(e, t, t('kid.errors.couldNotSave')));
      return false;
    } finally {
      markGoal(commitmentId, false);
    }
  }, [points, showToast, loadExtras, t]);

  // The slider moves in steps; only where it comes to rest is saved, so a
  // PIN is asked for once.
  const autoSaves = useRef(new Map<number, { timer: ReturnType<typeof setTimeout>; save: () => void }>());
  // Leaving the screens saves what the slider was left at.
  useEffect(() => {
    const pending = autoSaves.current;
    return () => pending.forEach(p => { clearTimeout(p.timer); p.save(); });
  }, []);
  const setAutoContribute = useCallback((commitmentId: number, percent: number) => {
    // Optimistic so the slider feels responsive.
    setPoints(prev => prev && ({
      ...prev,
      active_commitments: prev.active_commitments.map(c =>
        c.id === commitmentId ? { ...c, auto_contribute_percent: percent } : c),
    }));
    clearTimeout(autoSaves.current.get(commitmentId)?.timer);
    const save = async () => {
      autoSaves.current.delete(commitmentId);
      try {
        await api.commitments.setAutoContribute(commitmentId, percent);
      } catch (e) {
        console.error('Auto-contribute error:', e);
        showToast(errorText(e, t, t('kid.errors.couldNotSave')));
        await loadExtras();
      }
    };
    autoSaves.current.set(commitmentId, { save, timer: setTimeout(save, 500) });
  }, [loadExtras, showToast, t]);

  const breakCommitment = useCallback(async (commitmentId: number, shared: boolean) => {
    if (!window.confirm(shared ? t('kid.goal.leaveConfirm') : t('kid.goal.stopConfirm'))) return;
    markGoal(commitmentId, true);
    try {
      await api.commitments.break(commitmentId);
      await loadExtras();
      showToast(shared ? t('kid.goal.leftToast') : t('kid.goal.stoppedToast'));
    } catch (e) {
      console.error('Break commitment error:', e);
      showToast(errorText(e, t, t('kid.errors.couldNotCancelGoal')));
    } finally {
      markGoal(commitmentId, false);
    }
  }, [showToast, loadExtras, t]);

  // The farm as a signed-in person sees it: the family's animals, with the
  // winner's ribbon taken from the full leaderboard (friends included; the
  // public farm only knows the household's own), plus friends' animals here
  // on a playdate.
  const farmPets = useMemo(() => {
    const winners = new Set((leaderboard?.entries ?? []).filter(e => e.winner && e.user_id).map(e => e.user_id));
    const own = (farm?.pets ?? []).map(p => (leaderboard?.enabled ? { ...p, ribbon: winners.has(p.user_id) } : p));
    return [...own, ...visitors];
  }, [farm, leaderboard, visitors]);

  return {
    today, chores, weekChores, streak, points, rewards, redemptions, people,
    farm, myPet: farm?.pets.find(p => p.user_id === userId) ?? null,
    /** The New pet rules when in force (null = Classic). */
    petRules: newRulesOf(farm),
    petGain,
    leaderboard, visitors, gifts, goalCelebrations, farmPets,
    togglingIds, toast, showToast,
    reloadChores, refreshAll, loadRewards, loadExtras, toggle,
    confirming, commitmentFor, redeem, redeemingId, redeemedId, saveToward, savingTowardId,
    contribute, setAutoContribute, breakCommitment, busyGoals,
  };
}

export type KidData = ReturnType<typeof useKidData>;
