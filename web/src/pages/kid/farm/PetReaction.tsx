// The animal's reaction to pet care: food flies in and it munches, a ball
// bounces and it hops, a new look sparkles. Plays for a couple of seconds
// whenever `reaction` changes (a new key).
import { useEffect, useMemo, useState } from 'react';
import clsx from 'clsx';
import { useTranslation } from 'react-i18next';
import type { TFunction } from 'i18next';
import type { Pet, PetAction, PetNewRules } from '../../../types';
import { FarmAnimal, petPicture, type PetReaction as FaceReaction } from './FarmAnimal';
import { careDeltas, type Deltas } from './petRules.data';
import s from './reaction.module.css';

export interface ReactionEvent {
  /** chore: a ticked chore fed and healed it (New rules). */
  kind: PetAction | 'wear' | 'chore' | 'gift_pick';
  key: number;
  /** What changed, when known (a chore tick); otherwise taken from the ruleset. */
  deltas?: Deltas | null;
}

const DURATION = 2600;

const PROP: Partial<Record<ReactionEvent['kind'], string>> = { feed: '🥕', treat: '🍎', play: '⚾' };
const BURST: Record<ReactionEvent['kind'], string[]> = {
  feed: ['✨', '😋', '💛'],
  treat: ['💖', '💕', '✨', '💖'],
  play: ['⭐', '✨', '💫', '🎉'],
  accessory: ['✨', '⭐', '✨', '💫'],
  design: ['🎨', '✨', '⭐', '✨'],
  picture: ['🖼️', '✨', '⭐', '✨'],
  character: ['✨', '🌟', '💫', '✨'],
  gift: ['🎁', '💛', '✨'],
  playdate: ['🎉', '💨', '⭐', '✨'],
  wear: ['✨', '✨'],
  chore: ['💚', '🥕', '✨'],
  gift_pick: ['🎁', '✨', '⭐', '💖'],
  restyle: ['🎨', '🌈', '✨'],
  new_animal: ['💨', '✨', '💨', '⭐'],
};
const MOTION: Record<ReactionEvent['kind'], string> = {
  feed: s.munch, treat: s.munch, play: s.hop, accessory: s.pose, design: s.pose, picture: s.poof, character: s.poof, gift: s.pose, playdate: s.hop, wear: s.pose, restyle: s.pose, new_animal: s.poof, chore: s.munch, gift_pick: s.pose,
};
const FACE: Record<ReactionEvent['kind'], FaceReaction> = {
  feed: 'eat', treat: 'eat', play: 'play', accessory: 'love', design: 'love', picture: 'love', character: 'love', gift: 'love', playdate: 'play', wear: 'love', restyle: 'love', new_animal: 'love', chore: 'eat', gift_pick: 'love',
};

interface ReactingAnimalProps {
  pet: Pet;
  reaction: ReactionEvent | null;
  /** Accessory to show instead of the worn one (try-on). */
  accessory?: string;
  className?: string;
  artClassName?: string;
  /** The New rules when in force (null/absent = Classic): they decide what care adds or costs. */
  rules?: PetNewRules | null;
}

export function ReactingAnimal({ pet, reaction, accessory, className, artClassName, rules = null }: ReactingAnimalProps) {
  const { t } = useTranslation();
  const [active, setActive] = useState<ReactionEvent | null>(null);

  useEffect(() => {
    if (!reaction) return;
    setActive(reaction);
    const id = setTimeout(() => setActive(prev => (prev?.key === reaction.key ? null : prev)), DURATION);
    return () => clearTimeout(id);
  }, [reaction]);

  // Particle positions, fixed per reaction.
  const particles = useMemo(() => {
    if (!active) return [];
    return BURST[active.kind].concat(BURST[active.kind]).map((emoji, i) => ({
      emoji,
      x: 20 + ((i * 37 + active.key) % 60),
      delay: i * 120,
      drift: ((i * 53) % 40) - 20,
    }));
  }, [active]);

  const lying = pet.mood === 'very_sick';
  const delta = active && (active.deltas !== undefined ? active.deltas : careDeltas(active.kind, rules));

  return (
    <div className={clsx(s.stage, className)}>
      <div className={clsx(s.body, active && !lying && MOTION[active.kind])} key={active?.key}>
        <FarmAnimal
          species={pet.species}
          color={pet.color}
          mood={pet.hiding ? 'bored' : pet.mood}
          accessory={accessory ?? pet.accessory}
          {...petPicture(pet)}
          reaction={active && !lying ? FACE[active.kind] : undefined}
          className={artClassName}
        />
      </div>
      {active && PROP[active.kind] && (
        <span key={`p${active.key}`} className={clsx(s.prop, active.kind === 'play' ? s.ball : s.food)} aria-hidden="true">
          {PROP[active.kind]}
        </span>
      )}
      {particles.map((p, i) => (
        <span key={`${active?.key}-${i}`} className={s.particle} aria-hidden="true"
          style={{ left: `${p.x}%`, animationDelay: `${300 + p.delay}ms`, ['--drift' as string]: `${p.drift}px` }}>
          {p.emoji}
        </span>
      ))}
      {delta && <DeltaBadges key={`d${active?.key}`} deltas={delta} />}
    </div>
  );
}

/** The floating "+4 health +5 food" over an animal. */
export function DeltaBadges({ deltas, className }: { deltas: Deltas; className?: string }) {
  const { t } = useTranslation();
  const line = (key: 'health' | 'food' | 'joy') => {
    const n = deltas[key];
    return n ? <span>{t(`kid.farm.react.${key}`, { count: n, sign: n > 0 ? '+' : '' })}</span> : null;
  };
  if (!deltas.health && !deltas.food && !deltas.joy) return null;
  return (
    <span className={clsx(s.deltas, className)} aria-live="polite">
      {line('health')}{line('food')}{line('joy')}
    </span>
  );
}

/** A short line for the reaction, e.g. "Biscuit loved the treat!". */
export function reactionLine(t: TFunction, pet: Pet, kind: ReactionEvent['kind']) {
  return t(`kid.farm.react.line.${kind}`, { name: pet.name });
}
