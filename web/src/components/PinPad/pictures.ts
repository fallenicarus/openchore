import type { IconName } from '../../design';

/**
 * The nine pictures of a picture PIN. Each stands for a digit (the first is
 * 1), so changing the order would change everyone's picture PIN.
 */
export const PIN_PICTURES: { digit: string; icon: IconName }[] = (
  ['paw', 'star', 'bike', 'fish', 'apple', 'moon', 'rocket', 'hat', 'flame'] as IconName[]
).map((icon, i) => ({ digit: String(i + 1), icon }));

/** Pictures in a picture PIN (the server enforces the same). */
export const PICTURE_PIN_LENGTH = 4;
