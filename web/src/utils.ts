/**
 * Format a Date as a local YYYY-MM-DD string (no timezone shifting).
 */
export function localDateStr(d: Date): string {
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, '0');
  const day = String(d.getDate()).padStart(2, '0');
  return `${y}-${m}-${day}`;
}

/**
 * The earliest day (YYYY-MM-DD) a kid may tick off late: Monday of this
 * week, or yesterday when that is earlier (on a Monday). Matches the server.
 */
export function lateTickFloor(today: string): string {
  const d = new Date(`${today}T00:00:00`);
  const monday = new Date(d);
  monday.setDate(d.getDate() - ((d.getDay() + 6) % 7));
  const yesterday = new Date(d);
  yesterday.setDate(d.getDate() - 1);
  return localDateStr(yesterday < monday ? yesterday : monday);
}

/**
 * Toggle an item in an array: remove it if present, append it if absent.
 */
export function toggleInArray<T>(arr: T[], item: T): T[] {
  return arr.includes(item) ? arr.filter(x => x !== item) : [...arr, item];
}
