/** The square cut from a picture: centre (in picture pixels) and zoom. */
export interface Crop { cx: number; cy: number; zoom: number }

export const MAX_ZOOM = 4;
/** Side of the saved photo, in pixels. */
export const PHOTO_SIDE = 512;

/** Keeps the square inside a w x h picture and returns where it sits. */
export function cropRect(w: number, h: number, crop: Crop) {
  const zoom = Math.min(MAX_ZOOM, Math.max(1, crop.zoom));
  const side = Math.min(w, h) / zoom;
  const x = Math.min(w - side, Math.max(0, crop.cx - side / 2));
  const y = Math.min(h - side, Math.max(0, crop.cy - side / 2));
  return { x, y, side, zoom };
}

/** The crop moved by a share of the square (0.1 = a tenth of it), kept inside. */
export function moveCrop(w: number, h: number, crop: Crop, dx: number, dy: number): Crop {
  const r = cropRect(w, h, crop);
  const next = cropRect(w, h, { zoom: r.zoom, cx: r.x + r.side * (0.5 + dx), cy: r.y + r.side * (0.5 + dy) });
  return { zoom: next.zoom, cx: next.x + next.side / 2, cy: next.y + next.side / 2 };
}
