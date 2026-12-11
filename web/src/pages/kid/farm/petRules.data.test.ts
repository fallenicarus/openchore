import { describe, expect, it } from 'vitest';
import type { PetNewRules } from '../../../types';
import {
  careDeltas, careOffered, choreGain, choreShare, daysUntil, freeAccessories, freeItemFor, isJoyCare, joyCareState, joyChoices, newRulesOf, showTreatsUnlocked, split,
} from './petRules.data';

const rules: PetNewRules = {
  full_day_health: 15, comeback_multiplier: 2, comeback_below: 40, starve_health: 5,
  full_day_food: 20, nightly_food_drop: 10,
  joy_positive_day: 20, joy_negative_day: 20, joy_neutral_day: 5, joy_reset_after_pick: 40,
  treat_play_unlock_joy: 80, treat_play_cost: 10, joy_item_days: 0,
  free_joy_items: ['coat', 'hats', 'picture'],
};

describe('newRulesOf', () => {
  it('is null under classic and for older servers', () => {
    expect(newRulesOf(null)).toBeNull();
    expect(newRulesOf({ ruleset: 'classic', new_rules: rules })).toBeNull();
    expect(newRulesOf({ new_rules: rules })).toBeNull();
    expect(newRulesOf({ ruleset: 'new', new_rules: rules })).toBe(rules);
  });
});

describe('care under each ruleset', () => {
  it('hides feed, gifts and playdates only under New', () => {
    for (const a of ['feed', 'gift', 'playdate'] as const) {
      expect(careOffered({ pet_action: a }, null)).toBe(true);
      expect(careOffered({ pet_action: a }, rules)).toBe(false);
    }
    expect(careOffered({ pet_action: 'treat' }, rules)).toBe(true);
    expect(careOffered({ pet_action: 'accessory' }, rules)).toBe(true);
  });

  it('pays treats and play with joy only under New', () => {
    expect(isJoyCare({ pet_action: 'treat' }, rules)).toBe(true);
    expect(isJoyCare({ pet_action: 'play' }, rules)).toBe(true);
    expect(isJoyCare({ pet_action: 'treat' }, null)).toBe(false);
    expect(isJoyCare({ pet_action: 'accessory' }, rules)).toBe(false);
  });

  it('unlocks treats at the joy line, never while a gift waits', () => {
    expect(joyCareState({ joy: 79, health: 50 }, rules)).toBe('locked');
    expect(joyCareState({ joy: 80, health: 50 }, rules)).toBe('ready');
    expect(joyCareState({ joy: 100, health: 50, joy_pick_pending: true }, rules)).toBe('pending');
  });

  it('holds treats (not play) while the animal is very sick', () => {
    expect(joyCareState({ joy: 90, health: 14 }, rules, 'treat')).toBe('sick');
    expect(joyCareState({ joy: 90, health: 15 }, rules, 'treat')).toBe('ready');
    expect(joyCareState({ joy: 90, health: 14 }, rules, 'play')).toBe('ready');
    expect(joyCareState({ joy: 100, health: 5, joy_pick_pending: true }, rules, 'treat')).toBe('pending');
  });

  it('shows "Treats unlocked!" once, under New, and never over a waiting gift', () => {
    expect(showTreatsUnlocked({ treats_unlocked: true }, rules)).toBe(true);
    expect(showTreatsUnlocked({ treats_unlocked: true }, null)).toBe(false);
    expect(showTreatsUnlocked({ treats_unlocked: false }, rules)).toBe(false);
    expect(showTreatsUnlocked({ treats_unlocked: true, joy_pick_pending: true }, rules)).toBe(false);
    expect(showTreatsUnlocked(null, rules)).toBe(false);
  });

  it('shows classic deltas under Classic and only the joy cost under New', () => {
    expect(careDeltas('feed', null)).toEqual({ food: 40, joy: 5 });
    expect(careDeltas('play', null)).toEqual({ food: -10, joy: 35 });
    expect(careDeltas('treat', rules)).toEqual({ joy: -10 });
    expect(careDeltas('feed', rules)).toBeNull();
    expect(careDeltas('accessory', rules)).toBeNull();
  });
});

