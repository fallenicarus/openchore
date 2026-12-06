// On a person's own Today screen: their coach note, the word of the day and
// the joke or riddle. The word and joke show only for people a parent switched
// them on for (Manage → Settings → Wall people), and are left out when they
// weren't written today.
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
  // Off unless a parent switched it on for this person; the wall always shows both.
  const [extras, setExtras] = useState(false);

  useEffect(() => {
    let alive = true;
    // A failed read keeps what's on screen.
    api.wallAI.coach().then((c) => { if (alive) setNote(c.note); }).catch(() => {});
    return () => { alive = false; };
  }, [refreshKey]);

  useEffect(() => {
    let alive = true;
    api.wallPrefs.mine().then((p) => { if (alive) setExtras(p.show_extras); }).catch(() => {});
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
      {extras && wall?.word && <WordCard wall={wall} tone="plain" className={s.extra} />}
      {extras && wall?.fun && <FunCard key={wall.fun.text} wall={wall} onChange={setWall} tone="plain" className={s.extra} asParent={isAdmin} />}
    </>
  );
}
