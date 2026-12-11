// Settings → Farm pets, New ruleset: the tunables as form fields, grouped the
// way a parent thinks about them. Pure, so it can be unit-tested; the server
// validates again (model.PetNewRules.Validate) and its message is shown.
import type { PetNewRules } from '../../types';

export type NumberRule = Exclude<keyof PetNewRules, 'free_joy_items'>;

/** Each group's fields with their allowed range (keep in step with Validate). */
export const RULE_GROUPS: { group: 'health' | 'food' | 'joy'; fields: { key: NumberRule; min: number; max: number }[] }[] = [
  {
    group: 'health',
    fields: [
      { key: 'full_day_health', min: 0, max: 100 },
      { key: 'comeback_multiplier', min: 1, max: 5 },
      { key: 'comeback_below', min: 0, max: 100 },
      { key: 'starve_health', min: 0, max: 100 },
    ],
  },
  {
    group: 'food',
    fields: [
      { key: 'full_day_food', min: 0, max: 100 },
      { key: 'nightly_food_drop', min: 0, max: 100 },
    ],
  },
  {
    group: 'joy',
    fields: [
      { key: 'joy_positive_day', min: 0, max: 100 },
      { key: 'joy_negative_day', min: 0, max: 100 },
      { key: 'joy_neutral_day', min: 0, max: 100 },
      { key: 'joy_reset_after_pick', min: 0, max: 99 },
      { key: 'treat_play_unlock_joy', min: 0, max: 100 },
      { key: 'treat_play_cost', min: 0, max: 100 },
    ],
  },
];

export const JOY_ITEM_DAYS = { key: 'joy_item_days' as const, min: 0, max: 365 };

export type RulesDraft = Record<NumberRule, string> & { free_joy_items: PetNewRules['free_joy_items'] };

/** The saved rules as form text. */
export function toDraft(r: PetNewRules): RulesDraft {
  const d = { free_joy_items: [...r.free_joy_items] } as RulesDraft;
  for (const g of RULE_GROUPS) for (const f of g.fields) d[f.key] = String(r[f.key]);
  d.joy_item_days = String(r.joy_item_days);
  return d;
}

/** The form as rules to send, or the first field that isn't a whole number in range. */
export function fromDraft(d: RulesDraft): { rules: PetNewRules } | { bad: NumberRule | 'free_joy_items' } {
  const out = { free_joy_items: d.free_joy_items } as PetNewRules;
  const fields = [...RULE_GROUPS.flatMap(g => g.fields), JOY_ITEM_DAYS];
  for (const f of fields) {
    const text = d[f.key].trim();
    const n = Number(text);
    if (text === '' || !Number.isInteger(n) || n < f.min || n > f.max) return { bad: f.key };
    out[f.key] = n;
  }
  if (d.free_joy_items.length === 0) return { bad: 'free_joy_items' };
  return { rules: out };
}

/** Whether the form differs from what's saved. */
export function draftChanged(d: RulesDraft, saved: PetNewRules): boolean {
  const s = toDraft(saved);
  const fields = [...RULE_GROUPS.flatMap(g => g.fields.map(f => f.key)), 'joy_item_days' as const];
  if (fields.some(k => d[k].trim() !== s[k])) return true;
  return [...d.free_joy_items].sort().join() !== [...s.free_joy_items].sort().join();
}
