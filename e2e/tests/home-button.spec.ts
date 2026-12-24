import { test, expect, type Page } from '@playwright/test';
import { enterPin, loginAsAdmin, profileButton, selectUser } from './helpers/setup';

const home = (page: Page) => page.getByRole('button', { name: 'Home', exact: true });
const sessionStatus = async (page: Page) => (await page.request.get('/api/auth/me')).status();

/** The button is big enough for small hands: at least 44px each way. */
const expectBigTarget = async (page: Page) => {
  const box = await home(page).boundingBox();
  expect(box).not.toBeNull();
  expect(box!.width).toBeGreaterThanOrEqual(44);
  expect(box!.height).toBeGreaterThanOrEqual(44);
};

test.describe('Home button', () => {
  test('on a kid\'s screens it is big, sits by the switcher, and signs out to the wall', async ({ page }) => {
    await selectUser(page, 'Emma');
    for (const path of ['/', '/week']) {
      await page.goto(path);
      await expect(home(page)).toBeVisible();
      await expectBigTarget(page);
      // Beside the account switcher, not somewhere else on the page.
      const switcher = await page.getByRole('button', { name: 'Emma: switch person' }).boundingBox();
      const button = await home(page).boundingBox();
      expect(Math.abs((button!.y + button!.height / 2) - (switcher!.y + switcher!.height / 2))).toBeLessThan(40);
    }

    await page.goto('/');
    await home(page).click();
    await expect(page).toHaveURL('/ambient');
    await expect.poll(() => sessionStatus(page)).toBe(401);
    await expect(page).toHaveURL('/ambient');
    // Nobody is signed in on the wall, so there is nothing to go home from.
    await expect(home(page)).toHaveCount(0);
  });

  test('still lands on the wall when the session ends while it is opening', async ({ page }) => {
    await selectUser(page, 'Emma');
    // Slow the page down, so the wall is still being drawn when it happens.
    const cdp = await page.context().newCDPSession(page);
    await cdp.send('Emulation.setCPUThrottlingRate', { rate: 6 });
    const visited: string[] = [];
    page.on('framenavigated', (f) => visited.push(new URL(f.url()).pathname));
    await page.goto('/');
    await expect(home(page)).toBeVisible();
    await page.waitForLoadState('networkidle');
    await home(page).evaluate((button: HTMLElement) => {
      button.click();
      setTimeout(() => window.dispatchEvent(new Event('openchore:session-expired')), 0);
    });
    await expect(page.getByText('Tap anywhere to start').first()).toBeVisible();
    await expect(page).toHaveURL('/ambient');
    expect(visited).not.toContain('/login');
  });

  test('the wall no longer hides the mouse pointer', async ({ page }) => {
    await page.goto('/ambient');
    await expect(page.getByText('Tap anywhere to start').first()).toBeVisible();
    const hidden = await page.evaluate(() =>
      Array.from(document.querySelectorAll('body *')).some((el) => getComputedStyle(el).cursor === 'none'));
    expect(hidden).toBe(false);
  });

  test('on Manage and Reports it asks first; Stay keeps the session, Sign out goes home', async ({ page }) => {
    await loginAsAdmin(page);
    for (const path of ['/admin/dashboard', '/admin/reports']) {
      await page.goto(path);
      await expect(home(page)).toBeVisible();
      await expectBigTarget(page);
    }

    // Stay here: the dialog closes and nothing changes.
    await home(page).click();
    const dialog = page.getByRole('dialog', { name: 'Leave and sign out?' });
    await expect(dialog).toBeVisible();
    await dialog.getByRole('button', { name: 'Stay here' }).click();
    await expect(dialog).toHaveCount(0);
    await expect(page).toHaveURL('/admin/reports');
    expect(await sessionStatus(page)).toBe(200);

    // Sign out and go home: the wall, with the session gone.
    await home(page).click();
    await page.getByRole('dialog', { name: 'Leave and sign out?' }).getByRole('button', { name: 'Sign out and go home' }).click();
    await expect(page).toHaveURL('/ambient');
    await expect.poll(() => sessionStatus(page)).toBe(401);
    await expect(page).toHaveURL('/ambient');
  });

  test('the sign-in picker has it (replacing "Wall display"); PIN and setup do not', async ({ page }) => {
    await page.goto('/login');
    await expect(profileButton(page, 'Alex')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Wall display' })).toHaveCount(0);
    await expect(home(page)).toBeVisible();
    await expectBigTarget(page);
    // Nobody is signed in, so it just opens the wall.
    await home(page).click();
    await expect(page).toHaveURL('/ambient');
    await page.goto('/login');

    // The PIN pad for a parent.
    await profileButton(page, 'Alex').click();
    await expect(page.getByRole('button', { name: '1', exact: true })).toBeVisible();
    await expect(home(page)).toHaveCount(0);
    await enterPin(page, '1234');
    await page.waitForURL('/');
    await expect(home(page)).toBeVisible();
    await page.request.post('/api/auth/logout');

    await page.goto('/setup');
    await page.waitForLoadState('networkidle');
    await expect(home(page)).toHaveCount(0);
  });

  test('on a phone it fits beside the title and the switcher', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await selectUser(page, 'Emma');
    // Polled as a whole: the picker has a Home button too, and it can still be
    // on screen for a moment while the next screen opens.
    const inView = () => expect.poll(async () => {
      const box = await home(page).boundingBox();
      return !!box && box.x >= 0 && box.x + box.width <= 390;
    }).toBe(true);
    await inView();
    await page.request.post('/api/auth/logout');

    await loginAsAdmin(page);
    const title = page.getByRole('heading', { level: 1, name: 'Manage' });
    expect(await title.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
    await inView();
    await page.goto('/admin/reports');
    await inView();
  });
});
