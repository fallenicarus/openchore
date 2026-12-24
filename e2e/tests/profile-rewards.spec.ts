import { test, expect } from '@playwright/test';
import { authHeaders, loginAsAdmin, openAdminTab, profileButton } from './helpers/setup';

// Rewards on a kid's card on the profile screen, and the kid's PIN that
// guards them. Uses a kid of its own.
test('a kid gets a reward from the profile screen with a picture PIN', async ({ page }) => {
  const admin = await authHeaders(1);
  const created = await page.request.post('/api/users', { headers: admin, data: { name: 'Pixie', role: 'child' } });
  const kid = await created.json();
  const balance = async () => (await (await page.request.get(`/api/users/${kid.id}/points`)).json()).balance;
  const pictures = async (names: string[]) => {
    for (const name of names) await page.getByRole('dialog').getByRole('button', { name, exact: true }).click();
  };
  try {
    await page.request.post('/api/points/adjust', { headers: admin, data: { user_id: kid.id, amount: 110, note: 'e2e' } });

    // A parent gives them a picture PIN; it's asked for rewards by default.
    await loginAsAdmin(page);
    await openAdminTab(page, 'People');
    await page.getByText('Pixie', { exact: true }).locator('xpath=ancestor::*[.//button[@aria-label="Edit person" or @aria-label="Edit user"]][1]').getByRole('button', { name: /^Edit/ }).click();
    await page.getByRole('combobox', { name: /^PIN/ }).selectOption('pictures');
    for (const name of ['Paw', 'Star', 'Moon', 'Paw']) await page.getByRole('button', { name, exact: true }).click();
    await expect(page.getByLabel(/^Choosing a reward/)).toBeChecked();
    await expect(page.getByLabel('Opening the profile')).not.toBeChecked();
    await page.getByRole('button', { name: /^(Update|Save)/ }).click();
    await expect(page.getByLabel('Opening the profile')).toHaveCount(0);

    // Everything they can afford, then what comes next.
    await page.goto('/login');
    const ready = page.getByRole('list', { name: 'Rewards Pixie can get now' });
    await expect(ready.getByRole('button', { name: /Ice Cream Trip/ })).toBeVisible();
    await expect(page.getByRole('list', { name: 'Next rewards for Pixie' })).toContainText('New Book');

    // Cancel changes nothing.
    await ready.getByRole('button', { name: /Extra Screen Time/ }).click();
    const dialog = page.getByRole('dialog', { name: 'Get this reward?' });
    await expect(dialog).toContainText('Left after60');
    await dialog.getByRole('button', { name: 'Cancel' }).click();
    expect(await balance()).toBe(110);

    // A wrong PIN asks again; the right one gets it.
    await ready.getByRole('button', { name: /Extra Screen Time/ }).click();
    await dialog.getByRole('button', { name: 'Yes, get it' }).click();
    await pictures(['Star', 'Star', 'Star', 'Star']);
    await expect(page.getByText('Incorrect PIN')).toBeVisible();
    await page.waitForTimeout(600); // the pad clears after its shake
    await pictures(['Paw', 'Star', 'Moon', 'Paw']);
    await expect(page.getByRole('status')).toContainText('Pixie got: Extra Screen Time');
    expect(await balance()).toBe(60);
    // The page scrolls again after two stacked pop-ups.
    expect(await page.evaluate(() => document.body.style.overflow)).toBe('');
    // What 60 points still buy stays on the card.
    await expect(ready.getByRole('button', { name: /Extra Screen Time/ })).toBeVisible();
    await expect(ready.getByRole('button', { name: /Ice Cream Trip/ })).toHaveCount(0);

    // The profile itself opens with one tap; its Rewards screen asks the same.
    await profileButton(page, 'Pixie').click();
    await expect(page).toHaveURL('/');
    await page.getByRole('link', { name: 'Rewards' }).click();
    await page.getByRole('listitem').filter({ hasText: 'Skip a Chore' }).getByRole('button', { name: 'Redeem' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Yes, get it' }).click();
    await pictures(['Paw', 'Star', 'Moon', 'Paw']);
    await expect(page.getByRole('button', { name: 'Redeemed!' })).toBeVisible();
    expect(await balance()).toBe(30);
  } finally {
    await page.request.delete(`/api/users/${kid.id}`, { headers: admin });
  }
});
