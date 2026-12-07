// @vitest-environment jsdom
import { describe, it, expect, afterEach } from 'vitest';
import { render, cleanup } from '@testing-library/react';
import { Points, PointsTally, withPoints } from './Points';

afterEach(cleanup);

describe('Points', () => {
  it('shows gains with a plus and a smile', () => {
    const { container } = render(<Points value={5} />);
    expect(container.textContent).toBe('+5');
    expect(container.querySelector('svg.lucide-smile')).not.toBeNull();
  });

  it('shows losses with a minus number and a sad face', () => {
    const { container } = render(<Points value={-10} />);
    expect(container.textContent).toBe('−10');
    expect(container.querySelector('svg.lucide-frown')).not.toBeNull();
  });

  it('keeps the words around the points', () => {
    const { container } = render(<p>{withPoints(-2, p => `Ask for <b> (${p})?`)}</p>);
    expect(container.textContent).toBe('Ask for <b> (−2)?');
  });
});

describe('PointsTally', () => {
  it('keeps its face whatever the number, so a day with nothing still reads as good and bad', () => {
    const good = render(<PointsTally kind="good" value={0} />);
    expect(good.container.textContent).toBe('+0');
    expect(good.container.querySelector('svg.lucide-smile')).not.toBeNull();
    cleanup();
    const bad = render(<PointsTally kind="bad" value={-3} />);
    expect(bad.container.textContent).toBe('−3');
    expect(bad.container.querySelector('svg.lucide-frown')).not.toBeNull();
    cleanup();
    const none = render(<PointsTally kind="bad" value={0} />);
    expect(none.container.textContent).toBe('−0');
  });
});
