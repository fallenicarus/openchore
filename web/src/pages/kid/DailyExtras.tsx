// On a person's own Today screen: their coach note, the word of the day and
// the joke or riddle. Each is left out when it wasn't written today.
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api } from '../../api';
import { FunCard, WordCard, useWallAI } from '../../components/WallFun/WallFun';
import panel from './ParentPanel.module.css';
import s from './MyCalendar.module.css';

export function DailyExtras({ refreshKey, isAdmin }: { refreshKey: number; isAdmin: boolean }) {
  const { t } = useTranslation();
  const [wall, setWall] = useWallAI();
  const [note, setNote] = useState('');

  useEffect(() => {
    let alive = true;
    // A failed read keeps what's on screen.
    api.wallAI.coach().then((c) => { if (alive) setNote(c.note); }).catch(() => {});
    return () => { alive = false; };
  }, [refreshKey]);

  return (
    <>
      {note && (
        <section className={`${panel.card} ${s.card}`} aria-labelledby="coach-note">
          <h2 id="coach-note" className={s.heading}>{t('kid.coach.title')}</h2>
          <p className={s.coach} data-testid="coach-note">{note}</p>
        </section>
      )}
      {wall?.word && <WordCard wall={wall} tone="plain" className={s.extra} />}
      {wall?.fun && <FunCard key={wall.fun.text} wall={wall} onChange={setWall} tone="plain" className={s.extra} asParent={isAdmin} />}
    </>
  );
}
