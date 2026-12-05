// The calendar on the wallpaper wall: the next event and the rest of today
// under the clock, the coming days bottom left.
import { useTranslation } from 'react-i18next';
import type { CalendarEvent, CalendarView } from '../types';
import { EventLine } from '../components/Calendar/EventLine';
import { comingDays, dayName, shareRows, todayParts } from './WallCalendar.data';
import s from './WallCalendar.module.css';

/** The most rows shown before "+n more", so a busy day can't push others off. */
const TODAY_ROWS = 3;
const DAY_ROWS = 3;
/** Rows the six coming days share; fits a 768 px tall screen. */
const COMING_ROWS = 9;

function Rows({ events, day, max }: { events: CalendarEvent[]; day: string; max: number }) {
  const { t } = useTranslation();
  return (
    <>
      {events.slice(0, max).map((e, i) => <EventLine key={i} event={e} day={day} />)}
      {events.length > max && <li className={s.quiet}>{t('wall.more', { count: events.length - max })}</li>}
    </>
  );
}

export function TodayEvents({ view, now }: { view: CalendarView; now: Date }) {
  const { t } = useTranslation();
  const { next, rest } = todayParts(view, now);
  return (
    <div className={s.today} data-testid="wall-today">
      {next && (
        <>
          <h2 className={s.label}>{t('wall.next')}</h2>
          <ul className={`${s.list} ${s.next}`}><EventLine event={next} day={view.today} /></ul>
        </>
      )}
      {rest.length > 0 && (
        <>
          <h2 className={s.label}>{t(next ? 'wall.laterToday' : 'wall.today')}</h2>
          <ul className={s.list}><Rows events={rest} day={view.today} max={TODAY_ROWS} /></ul>
        </>
      )}
      {!next && rest.length === 0 && <p className={s.quiet}>{t('wall.nothingElse')}</p>}
      {view.stale && <p className={s.stale} role="status">{t('wall.calendarStale')}</p>}
    </div>
  );
}

export function ComingDays({ view }: { view: CalendarView }) {
  const { t, i18n } = useTranslation();
  const days = comingDays(view);
  const rows = shareRows(days.map((d) => d.events.length), COMING_ROWS, DAY_ROWS);
  return (
    <section className={s.coming} aria-labelledby="wall-coming" data-testid="wall-coming">
      <h2 id="wall-coming" className={s.label}>{t('wall.comingDays')}</h2>
      {days.map(({ day, events }, i) => (
        <div key={day} className={s.day}>
          <h3 className={s.dayName}>
            {dayName(day, i18n.language)}
            {events.length > rows[i] && <small title={t('wall.more', { count: events.length - rows[i] })}> +{events.length - rows[i]}</small>}
          </h3>
          <ul className={s.list}>
            {events.length === 0
              ? <li className={s.quiet}>{t('wall.nothingPlanned')}</li>
              : events.slice(0, rows[i]).map((e, n) => <EventLine key={n} event={e} day={day} />)}
          </ul>
        </div>
      ))}
    </section>
  );
}
