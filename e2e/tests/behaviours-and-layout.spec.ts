import { test, expect } from '@playwright/test';
import { authHeaders, enterPin, loginAsAdmin, openAdminTab, selectUser, profileButton, SEEDED_PINS } from './helpers/setup';

// Runs in the shared-state project: behaviours and layouts change what the
// parent's and kids' Today screens show.
test.describe.configure({ mode: 'serial' });

async function userId(page: import('@playwright/test').Page, name: string): Promise<number> {
  const resp = await page.request.get('/api/users');
  const users = await resp.json() as { id: number; name: string }[];
  const u = users.find(x => x.name === name);
  expect(u, name).toBeTruthy();
  return u!.id;
}

test.describe('Behaviours', () => {
  test('a parent adds a behaviour on Points and taps it for a kid, then undoes it', async ({ page }) => {
    await loginAsAdmin(page);
    await openAdminTab(page, 'Points');
    await page.getByRole('button', { name: 'Add behaviour' }).click();
    await page.getByLabel('Behaviour', { exact: true }).fill('E2E Kind');
    await page.getByLabel('Points', { exact: true }).fill('4');
    await page.getByRole('button', { name: 'Add', exact: true }).click();

    const emma = await userId(page, 'Emma');
    const before = (await (await page.request.get(`/api/users/${emma}/points`)).json()).balance as number;
    await page.getByRole('button', { name: 'E2E Kind, +4 points, for Emma' }).click();
    await expect(page.getByText('+4 E2E Kind for Emma')).toBeVisible();
    await expect.poll(async () => (await (await page.request.get(`/api/users/${emma}/points`)).json()).balance).toBe(before + 4);

    await page.getByRole('button', { name: 'Undo', exact: true }).click();
    await expect.poll(async () => (await (await page.request.get(`/api/users/${emma}/points`)).json()).balance).toBe(before);
  });

  test("a signed-in parent can tap behaviours on their own Today, unless it's turned off", async ({ page }) => {
    await page.goto('/login');
    await profileButton(page, 'Alex').click();
    await enterPin(page, SEEDED_PINS[1]);
    await page.waitForURL('/');
    const panel = page.getByRole('region', { name: 'Behaviours' });
    await expect(panel).toBeVisible();
    await panel.getByRole('button', { name: /Lily/ }).click();
    await expect(panel.getByRole('button', { name: 'E2E Kind, +4 points, for Lily' })).toBeVisible();

    await page.request.put('/api/admin/settings/behaviours_on_today', { headers: await authHeaders(1), data: { value: 'false' } });
    await page.reload();
    await expect(page.getByRole('button', { name: 'Manage' })).toBeVisible();
    // Let the panel's data and the display settings arrive before checking it stays away.
    await page.waitForLoadState('networkidle');
    await expect(page.getByRole('region', { name: 'Behaviours' })).toHaveCount(0);
    await page.request.put('/api/admin/settings/behaviours_on_today', { headers: await authHeaders(1), data: { value: 'true' } });
  });
});

test.describe('Today layouts', () => {
  test('a parent sets Big buttons for a kid; the kid sees tiles', async ({ page }) => {
    const noah = await userId(page, 'Noah');
    await page.request.put(`/api/users/${noah}`, { headers: await authHeaders(1), data: { today_layout: 'big' } });
    await selectUser(page, 'Noah');
    // Tiles carry the chore's state in their name; rows don't.
    await expect(page.getByRole('button', { name: /\. (To do|Done|Not yet|Waiting for a grown-up)/ }).first()).toBeVisible();
    // No list/grid switch unless the family turns it on.
    await expect(page.getByRole('group', { name: 'Show chores as' })).toHaveCount(0);
    await page.request.put(`/api/users/${noah}`, { headers: await authHeaders(1), data: { today_layout: 'list' } });
  });

  test('with the switch turned on, a kid can flip between list and grid', async ({ page }) => {
    await page.request.put('/api/admin/settings/today_layout_mode', { headers: await authHeaders(1), data: { value: 'toggle' } });
    await selectUser(page, 'Lily');
    const sw = page.getByRole('group', { name: 'Show chores as' });
    await expect(sw).toBeVisible();
    await sw.getByRole('button', { name: 'Grid' }).click();
    await expect(sw.getByRole('button', { name: 'Grid' })).toHaveAttribute('aria-pressed', 'true');
    await expect(page.getByRole('button', { name: /\. (To do|Done|Not yet|Waiting for a grown-up)/ }).first()).toBeVisible();
    await page.request.put('/api/admin/settings/today_layout_mode', { headers: await authHeaders(1), data: { value: 'parent' } });
  });
});

test.describe('Deleting a person', () => {
  test('asks first, offers Pause, and wants the name typed', async ({ page }) => {
    const resp = await page.request.post('/api/users', { headers: await authHeaders(1), data: { name: 'E2E Delete Me' } });
    expect(resp.ok()).toBeTruthy();
    await loginAsAdmin(page);
    await openAdminTab(page, 'People');
    // The innermost box holding both the name and its Delete button: that person's row.
    const row = page.locator('div')
      .filter({ has: page.getByText('E2E Delete Me', { exact: true }) })
      .filter({ has: page.getByRole('button', { name: 'Delete user' }) })
      .last();
    await row.getByRole('button', { name: 'Delete user' }).click();

    const dialog = page.getByRole('dialog', { name: 'Delete E2E Delete Me?' });
    await expect(dialog).toBeVisible();
    await expect(dialog.getByRole('button', { name: 'Pause instead' })).toBeVisible();
    await dialog.getByRole('button', { name: 'Delete E2E Delete Me' }).click();
    await expect(dialog.getByRole('alert')).toContainText('Type E2E Delete Me exactly');
    await dialog.getByLabel('Type E2E Delete Me to confirm').fill('e2e delete me');
    await dialog.getByRole('button', { name: 'Delete E2E Delete Me' }).click();
    await expect(dialog).toHaveCount(0);
    await expect(page.getByText('E2E Delete Me', { exact: true })).toHaveCount(0);
  });

  test("a parent's own profile has no delete button", async ({ page }) => {
    await loginAsAdmin(page);
    await openAdminTab(page, 'People');
    const deletes = page.getByRole('button', { name: 'Delete user' });
    const people = await (await page.request.get('/api/users')).json() as unknown[];
    await expect(deletes).toHaveCount(people.length - 1);
  });
});
