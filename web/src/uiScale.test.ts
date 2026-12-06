import { describe, expect, it } from 'vitest';
import { scaleFor } from './uiScale';

describe('scaleFor', () => {
  it('leaves phones and tablets alone on auto', () => {
    expect(scaleFor('auto', 390)).toBe(1);
    expect(scaleFor('auto', 1024)).toBe(1);
  });
  it('grows on laptops and big screens on auto', () => {
    expect(scaleFor('auto', 1280)).toBe(1.25);
    expect(scaleFor('auto', 1920)).toBe(1.5);
  });
  it('honours the fixed sizes', () => {
    expect(scaleFor('normal', 1920)).toBe(1);
    expect(scaleFor('large', 1920)).toBe(1.25);
    expect(scaleFor('xl', 1920)).toBe(1.5);
  });
  it('never squeezes the layout below 900px', () => {
    expect(scaleFor('xl', 1024)).toBe(1.13);
    expect(scaleFor('large', 800)).toBe(1);
    expect(1024 / scaleFor('xl', 1024)).toBeGreaterThanOrEqual(900);
  });
});
