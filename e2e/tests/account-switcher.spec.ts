import { test, expect, type Page } from '@playwright/test';
import { enterPin, loginAsAdmin, selectUser } from './helpers/setup';

const openSwitcher = async (page: Page, name: string) => {
  await page.getByRole('button', { name: `${name}: switch person` }).click();
  await expect(page.getByRole('dialog', { name: 'Switch person' })).toBeVisible();
};
const person = (page: Page, name: string) =>
  page.getByRole('list', { name: 'Family' }).getByRole('button', { name });
const signedInAs = async (page: Page) => (await (await page.request.get('/api/auth/me')).json()).user.name;

test.describe('Switch person', () => {
  test('a profile without a PIN switches in one tap and lands on Today', async ({ page }) => {
    await selectUser(page, 'Emma');
    await page.goto('/week');
    await openSwitcher(page, 'Emma');
    await person(page, 'Lily').click();
    await expect(page).toHaveURL('/');
    await expect(page.getByRole('button', { name: 'Lily: switch person' })).toContainText('Lily');
    await expect(page.getByRole('dialog')).toHaveCount(0);
    expect(await signedInAs(page)).toBe('Lily');
  });

  test('a parent needs their PIN; a wrong one or Back changes nothing', async ({ page }) => {
    await selectUser(page, 'Emma');
    await openSwitcher(page, 'Emma');
    await person(page, 'Alex').click();
    await enterPin(page, '9999');
    await expect(page.getByText('Incorrect PIN')).toBeVisible();
    expect(await signedInAs(page)).toBe('Emma');
    await page.getByRole('button', { name: 'Back', exact: true }).click();
    await person(page, 'Alex').click();
    await enterPin(page, '1234');
    await expect(page.getByRole('button', { name: 'Alex: switch person' })).toBeVisible();
    expect(await signedInAs(page)).toBe('Alex');
  });

  test('works from Manage and Reports, without "My settings"', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await loginAsAdmin(page);
    // The title still fits beside the picture on a phone.
    const title = page.getByRole('heading', { level: 1, name: 'Manage' });
    expect(await title.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
    await page.goto('/admin/reports');
    await openSwitcher(page, 'Alex');
    await expect(page.getByRole('button', { name: /^My settings/ })).toHaveCount(0);
    await page.keyboard.press('Escape');
    await page.goto('/admin/dashboard');
    await openSwitcher(page, 'Alex');
    await expect(page.getByRole('button', { name: 'Quick assign' })).toHaveCount(0);
    await person(page, 'Noah').click();
    await expect(page).toHaveURL('/');
    await expect(page.getByRole('button', { name: 'Noah: switch person' })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Manage' })).toHaveCount(0);
  });

  test('Wall display signs out and opens the wall', async ({ page }) => {
    await selectUser(page, 'Emma');
    await openSwitcher(page, 'Emma');
    await page.getByRole('button', { name: /^Wall display/ }).click();
    await expect(page).toHaveURL('/ambient');
    await expect.poll(async () => (await page.request.get('/api/auth/me')).status()).toBe(401);
    await expect(page).toHaveURL('/ambient');
    await expect(page.getByRole('button', { name: /switch person/ })).toHaveCount(0);
  });
});
