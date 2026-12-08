// The wallpaper style of the wall display: a full-screen picture that changes
// every hour, the date and a large clock top left, everyone's chores bottom
// right.
import React, { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import clsx from 'clsx';
import type { BehaviourBadge, CalendarView, User, WallPhotos, Wallpaper } from '../types';
import { PointsTally } from '../components/Behaviours/Points';
import { ComingDays, TodayEvents } from './WallCalendar';
import { CategoryMark, HouseScope } from '../design';
import { isPersonColor } from '../design/types';
import type { PersonDay } from './AmbientDashboard';
import { DEFAULT_PHOTOS, driftFor, photoAt, shapesFor } from './WallpaperWall.data';
import { FunCard, WordCard, useWallAI } from '../components/WallFun/WallFun';
import styles from './WallpaperWall.module.css';

/** A picture on screen, and which turn of the rotation it came in on (its drift depends on that). */
interface Layer {
  pic: Wallpaper;
  turn: number;
}

/**
 * The picture on screen and the one it is fading over. A new picture is only
 * shown once it has loaded, so one that can't be fetched leaves the last.
 */
function useLoadedPicture(target: Layer | undefined) {
  const [layers, setLayers] = useState<Layer[]>([]);
  const url = target?.pic.url;
  useEffect(() => {
    if (!target) return;
    let alive = true;
    const img = new Image();
    img.onload = () => {
      if (alive) setLayers((prev) => (prev[prev.length - 1]?.pic.url === target.pic.url ? prev : [...prev.slice(-1), target]));
    };
    img.src = target.pic.url;
    return () => { alive = false; };
    // The list is re-read on every refresh; only a different picture matters.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [url]);
  return layers;
}

/** Loads the picture after this one in the background, so a slow tablet never shows a gap. */
function usePreload(url: string | undefined) {
  useEffect(() => {
    if (url) new Image().src = url;
  }, [url]);
}

interface Props {
  wallpapers: Wallpaper[];
  calendar: CalendarView | null;
  people: PersonDay[];
  /** One number a parent allowed per person; no behaviour names ever reach here. */
  badges?: BehaviourBadge[];
  /** How the pictures rotate and drift; the defaults until the server says. */
  photos?: WallPhotos;
  /** The wall is black for the night: the pictures stop changing and drifting. */
  asleep?: boolean;
  now: Date;
  onStart: () => void;
  /** A name was tapped: sign in as that person. */
  onPick: (user: User) => void;
}

/** A tablet's edge swipe goes back a page; on the wall there is nothing to go back to. */
function useNoSwipeBack() {
  useEffect(() => {
    const root = document.documentElement;
    const before = [root.style.overscrollBehavior, document.body.style.overscrollBehavior];
    root.style.overscrollBehavior = 'none';
    document.body.style.overscrollBehavior = 'none';
    return () => {
      root.style.overscrollBehavior = before[0];
      document.body.style.overscrollBehavior = before[1];
    };
  }, []);
}

export function WallpaperWall({ wallpapers, calendar, people, badges = [], photos = DEFAULT_PHOTOS, asleep = false, now, onStart, onPick }: Props) {
  const { t, i18n } = useTranslation();
  useNoSwipeBack();
  const lang = i18n.language;
  const [ai, setAi] = useWallAI();
  // While the wall is black the clock for the pictures stands still, so the
  // one on screen is the one it wakes to.
  const picNow = useRef(now);
  if (!asleep) picNow.current = now;
  const plan = photoAt(wallpapers, picNow.current, photos);
  const layers = useLoadedPicture(plan && { pic: plan.picture, turn: plan.turn });
  usePreload(plan?.next.url);
  const shown = layers[layers.length - 1]?.pic;
  // With no calendars the wall keeps its plain layout.
  const events = calendar?.configured ? calendar : null;
  const badgeFor = (id: number) => badges.find((b) => b.user_id === id);
  const shownBadges = people.filter((p) => badgeFor(p.user.id));
  const time = new Intl.DateTimeFormat(lang, { hour: 'numeric', minute: '2-digit' }).formatToParts(now);

  const start = (
    <button type="button" className={styles.start} onClick={(e) => { e.stopPropagation(); onStart(); }}>
      {t('wall.tapToStart')}
    </button>
  );
  const credit = shown && <p className={styles.credit}>{[shown.title, shown.credit].filter(Boolean).join(' · ')}</p>;

  return (
    <HouseScope mode="dark" persistent={false} className={styles.wall} onClick={onStart} data-testid="wallpaper-wall">
      {layers.map(({ pic, turn }) => {
        const d = driftFor(pic.id, turn);
        const style = {
          backgroundImage: `url("${pic.url}")`,
          '--pan-s': `${photos.interval_min * 60}s`, '--x0': d.x0, '--y0': d.y0, '--x1': d.x1, '--y1': d.y1,
        } as React.CSSProperties;
        return (
          <div key={pic.url} className={clsx(styles.picture, photos.pan && styles.pan, asleep && styles.still)} style={style} data-wallpaper={pic.id} data-pan={photos.pan ? 'on' : 'off'} aria-hidden />
        );
      })}
      <div className={styles.shade} aria-hidden />
      <button
        type="button"
        className={styles.refresh}
        aria-label={t('wall.refresh')}
        onClick={(e) => { e.stopPropagation(); window.location.reload(); }}
      >
        <svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
          <path d="M20 12a8 8 0 1 1-2.34-5.66" />
          <path d="M20 4v5h-5" />
        </svg>
      </button>

      <header className={styles.top}>
        <div className={styles.when}>
          <div className={styles.date}>{now.toLocaleDateString(lang, { weekday: 'long', month: 'long', day: 'numeric' })}</div>
          <time className={styles.clock} dateTime={now.toISOString()} data-testid="wall-clock">
            {time.map((part, i) => (part.type === 'dayPeriod' ? <small key={i}>{part.value}</small> : <React.Fragment key={i}>{part.value}</React.Fragment>))}
          </time>
          {ai?.summary && (
            <section className={styles.summary} aria-labelledby="wall-summary">
              <h2 id="wall-summary" className={styles.label}>{t('wall.summaryTitle')}</h2>
              <p className={styles.summaryText} data-testid="wall-summary">{ai.summary}</p>
            </section>
          )}
          {events && <TodayEvents view={events} now={now} />}
        </div>
        {(events || ai?.word || ai?.fun) && (
          <div className={styles.aside}>
            {events && start}
            {ai?.word && <WordCard wall={ai} tone="photo" isolate />}
            {ai?.fun && <FunCard key={ai.fun.text} wall={ai} onChange={setAi} tone="photo" isolate />}
          </div>
        )}
      </header>

      <footer className={styles.foot}>
        {events ? <ComingDays view={events} /> : <div className={styles.about}>{start}{credit}</div>}

        <div className={styles.right}>
        {people.length > 0 && (
          <section className={styles.chores} aria-labelledby="wall-chores">
            <h2 id="wall-chores" className={styles.label}>{t('wall.chores')}</h2>
            <ul className={clsx(styles.people, shownBadges.length > 0 && styles.peopleBadges)}>
              {people.map((p) => (
                <li key={p.user.id} className={styles.person}>
                  <button type="button" className={styles.name} onClick={(e) => { e.stopPropagation(); onPick(p.user); }}>
                    <i className={styles.dot} style={isPersonColor(p.user.color) ? { background: `var(--person-${p.user.color})` } : undefined} aria-hidden />
                    {p.user.name}
                  </button>
                  <span className={styles.shapes} aria-hidden>
                    {shapesFor(p.chores).map((s) => <CategoryMark key={s.key} cat={s.cat} done={s.done} className={styles.mark} />)}
                  </span>
                  <span className={styles.count}>
                    {p.total === 0 ? t('wall.nothingToday') : p.completed === p.total ? t('wall.allDone') : t('wall.count', { done: p.completed, total: p.total })}
                  </span>
                  {shownBadges.length > 0 && (() => {
                    const b = badgeFor(p.user.id);
                    if (!b) return <span aria-hidden />;
                    const bad = b.mode === 'net' && b.value < 0;
                    return (
                      <span className={clsx(styles.badge, bad && styles.badgeBad)} data-testid={`wall-badge-${p.user.id}`} role="img" aria-label={t('wall.behaviourBadge', { name: p.user.name, value: b.value })}>
                        <PointsTally kind={bad ? 'bad' : 'good'} value={Math.abs(b.value)} />
                      </span>
                    );
                  })()}
                </li>
              ))}
            </ul>
          </section>
        )}
          {events && credit}
        </div>
      </footer>
    </HouseScope>
  );
}
