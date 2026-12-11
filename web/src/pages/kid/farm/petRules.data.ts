// Farm pet rulesets on the kid's side (docs/pets.md): which care shows, what
// a reaction adds or takes, and the New rules' joy care and free gifts.
// Pure, so it can be unit-tested without a page. Keep in step with
// internal/pet (Effect, newrules.go) and internal/api/petrules.go.
import { countsTowardDay } from '../../../choreRules';
import {
  PET_JOY_CHOICES,
  type Farm, type Pet, type PetAction, type PetFreeItem, type PetJoyChoice, type PetNewRules, type Reward, type ScheduledChore,
} from '../../../types';

/** The New rules' tunables when they're in force; null under Classic (or an older server). */
export function newRulesOf(farm?: Pick<Farm, 'ruleset' | 'new_rules'> | null): PetNewRules | null {
  return farm?.ruleset === 'new' && farm.new_rules ? farm.new_rules : null;
}

/** Pet care that doesn't exist under the New rules: food comes from chores, and no gifts or playdates. */
const HIDDEN_UNDER_NEW: PetAction[] = ['feed', 'gift', 'playdate'];

/** Whether a pet-care reward is offered under the ruleset (the server hides these too). */
export function careOffered(r: Pick<Reward, 'pet_action'>, rules: PetNewRules | null): boolean {
  return !rules || !r.pet_action || !HIDDEN_UNDER_NEW.includes(r.pet_action);
}

/** A treat or play paid with joy instead of points (New rules). */
export function isJoyCare(r: Pick<Reward, 'pet_action'>, rules: PetNewRules | null): boolean {
  return !!rules && (r.pet_action === 'treat' || r.pet_action === 'play');
}

/** Same line as internal/pet VerySickBelow. */
export const VERY_SICK_BELOW = 15;

/** Why a treat or play can't happen yet under the New rules (pet.CanTreatOrPlay). */
export type JoyCareState = 'ready' | 'pending' | 'sick' | 'locked';

export function joyCareState(
  pet: Pick<Pet, 'joy' | 'joy_pick_pending' | 'health'>,
  rules: PetNewRules,
  action?: PetAction,
): JoyCareState {
  if (pet.joy_pick_pending) return 'pending';
  // A treat waits while the animal is very sick (play has its own can_play check).
  if (action === 'treat' && pet.health < VERY_SICK_BELOW) return 'sick';
  if (pet.joy < rules.treat_play_unlock_joy || pet.joy < rules.treat_play_cost) return 'locked';
  return 'ready';
}

export interface Deltas { health?: number; food?: number; joy?: number }

/** Classic food / joy changes per action (internal/pet Effect). */
const CLASSIC: Partial<Record<PetAction, Deltas>> = {
  feed: { food: 40, joy: 5 },
  treat: { food: 15, joy: 20 },
  play: { food: -10, joy: 35 },
};

/** What a pet-care action changes, as the floating "+15 food" shows it. Under New a treat or play only costs joy. */
export function careDeltas(kind: string, rules: PetNewRules | null): Deltas | null {
  if (!rules) return CLASSIC[kind as PetAction] ?? null;
  if (kind === 'treat' || kind === 'play') return rules.treat_play_cost ? { joy: -rules.treat_play_cost } : null;
  return null;
}

/** Split shares total over n chores so they add up exactly (pet.Split): 15 over 4 = 4,4,4,3. */
export function split(total: number, n: number, i: number): number {
  if (n <= 0 || i < 0 || i >= n) return 0;
  return Math.floor(total / n) + (i < total % n ? 1 : 0);
}

const dueKey = (c: Pick<ScheduledChore, 'due_by'>) => c.due_by || '99:99';

/**
 * The health and food ticking one of today's chores gives under the New
 * rules (pet.CompletionShare): its share of the full day among the chores
 * that count, earliest due first, health doubled (or so) during a comeback.
 * A first-come chore a sibling took drops out (the others grow). null when
 * the chore doesn't count toward the day or a sibling took it. An estimate:
 * the server also keeps what was already given today fixed and never goes
 * past the full day.
 */
