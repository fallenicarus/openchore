// The word of the day and the joke or riddle, on the wall and on kid screens.
// Answers wait for a tap; when a parent has locked them, the server doesn't
// send them at all, so there is nothing to peek at.
import React, { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import clsx from 'clsx';
import { api, APIError } from '../../api';
import type { WallAI, WallAIStatus } from '../../types';
import { useAuth } from '../../AuthContext';
import { funIndex, funList, hasAnswer, lockOf, regenState, showNewOne, stepFun, timeLabel } from './WallFun.data';
import styles from './WallFun.module.css';

const REFRESH_MS = 5 * 60_000;

/** Today's summary, word and joke or riddle; the last answer stands if a read fails. */
export function useWallAI(): [WallAI | null, (next: WallAI) => void] {
  const [wall, setWall] = useState<WallAI | null>(null);
  useEffect(() => {
    let alive = true;
    const load = () => api.wallAI.get().then((w) => { if (alive) setWall(w); }).catch(() => {});
    load();
    const id = setInterval(load, REFRESH_MS);
    return () => { alive = false; clearInterval(id); };
  }, []);
  return [wall, setWall];
}

interface CardProps {
  /** The surface the card sits on: a photograph, or a kid screen. */
  tone: 'photo' | 'plain';
  className?: string;
  /** Stops taps from reaching the wall, where any tap starts the app. */
  isolate?: boolean;
}

const stop = (e: React.SyntheticEvent) => e.stopPropagation();

export function WordCard({ wall, tone, className, isolate }: CardProps & { wall: WallAI }) {
  const { t } = useTranslation();
  const word = wall.word;
  if (!word) return null;
  return (
    <section className={clsx(styles.card, styles[tone], className)} aria-labelledby="wall-word" onClick={isolate ? stop : undefined}>
      <h2 id="wall-word" className={styles.label}>{t('wall.fun.wordTitle')}</h2>
      <p className={styles.wordLine}>
        <span className={styles.word}>{word.word}</span>
        {word.part && <span className={styles.part}>{word.part}</span>}
      </p>
      <p className={styles.meaning}>{word.meaning}</p>
      <p className={styles.example}>{word.example}</p>
    </section>
  );
}

/**
 * Callers give it key={fun.text}, so a different joke starts hidden again.
 * ◀ ▶ step through today's earlier ones (kept on the server, the same on every
 * screen); the newest shows by default.
 */
export function FunCard({ wall, onChange, tone, className, isolate, asParent }: CardProps & {
  wall: WallAI;
  onChange: (next: WallAI) => void;
  /** A parent is signed in: "New one" has no daily limit. */
  asParent?: boolean;
}) {
  const { t, i18n } = useTranslation();
  const list = funList(wall);
  const [picked, setPicked] = useState<number | null>(null);
  const at = funIndex(picked, list.length);
  const fun = at >= 0 ? list[at] : undefined;
  const [shown, setShown] = useState(false);
  const step = (by: -1 | 1) => {
    const next = stepFun(at, by, list.length);
    setPicked(next === list.length - 1 ? null : next);
    setShown(false);
  };
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const another = useCallback(async () => {
    setBusy(true);
    setError('');
    try {
      onChange(await (asParent ? api.wallAI.newOneParent() : api.wallAI.newOne()));
    } catch (e) {
      setError(e instanceof APIError && e.status === 429 ? t('wall.fun.enough') : t('wall.fun.newFailed'));
    } finally {
      setBusy(false);
    }
  }, [asParent, onChange, t]);

  if (!fun) return null;
  const lock = lockOf(wall);
  const holdsAnswer = hasAnswer(fun);
  const answer = fun.answer ?? '';
  const title = fun.kind === 'riddle' ? t('wall.fun.riddleTitle') : t('wall.fun.jokeTitle');
  const answerLabel = fun.kind === 'riddle' ? t('wall.fun.answer') : t('wall.fun.punchline');

  return (
    <section className={clsx(styles.card, styles[tone], className)} aria-labelledby="wall-fun" onClick={isolate ? stop : undefined}>
      <div className={styles.funHead}>
        <h2 id="wall-fun" className={styles.label}>{title}</h2>
        {list.length > 1 && (
          <div className={styles.stepper}>
            <button type="button" className={styles.arrow} disabled={at <= 0} onClick={() => step(-1)} aria-label={t('wall.fun.earlier')}>
              <span aria-hidden>◀</span>
            </button>
            <span className={styles.position} aria-live="polite">{t('wall.fun.position', { n: at + 1, total: list.length })}</span>
            <button type="button" className={styles.arrow} disabled={at >= list.length - 1} onClick={() => step(1)} aria-label={t('wall.fun.later')}>
              <span aria-hidden>▶</span>
            </button>
          </div>
        )}
      </div>
      <p className={styles.funText}>{fun.text}</p>
      {shown && !lock && answer && <p className={styles.answer} role="status"><span className={styles.visuallyHidden}>{answerLabel}: </span>{answer}</p>}
      <div className={styles.buttons}>
        {holdsAnswer && (
          <button
            type="button"
            className={clsx(styles.btn, styles.primary)}
            disabled={!!lock}
            aria-pressed={!lock ? shown : undefined}
            onClick={() => setShown((s) => !s)}
          >
            {lock ? t('wall.fun.locked') : shown ? t('wall.fun.hide') : fun.kind === 'riddle' ? t('wall.fun.showAnswer') : t('wall.fun.showPunchline')}
          </button>
        )}
        {showNewOne(wall, !!asParent) && <button type="button" className={styles.btn} disabled={busy} onClick={another}>{t('wall.fun.newOne')}</button>}
      </div>
      {lock && holdsAnswer && (
        <p className={styles.note}>
          {lock.kind === 'time' ? t('wall.fun.opensAt', { time: timeLabel(lock.at, i18n.language) }) : t('wall.fun.askParent')}
        </p>
      )}
      {error && <p className={styles.note} role="alert">{error}</p>}
    </section>
  );
}

/**
 * Regenerate under the wall note: only for a signed-in parent, and only while
 * AI is set up and the household allows rewrites (Manage → Settings → Wall AI).
 * Rewrites the note alone; the word and joke stay.
 */
export function RegenerateSummary({ day, onChange, className }: { day?: string; onChange: (next: WallAI) => void; className?: string }) {
  const { t } = useTranslation();
  const { user } = useAuth();
  const isParent = user?.role === 'admin';
  const [status, setStatus] = useState<WallAIStatus | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!isParent) { setStatus(null); return; }
    let alive = true;
    api.wallAI.status().then((s) => { if (alive) setStatus(s); }).catch(() => {});
    return () => { alive = false; };
  }, [isParent, day]); // a new family day brings a fresh count

  const state = isParent ? regenState(status) : { show: false as const };
  if (!state.show) return null;
  const left = state.left;

  const run = async (e: React.MouseEvent) => {
    e.stopPropagation();
    setBusy(true);
    setError('');
    try {
      const r = await api.wallAI.regenerateSummary();
      onChange(r.wall);
      setStatus((s) => (s ? { ...s, summary_rewrites_left: r.rewrites_left } : s));
    } catch (err) {
      if (err instanceof APIError && err.status === 429) {
        setStatus((s) => (s ? { ...s, summary_rewrites_left: 0 } : s));
        setError(t('wall.regenerateNone'));
      } else {
        setError(err instanceof APIError && err.message ? err.message : t('wall.regenerateFailed'));
      }
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className={clsx(styles.regen, className)} onClick={stop}>
      <button type="button" className={styles.btn} disabled={busy || left <= 0} onClick={run} data-testid="wall-regenerate">
        {busy ? t('wall.regenerating') : left > 0 ? t('wall.regenerate', { count: left }) : t('wall.regenerateNone')}
      </button>
      {error && <p className={styles.note} role="alert">{error}</p>}
    </div>
  );
}
