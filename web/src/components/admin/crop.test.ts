import { describe, expect, it } from 'vitest';
import { cropRect, moveCrop } from './crop';

describe('photo crop', () => {
  it('starts as the largest centred square', () => {
    expect(cropRect(400, 200, { cx: 200, cy: 100, zoom: 1 })).toEqual({ x: 100, y: 0, side: 200, zoom: 1 });
  });
  it('never leaves the picture', () => {
    expect(cropRect(400, 200, { cx: -50, cy: 900, zoom: 2 })).toEqual({ x: 0, y: 100, side: 100, zoom: 2 });
  });
  it('limits the zoom', () => {
    expect(cropRect(400, 400, { cx: 200, cy: 200, zoom: 99 }).zoom).toBe(4);
    expect(cropRect(400, 400, { cx: 200, cy: 200, zoom: 0 }).zoom).toBe(1);
  });
  it('moves by a share of the square and stops at the edge', () => {
    const start = { cx: 200, cy: 100, zoom: 1 };
    expect(moveCrop(400, 200, start, 0.25, 0).cx).toBe(250);
    expect(moveCrop(400, 200, start, 9, 9)).toEqual({ cx: 300, cy: 100, zoom: 1 });
  });
});
