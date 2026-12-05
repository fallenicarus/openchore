// One event: its calendar's colour, when it starts, what it is.
import { useTranslation } from 'react-i18next';
import type { CalendarEvent } from '../../types';
import { startOn } from '../../pages/WallCalendar.data';
import s from './EventLine.module.css';

export function EventLine({ event, day }: { event: CalendarEvent; day: string }) {
  const { t, i18n } = useTranslation();
  const at = startOn(event, day);
  return (
    <li className={s.line}>
      <i className={s.dot} style={{ background: event.color }} aria-hidden />
      <span className={s.when}>{at ? at.toLocaleTimeString(i18n.language, { hour: 'numeric', minute: '2-digit' }) : t('wall.allDay')}</span>
      <span className={s.title}>{event.title}</span>
    </li>
  );
}
