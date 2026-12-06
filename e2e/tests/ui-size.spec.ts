import { test, expect, type Page } from '@playwright/test';
import { selectUser } from './helpers/setup';

const scale = (page: Page) =>
  page.evaluate(() => Number(getComputedStyle(document.documentElement).getPropertyValue('--ui-scale')));
const noSideScroll = (page: Page) =>
  page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1);

test.describe('Screen size', () => {
  test('auto grows on a laptop screen and leaves a phone alone', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/ambient');
    expect(await scale(page)).toBe(1.25);

    await page.setViewportSize({ width: 390, height: 800 });
    await expect.poll(() => scale(page)).toBe(1);
  });

  test('a person picks a size in the switcher, it sticks on this device, and nothing overflows', async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await selectUser(page, 'Emma');
    await page.goto('/');
    await page.getByRole('button', { name: 'Emma: switch person' }).click();
    const group = page.getByRole('group', { name: 'Screen size' });
    await expect(group.getByRole('radio', { name: 'Auto' })).toBeChecked();

    await group.getByRole('radio', { name: 'Extra large' }).check();
    await expect.poll(() => scale(page)).toBe(1.5);
    expect(await noSideScroll(page)).toBe(true);

    await group.getByRole('radio', { name: 'Normal' }).check();
    await expect.poll(() => scale(page)).toBe(1);

    // It is remembered after a reload, and applies to the wall too.
    await group.getByRole('radio', { name: 'Large', exact: true }).check();
    await page.goto('/ambient');
    expect(await scale(page)).toBe(1.25);
    expect(await noSideScroll(page)).toBe(true);
    // The wall still fills the screen without scrolling.
    expect(await page.evaluate(() => document.documentElement.scrollHeight <= window.innerHeight + 1)).toBe(true);
  });

  test('a bigger size never squeezes the layout below 900px', async ({ page }) => {
    await page.setViewportSize({ width: 1024, height: 768 });
    await page.addInitScript(() => localStorage.setItem('openchore_ui_size', 'xl'));
    await page.goto('/ambient');
    const s = await scale(page);
    expect(s).toBeGreaterThan(1);
    expect(1024 / s).toBeGreaterThanOrEqual(900);
  });
});
