// A person's own screens — Today, Week and Rewards — in their own skin.
// Kids and grown-ups alike: a parent's personal screen works the same way.
import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Link, Navigate, Route, Routes, useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { useTranslation } from 'react-i18next';
import { SkinScope, TabBar, useMinuteClock, type TabId } from '../../design';
import { useAuth } from '../../AuthContext';
import { useTheme } from '../../ThemeContext';
import { api } from '../../api';
import { PinGate } from '../../components/PinPad/PinGate';
import { RewardConfirm } from '../../components/RewardConfirm/RewardConfirm';
import type { DisplaySettings, ScheduledChore, TodayLayout } from '../../types';
import { useThemeSound } from '../../hooks/useThemeSound';
import { useTextToSpeech } from '../../hooks/useTextToSpeech';
import PinSettingsModal from '../../components/PinPad/PinSettingsModal';
import LinkedAccountsModal from '../../components/LinkedAccounts/LinkedAccountsModal';
import { choreView, gates, isDone, type ChoreView } from './choreView';
import { useKidData } from './useKidData';
import { TopBar, CAT_ORDER } from './parts';
import { TodayScreen } from './TodayScreen';
import { WeekScreen } from './WeekScreen';
import { RewardsScreen } from './RewardsScreen';
import { PhotoSheet } from './PhotoSheet';
import { MeSheet } from './MeSheet';
import { AccountSwitcher } from '../../components/AccountSwitcher/AccountSwitcher';
import { OwnTasksSheet } from './OwnTasksSheet';
import { CelebrationLayer } from './CelebrationLayer';
import { LayoutSwitch } from './ChoreTiles';
import { ParentPanel } from './ParentPanel';
import { BehaviourCard } from './BehaviourCard';
import { MyCalendar } from './MyCalendar';
import { DailyExtras } from './DailyExtras';
import { FarmSheet } from './farm/FarmSheet';
import { LeaderboardSheet } from './board/Leaderboard';
import { choreDomId } from './ChoreItem';
import { catFromCategory } from '../../design';
import { lateTickFloor } from '../../utils';
import s from './kid.module.css';

const HREFS: Record<TabId, string> = { today: '/', week: '/week', rewards: '/rewards' };

const ttsKey = (id: number) => `openchore_tts_${id}`;
const layoutKey = (id: number) => `openchore_layout_${id}`;
function readLayout(id: number): 'list' | 'grid' | null {
  try {
    const v = localStorage.getItem(layoutKey(id));
    return v === 'list' || v === 'grid' ? v : null;
  } catch { return null; }
}
const DEFAULT_DISPLAY: DisplaySettings = { today_layout_mode: 'parent', behaviours_on_today: true };
function readTts(id: number, age?: number): boolean {
  try {
    const saved = localStorage.getItem(ttsKey(id));
    if (saved !== null) return saved === '1';
  } catch { /* storage blocked */ }
  // Young readers get chores read aloud by default.
  return age !== undefined && age <= 7;
}

interface Celebrating { chore: ScheduledChore; points: number }

