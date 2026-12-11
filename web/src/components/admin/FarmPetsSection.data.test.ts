import { describe, expect, it } from 'vitest';
import type { PetNewRules } from '../../types';
import { draftChanged, fromDraft, toDraft } from './FarmPetsSection.data';

const defaults: PetNewRules = {
  full_day_health: 15, comeback_multiplier: 2, comeback_below: 40, starve_health: 5,
  full_day_food: 20, nightly_food_drop: 10,
  joy_positive_day: 20, joy_negative_day: 20, joy_neutral_day: 5, joy_reset_after_pick: 40,
  treat_play_unlock_joy: 80, treat_play_cost: 10, joy_item_days: 0,
  free_joy_items: ['hats', 'bandana', 'glasses', 'flower_crown', 'coat'],
};

describe('farm pet rules form', () => {
  it('round-trips the saved rules', () => {
    const d = toDraft(defaults);
    expect(d.full_day_health).toBe('15');
    expect(d.joy_item_days).toBe('0');
    expect(fromDraft(d)).toEqual({ rules: defaults });
    expect(draftChanged(d, defaults)).toBe(false);
  });

  it('notices a change, including the free item list in any order', () => {
    expect(draftChanged({ ...toDraft(defaults), joy_item_days: '7' }, defaults)).toBe(true);
    expect(draftChanged({ ...toDraft(defaults), free_joy_items: ['coat', 'flower_crown', 'glasses', 'bandana', 'hats'] }, defaults)).toBe(false);
    expect(draftChanged({ ...toDraft(defaults), free_joy_items: ['coat'] }, defaults)).toBe(true);
  });

  it('refuses fields out of range or not whole numbers', () => {
    expect(fromDraft({ ...toDraft(defaults), comeback_multiplier: '0' })).toEqual({ bad: 'comeback_multiplier' });
    expect(fromDraft({ ...toDraft(defaults), joy_reset_after_pick: '100' })).toEqual({ bad: 'joy_reset_after_pick' });
    expect(fromDraft({ ...toDraft(defaults), full_day_food: '2.5' })).toEqual({ bad: 'full_day_food' });
    expect(fromDraft({ ...toDraft(defaults), joy_item_days: '' })).toEqual({ bad: 'joy_item_days' });
    expect(fromDraft({ ...toDraft(defaults), joy_item_days: '366' })).toEqual({ bad: 'joy_item_days' });
  });

  it('needs at least one free item', () => {
    expect(fromDraft({ ...toDraft(defaults), free_joy_items: [] })).toEqual({ bad: 'free_joy_items' });
  });
});
