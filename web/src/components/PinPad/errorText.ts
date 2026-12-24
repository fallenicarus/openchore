import type { TFunction } from 'i18next';
import { APIError } from '../../api';

/**
 * What to tell a kid when something they did failed: nothing when they closed
 * the PIN pad themselves, how long to wait after too many wrong PINs, else
 * the server's words.
 */
export function errorText(e: unknown, t: TFunction, fallback: string): string {
  if (!(e instanceof APIError)) return fallback;
  if (e.data?.code === 'pin_required') return '';
  if (e.data?.code === 'locked_out') return t('profile.lockedOut', { seconds: e.data?.retry_after_seconds ?? 30 });
  return e.message;
}