export const KidApp: React.FC = () => {
  const { t } = useTranslation();
  const { user, setUser, signOut, isAdmin, refresh } = useAuth();
  const { skin, color, setSkin, setColor } = useTheme();
  const { playComplete, playAllDone } = useThemeSound();
  const { speak, stop } = useTextToSpeech();
  // Switching person or signing out ends anything being read aloud.
  useEffect(() => stop, [stop]);
  const navigate = useNavigate();
  const location = useLocation();
  const [searchParams, setSearchParams] = useSearchParams();
  const now = useMinuteClock();

  const tab: TabId = location.pathname.startsWith('/week') ? 'week'
    : location.pathname.startsWith('/rewards') ? 'rewards' : 'today';
  // Bumped when the app comes back on screen, so panels outside useKidData reload too.
  const [resumeKey, setResumeKey] = useState(0);
  const onResume = useCallback(() => {
    refresh(); // a parent may have changed this person's layout
    setResumeKey(k => k + 1);
  }, [refresh]);
  const data = useKidData(user, { week: tab === 'week', rewards: tab === 'rewards', onResume });

  const [display, setDisplay] = useState<DisplaySettings>(DEFAULT_DISPLAY);
  useEffect(() => {
    if (!user) return;
    api.displaySettings().then(setDisplay).catch(() => {});
  }, [user?.id, resumeKey]);
  const [localLayout, setLocalLayout] = useState<'list' | 'grid' | null>(() => (user ? readLayout(user.id) : null));
  // A parent's choice, unless the family lets people switch list/grid
  // themselves; Big buttons are always a parent's call.
  const parentLayout: TodayLayout = user?.today_layout || 'list';
  const layout: TodayLayout = parentLayout === 'big' || display.today_layout_mode !== 'toggle'
    ? parentLayout
    : (localLayout ?? parentLayout);
  const canSwitch = display.today_layout_mode === 'toggle' && parentLayout !== 'big';
  const switchLayout = (v: 'list' | 'grid') => {
    setLocalLayout(v);
    if (!user) return;
    try { localStorage.setItem(layoutKey(user.id), v); } catch { /* storage blocked */ }
  };

  const [tts, setTts] = useState(() => (user ? readTts(user.id, user.age) : false));
  const [switchOpen, setSwitchOpen] = useState(false);
  const [meOpen, setMeOpen] = useState(false);
  const [pinOpen, setPinOpen] = useState(false);
  const [linkedOpen, setLinkedOpen] = useState(false);
  const [photoChore, setPhotoChore] = useState<ScheduledChore | null>(null);
  const [celebrating, setCelebrating] = useState<Celebrating | null>(null);
  // "My own tasks": open on the list (date undefined) or a new task for a day.
  const [ownTasks, setOwnTasks] = useState<{ date?: string } | null>(null);
  const [farmOpen, setFarmOpen] = useState(false);
  const [boardOpen, setBoardOpen] = useState(false);
  const [baseUrl, setBaseUrl] = useState('');

  // The household's public URL for QR links (a grown-up setting; kids fall
  // back to this device's origin).
  useEffect(() => {
    if (!user) return;
    api.admin.getSetting('base_url').then(d => setBaseUrl(d.value)).catch(() => {});
  }, [user]);

  // Back from linking a sign-in (?linked=<provider> or ?auth_error=...).
  useEffect(() => {
    const linked = searchParams.get('linked');
    const authError = searchParams.get('auth_error');
    if (!linked && !authError) return;
    if (linked) {
      refresh();
      data.showToast(t('linkedAccounts.linkedToast'));
    } else if (authError === 'linked_to_other_profile') {
      data.showToast(t('profile.authError.linkedToOther'));
    } else if (authError === 'pin_first') {
      data.showToast(t('profile.authError.pinFirst'));
    } else {
      data.showToast(t('linkedAccounts.linkFailed'));
    }
    setSearchParams({}, { replace: true });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [searchParams]);

  // --- Chore views ---
  const todayChores = useMemo(
    () => (data.chores ?? []).filter(c => c.date === data.today),
    [data.chores, data.today],
  );
  const { bonusOpen, requiredDone } = gates(todayChores);
  const lateFloor = lateTickFloor(data.today);
  const viewOf = useCallback((c: ScheduledChore): ChoreView => choreView(c, {
    now, today: data.today, bonusOpen, requiredDone, t, lateFloor, isParent: isAdmin,
  }), [now, data.today, bonusOpen, requiredDone, t, lateFloor, isAdmin]);

  // The whole day done: the skin's fanfare (not on first load).
  // Optional chores never hold up the fanfare (unless they're all there is).
  const expected = todayChores.some(c => c.category !== 'optional')
    ? todayChores.filter(c => c.category !== 'optional') : todayChores;
  const allDone = expected.length > 0 && expected.every(isDone);
  const prevDone = useRef<boolean | null>(null);
  useEffect(() => {
    if (data.chores == null) return;
    if (prevDone.current === false && allDone) playAllDone();
    prevDone.current = allDone;
  }, [allDone, data.chores, playAllDone]);

  const speakOrPlay = useCallback((text: string, audioUrl?: string) => {
    if (audioUrl) {
      new Audio(audioUrl).play().catch(() => speak(text));
      return;
    }
    speak(text);
  }, [speak]);

  const goToChore = useCallback((c: ScheduledChore) => {
    if (tab !== 'today') navigate('/');
    requestAnimationFrame(() => {
      const row = document.getElementById(choreDomId(c));
      row?.scrollIntoView({ block: 'center', behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' });
      row?.querySelector<HTMLButtonElement>('.oc-chore__check, [data-chore-tap]')?.focus({ preventScroll: true });
    });
  }, [tab, navigate]);

  // The first open chore in the order the screen shows (category, then due time).
  const findNext = useCallback((skipId: number): ScheduledChore | null => {
    for (const cat of CAT_ORDER) {
      for (const c of todayChores) {
        if (catFromCategory(c.category) !== cat || c.schedule_id === skipId) continue;
        const v = viewOf(c);
        if (v.state === 'todo' && v.canToggle) return c;
      }
    }
    return null;
  }, [todayChores, viewOf]);

  // The full celebration only when this tick finishes the day; any other
  // tick gets a short toast and the screen moves to the next chore.
  const celebrate = useCallback((chore: ScheduledChore) => {
    playComplete();
    const late = chore.expired && chore.expiry_penalty !== 'block';
    const points = late ? 0 : chore.points_value || 0;
    const finishesDay = expected.some(c => c.schedule_id === chore.schedule_id)
      && expected.every(c => c.schedule_id === chore.schedule_id || isDone(c));
    if (finishesDay) {
      setCelebrating({ chore, points });
      return;
    }
    data.showToast(points > 0 ? t('kid.chore.doneToast', { count: points }) : t('kid.chore.doneToastNoPoints'));
    const next = findNext(chore.schedule_id);
    if (next && tab === 'today') goToChore(next);
  }, [playComplete, expected, findNext, goToChore, tab, data, t]);

  const onToggle = useCallback(async (c: ScheduledChore, view: ChoreView) => {
    const result = await data.toggle(c, { retry: view.retry });
    if (result.needsPhoto) setPhotoChore(c);
    if (result.finished && result.late && !isAdmin) {
      // A late tick waits for a grown-up: no points to celebrate yet.
      playComplete();
      data.showToast(t('kid.chore.lateSent'));
    } else if (result.finished) celebrate(c);
  }, [data, celebrate, isAdmin, playComplete, t]);

  // The next thing to do after a celebration: the first open chore in order.
  const nextChore = useMemo(
    () => (celebrating ? findNext(celebrating.chore.schedule_id) : null),
    [celebrating, findNext],
  );



  const onPhotoDone = useCallback(async () => {
    const c = photoChore;
    setPhotoChore(null);
    if (!c) return;
    await data.refreshAll();
    if (c.completed) return;
    if (c.date < data.today && !isAdmin) data.showToast(t('kid.chore.lateSent'));
    else celebrate(c);
  }, [photoChore, data, celebrate, isAdmin, t]);

  const setTtsPref = (on: boolean) => {
    if (!user) return;
    setTts(on);
    try { localStorage.setItem(ttsKey(user.id), on ? '1' : '0'); } catch { /* storage blocked */ }
    if (!on) stop();
  };

  const logout = async () => {
    await signOut();
    navigate('/login');
  };

  const toManage = () => navigate('/admin/dashboard');

  if (!user) return null;

  const topBar = (
    <TopBar
      user={user}
      balance={data.points?.balance ?? 0}
      onSwitch={() => setSwitchOpen(true)}
      onManage={isAdmin ? toManage : undefined}
    />
  );
  const onOwnTasks = (date?: string) => setOwnTasks({ date });
  const shared = { user, data, topBar, viewOf, tts, onToggle, onPhoto: setPhotoChore, onSpeak: speakOrPlay, onOwnTasks };

  return (
    <SkinScope skin={skin} color={color} className={s.root}>
      <main className={s.main}>
        <Routes>
          <Route index element={(
            <TodayScreen
              {...shared}
              now={now}
              onFarm={() => setFarmOpen(true)}
              onBoard={() => setBoardOpen(true)}
              layout={layout}
              layoutSwitch={canSwitch ? <LayoutSwitch value={layout === 'grid' ? 'grid' : 'list'} onChange={switchLayout} /> : undefined}
              panel={<>
                <DailyExtras key={`extras-${user.id}`} refreshKey={resumeKey} isAdmin={isAdmin} />
                {isAdmin ? (
                  <ParentPanel
                    me={user}
                    showBehaviours={display.behaviours_on_today}
                    refreshKey={resumeKey}
                    onChanged={() => { data.refreshAll(); }}
                  />
                ) : user.behaviours_visible ? (
                  <BehaviourCard key={user.id} me={user} refreshKey={resumeKey} onChanged={() => { data.refreshAll(); }} />
                ) : null}
                <MyCalendar key={`cal-${user.id}`} refreshKey={resumeKey} now={now} />
              </>}
            />
          )} />
          <Route path="week" element={<WeekScreen {...shared} />} />
          <Route path="rewards" element={<RewardsScreen user={user} data={data} topBar={topBar} onRedeemed={playComplete} onFarm={() => setFarmOpen(true)} />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </main>

      <TabBar
        active={tab}
        hrefs={HREFS}
        position="fixed"
        className={s.tabs}
        renderLink={({ tab: id, href, ...p }) => <Link key={id} to={href} {...p} />}
      />

      {data.toast && <div className={s.toast} role="status">{data.toast}</div>}

      {switchOpen && (
        <AccountSwitcher
          onClose={() => setSwitchOpen(false)}
          onSettings={() => { setSwitchOpen(false); setMeOpen(true); }}
        />
      )}

      {meOpen && (
        <MeSheet
          user={user}
          skin={skin}
          isAdmin={isAdmin}
          tts={tts}
          onClose={() => setMeOpen(false)}
          onSkin={(x) => { setSkin(x).catch(() => data.showToast(t('kid.errors.couldntSave'))); }}
          onColor={(c) => { setColor(c).catch(() => data.showToast(t('kid.errors.couldntSave'))); }}
          onAvatar={async (url) => {
            try {
              const updated = await api.users.updateAvatar(user.id, url);
              setUser({ ...user, ...updated });
            } catch (e) {
              console.error('Failed to update avatar:', e);
              data.showToast(t('kid.errors.couldntSave'));
            }
          }}
          onTts={setTtsPref}
          onPin={() => { setMeOpen(false); setPinOpen(true); }}
          onLinked={() => { setMeOpen(false); setLinkedOpen(true); }}
          onManage={toManage}
          onSignOut={logout}
        />
      )}

      {pinOpen && (
        <PinSettingsModal
          userId={user.id}
          hasPin={user.has_pin}
          pinLength={user.pin_length}
          pictures={user.pin_pictures}
          onClose={() => setPinOpen(false)}
          onChanged={(hasPin, pinLength, pictures) => setUser({ ...user, has_pin: hasPin, pin_length: pinLength, pin_pictures: pictures })}
        />
      )}

      {linkedOpen && (
        <LinkedAccountsModal
          user={user}
          self
          onClose={() => setLinkedOpen(false)}
          onChanged={(providers) => setUser({ ...user, auth_providers: providers })}
          onSignedOutEverywhere={logout}
        />
      )}

      {farmOpen && <FarmSheet user={user} data={data} onClose={() => setFarmOpen(false)} />}
      {boardOpen && <LeaderboardSheet user={user} initial={data.leaderboard} onClose={() => setBoardOpen(false)} />}

      {ownTasks && (
        <OwnTasksSheet
          today={data.today}
          startWith={ownTasks.date ? { date: ownTasks.date } : null}
          onClose={() => setOwnTasks(null)}
          onChanged={() => { data.refreshAll(); }}
        />
      )}

      {photoChore && (
        <PhotoSheet
          chore={photoChore}
          userId={user.id}
          baseUrl={baseUrl}
          onClose={() => setPhotoChore(null)}
          onComplete={onPhotoDone}
        />
      )}

      {celebrating && (
        <CelebrationLayer
          points={celebrating.points}
          title={celebrating.chore.title}
          streak={data.streak?.current_streak}
          next={nextChore?.title}
          onNext={() => {
            setCelebrating(null);
            if (nextChore) goToChore(nextChore);
          }}
          onBack={() => setCelebrating(null)}
        />
      )}

      {data.confirming && (
        <RewardConfirm
          offer={data.confirming.offer}
          onConfirm={() => data.confirming?.answer(true)}
          onClose={() => data.confirming?.answer(false)}
        />
      )}
      <PinGate />
    </SkinScope>
  );
};
