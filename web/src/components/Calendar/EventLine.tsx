// One event: its calendar's colour, when it starts, what it is.
import { useTranslation } from 'react-i18next';
import type { CalendarEvent } from '../../types';
import { endOn, startOn } from '../../pages/WallCalendar.data';
import s from './EventLine.module.css';

export function EventLine({ event, day }: { event: CalendarEvent; day: string }) {
  const { t, i18n } = useTranslation();
  const at = startOn(event, day);
  const ends = endOn(event, day);
  const time = (d: Date) => d.toLocaleTimeString(i18n.language, { hour: 'numeric', minute: '2-digit' });
  const when = at ? time(at) : ends ? t('wall.until', { time: time(ends) }) : t('wall.allDay');
  return (
    <li className={s.line}>
      <i className={s.dot} style={{ background: event.color }} aria-hidden />
      <span className={s.when}>{when}</span>
      <span className={s.title}>{event.title}</span>
    </li>
  );
}
