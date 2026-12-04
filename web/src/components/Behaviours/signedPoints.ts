/** "+5" / "−10" (a real minus sign). */
export function signedPoints(n: number): string {
  return n > 0 ? `+${n}` : `−${Math.abs(n)}`;
}
