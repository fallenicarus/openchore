// How big the whole app is drawn on this device. Stored in this browser only,
// so a laptop can be larger while phones and tablets stay as they are.
export type SizePref = 'auto' | 'normal' | 'large' | 'xl';
export const SIZE_PREFS: SizePref[] = ['auto', 'normal', 'large', 'xl'];

const KEY = 'openchore_ui_size';
const EVENT = 'openchore:ui-size';
/** The layout is never squeezed narrower than this many CSS pixels. */
export const MIN_LAYOUT_WIDTH = 900;

export function getSizePref(): SizePref {
  try {
    const v = localStorage.getItem(KEY);
    if (v && (SIZE_PREFS as string[]).includes(v)) return v as SizePref;
  } catch { /* storage blocked: stay on auto */ }
  return 'auto';
}

export function setSizePref(pref: SizePref): void {
  try { localStorage.setItem(KEY, pref); } catch { /* the choice lasts until reload */ }
  window.dispatchEvent(new Event(EVENT));
  applyUIScale(pref);
}

/** The zoom for a preference on a window `width` CSS pixels wide. */
export function scaleFor(pref: SizePref, width: number): number {
  const want = pref === 'normal' ? 1
    : pref === 'large' ? 1.25
    : pref === 'xl' ? 1.5
    // Auto grows on big screens only; phones and tablets stay as designed.
    : width >= 1800 ? 1.5 : width >= 1200 ? 1.25 : 1;
  const room = width / MIN_LAYOUT_WIDTH;
  return Math.floor(Math.max(1, Math.min(want, room)) * 100) / 100;
}

export function applyUIScale(pref: SizePref = getSizePref()): void {
  document.documentElement.style.setProperty('--ui-scale', String(scaleFor(pref, window.innerWidth)));
}

/** Keeps the zoom right as the window changes; call once at startup. */
export function startUIScale(): () => void {
  applyUIScale();
  const on = () => applyUIScale();
  window.addEventListener('resize', on);
  window.addEventListener(EVENT, on);
  window.addEventListener('storage', on);
  return () => {
    window.removeEventListener('resize', on);
    window.removeEventListener(EVENT, on);
    window.removeEventListener('storage', on);
  };
}
