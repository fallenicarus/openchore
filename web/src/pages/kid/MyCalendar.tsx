// The calendar on a person's own Today screen, when it's switched on for them:
// the rest of today, then the next few things.
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../../api';
import type { CalendarView } from '../../types';
import { EventLine } from '../../components/Calendar/EventLine';
import { comingDays, dayName, todayParts } from '../WallCalendar.data';
import panel from './ParentPanel.module.css';
import s from './MyCalendar.module.css';

const COMING_ROWS = 3;

export function MyCalendar({ refreshKey, now }: { refreshKey: number; now: Date }) {
  const { t, i18n } = useTranslation();
  const [view, setView] = useState<CalendarView | null>(null);

  useEffect(() => {
    let alive = true;
    // A failed read keeps what's on screen.
    const load = () => api.calendar.mine().then((v) => { if (alive) setView(v); }).catch(() => {});
    load();
    const id = setInterval(load, 5 * 60_000);
    return () => { alive = false; clearInterval(id); };
  }, [refreshKey]);

  if (!view?.visible || !view.configured) return null;

  const { next, rest } = todayParts(view, now);
  const today = next ? [next, ...rest] : rest;
  // Each later event once, on the first day it shows.
  const coming = comingDays(view)
    .flatMap(({ day, events }) => events.filter((e) => e.start_date === day).map((event) => ({ day, event })))
    .slice(0, COMING_ROWS);

  return (
    <section className={`${panel.card} ${s.card}`} aria-labelledby="my-calendar">
      <h2 id="my-calendar" className={s.heading}>{t('kid.calendar.title')}</h2>
      {today.length > 0
        ? <ul className={s.list}>{today.map((e, i) => <EventLine key={i} event={e} day={view.today} />)}</ul>
        : <p className={s.quiet}>{t('wall.nothingElse')}</p>}
      {coming.map(({ day, event }, i) => (
        <div key={i} className={s.coming}>
          <span className={s.quiet}>{dayName(day, i18n.language)}</span>
          <ul className={s.list}><EventLine event={event} day={day} /></ul>
        </div>
      ))}
      {view.stale && <p className={s.quiet} role="status">{t('wall.calendarStale')}</p>}
    </section>
  );
}
