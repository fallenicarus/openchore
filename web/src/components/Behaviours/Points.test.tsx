// @vitest-environment jsdom
import { describe, it, expect, afterEach } from 'vitest';
import { render, cleanup } from '@testing-library/react';
import { Points, withPoints } from './Points';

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