describe('chore shares', () => {
  it('splits exactly like the server', () => {
    expect([0, 1, 2, 3].map(i => split(15, 4, i))).toEqual([4, 4, 4, 3]);
    expect([0, 1, 2, 3].map(i => split(15, 4, i)).reduce((a, b) => a + b)).toBe(15);
    expect(split(15, 0, 0)).toBe(0);
  });

  const today = [
    { schedule_id: 9, category: 'core' as const, due_by: undefined },
    { schedule_id: 3, category: 'required' as const, due_by: '08:00' },
    { schedule_id: 5, category: 'bonus' as const, due_by: '07:00' },
    { schedule_id: 4, category: 'optional' as const },
    { schedule_id: 7, category: 'core' as const, due_by: '08:00' },
    { schedule_id: 1, category: 'core' as const, due_by: '18:00' },
  ];

  it('orders by due time then id and skips chores that do not count', () => {
    // counted order: 3 (08:00), 7 (08:00), 1 (18:00), 9 (none) → health 4,4,4,3; food 5 each
    expect(choreShare(today, 3, rules, 60)).toEqual({ health: 4, food: 5 });
    expect(choreShare(today, 9, rules, 60)).toEqual({ health: 3, food: 5 });
    expect(choreShare(today, 5, rules, 60)).toBeNull();
    expect(choreShare(today, 4, rules, 60)).toBeNull();
  });

  it('drops a first-come chore a sibling took, so the rest grow', () => {
    const taken = today.map(c => c.schedule_id === 9 ? { ...c, completed_by_sibling: true } : c);
    // counted: 3, 7, 1 → health 5,5,5; food 7,7,6
    expect(choreShare(taken, 3, rules, 60)).toEqual({ health: 5, food: 7 });
    expect(choreShare(taken, 1, rules, 60)).toEqual({ health: 5, food: 6 });
    expect(choreShare(taken, 9, rules, 60)).toBeNull();
  });

  it('multiplies health during a comeback', () => {
    expect(choreShare(today, 9, rules, 39)).toEqual({ health: 6, food: 5 });
  });

  it('prefers what actually changed', () => {
    const share = { health: 4, food: 5 };
    expect(choreGain({ id: 1, health: 98, fullness: 50 }, { id: 1, health: 100, fullness: 55 }, share)).toEqual({ health: 2, food: 5 });
    expect(choreGain(null, { id: 1, health: 100, fullness: 55 }, share)).toBe(share);
    expect(choreGain({ id: 1, health: 100, fullness: 100 }, { id: 1, health: 100, fullness: 100 }, share)).toBeNull();
    expect(choreGain({ id: 1, health: 50, fullness: 50 }, { id: 1, health: 50, fullness: 50 }, share)).toBe(share);
  });
});

describe('free gifts', () => {
  it('lists allowed choices in display order', () => {
    expect(joyChoices(rules)).toEqual(['hats', 'coat', 'picture']);
  });

  it('offers accessories not already owned', () => {
    expect(freeAccessories('glasses', null, ['sunglasses'])).toEqual(['round_glasses', 'heart_glasses']);
    expect(freeAccessories('hats', { joy_accessories: { hats: ['crown', 'beanie'] } }, ['crown'])).toEqual(['beanie']);
    expect(freeAccessories('coat', null, [])).toEqual([]);
  });

  it('counts whole days until a gift goes away', () => {
    const now = new Date('2026-12-10T12:00:00Z');
    expect(daysUntil(undefined, now)).toBeNull();
    expect(daysUntil('2026-12-13T12:00:00Z', now)).toBe(3);
    expect(daysUntil('2026-12-10T20:00:00Z', now)).toBe(1);
    expect(daysUntil('2026-12-10T11:00:00Z', now)).toBe(0);
  });

  it('finds the free gift behind an item', () => {
    const pet = { joy_items: [{ kind: 'accessory' as const, item: 'crown', expires_at: 'x' }, { kind: 'coat' as const, item: 'black' }] };
    expect(freeItemFor(pet, 'accessory', 'crown')?.expires_at).toBe('x');
    expect(freeItemFor(pet, 'accessory', 'beanie')).toBeUndefined();
    expect(freeItemFor(pet, 'coat')?.item).toBe('black');
  });
});