export function choreShare(
  today: Pick<ScheduledChore, 'schedule_id' | 'category' | 'due_by' | 'completed_by_sibling'>[],
  scheduleId: number,
  rules: PetNewRules,
  health: number,
): { health: number; food: number } | null {
  const counted = today.filter(c => countsTowardDay(c.category) && !c.completed_by_sibling).sort((a, b) => {
    const ka = dueKey(a), kb = dueKey(b);
    if (ka !== kb) return ka < kb ? -1 : 1;
    return a.schedule_id - b.schedule_id;
  });
  const i = counted.findIndex(c => c.schedule_id === scheduleId);
  if (i < 0) return null;
  let h = split(rules.full_day_health, counted.length, i);
  if (health < rules.comeback_below) h *= rules.comeback_multiplier;
  return { health: h, food: split(rules.full_day_food, counted.length, i) };
}

/**
 * What a tick actually gave: the change in the animal's meters when both
 * readings are there (a full meter gains less than the share), else the share.
 */
export function choreGain(
  before: Pick<Pet, 'id' | 'health' | 'fullness'> | null | undefined,
  after: Pick<Pet, 'id' | 'health' | 'fullness'> | null | undefined,
  share: { health: number; food: number } | null,
): Deltas | null {
  if (before && after && before.id === after.id) {
    const health = after.health - before.health, food = after.fullness - before.fullness;
    if (health > 0 || food > 0) return { health: Math.max(0, health), food: Math.max(0, food) };
    // Nothing moved: the meters were full, or the refresh hadn't caught up.
    if (!share) return null;
    return before.health >= 100 && before.fullness >= 100 ? null : share;
  }
  return share;
}

/** Whether to show "Treats unlocked!" (New rules): joy just crossed the treat line, unseen, and no free gift is waiting (that prompt wins). */
export function showTreatsUnlocked(pet: Pick<Pet, 'treats_unlocked' | 'joy_pick_pending'> | null | undefined, rules: PetNewRules | null): boolean {
  return !!rules && !!pet?.treats_unlocked && !pet.joy_pick_pending;
}

/** Accessories each accessory choice offers (model.PetJoyAccessories), for an older farm payload. */
const JOY_ACCESSORIES: Partial<Record<PetJoyChoice, string[]>> = {
  hats: ['straw_hat', 'cowboy_hat', 'crown', 'party_hat', 'top_hat', 'beanie', 'wizard_hat', 'pirate_hat'],
  glasses: ['sunglasses', 'round_glasses', 'heart_glasses'],
  bandana: ['bandana'],
  flower_crown: ['flower_crown'],
};

export const isAccessoryChoice = (c: PetJoyChoice) => c in JOY_ACCESSORIES;

/** The free gifts the parent allows, in display order. */
export function joyChoices(rules: PetNewRules): PetJoyChoice[] {
  return PET_JOY_CHOICES.filter(c => rules.free_joy_items.includes(c));
}

/** The accessories a choice offers that the animal doesn't have yet. */
export function freeAccessories(choice: PetJoyChoice, farm: Pick<Farm, 'joy_accessories'> | null | undefined, owned: string[]): string[] {
  const all = farm?.joy_accessories?.[choice] ?? JOY_ACCESSORIES[choice] ?? [];
  return all.filter(it => !owned.includes(it));
}

/** Whole days until a free gift goes away, rounded up (0 = it goes today); null = it stays. */
export function daysUntil(expiresAt: string | undefined, now: Date): number | null {
  if (!expiresAt) return null;
  const ms = new Date(expiresAt).getTime() - now.getTime();
  if (Number.isNaN(ms)) return null;
  return Math.max(0, Math.ceil(ms / 86_400_000));
}

/** The free gift behind an accessory the animal owns, if it is one. */
export function freeItemFor(pet: Pick<Pet, 'joy_items'>, kind: PetFreeItem['kind'], item?: string): PetFreeItem | undefined {
  return pet.joy_items?.find(it => it.kind === kind && (item === undefined || it.item === item));
}
