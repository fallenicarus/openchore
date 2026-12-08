// A behaviour's points: green with a smile when they are given, a minus
// number with a sad face when they are taken away.
import type { ReactNode } from 'react';
import clsx from 'clsx';
import { Frown, Smile } from 'lucide-react';
import { signedPoints } from './signedPoints';
import s from './Points.module.css';

export function Points({ value, children }: { value: number; children?: ReactNode }) {
  const Face = value > 0 ? Smile : Frown;
  return (
    <span className={clsx(s.points, value > 0 ? s.good : s.bad)}>
      {children ?? signedPoints(value)}
      <Face className={s.face} aria-hidden />
    </span>
  );
}

/**
 * A translated sentence with the points drawn in place. `sentence` gets a
 * marker to pass as the points, so each language keeps its own word order.
 */
export function withPoints(value: number, sentence: (marker: string) => string): ReactNode {
  const [before, ...after] = sentence('\u0001').split('\u0001');
  return <>{before}<Points value={value} />{after.join('')}</>;
}

/** A day's total as a pill: always a smile for the good side, a frown for the bad. */
export function PointsTally({ kind, value }: { kind: 'good' | 'bad'; value: number }) {
  const Face = kind === 'good' ? Smile : Frown;
  return (
    <span className={clsx(s.points, s.tally, kind === 'good' ? s.good : s.bad)}>
      <Face className={s.face} aria-hidden />
      {kind === 'good' ? `+${value}` : signedPoints(-Math.abs(value))}
    </span>
  );
}
