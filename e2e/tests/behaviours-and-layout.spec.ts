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

test.describe('Behaviour requests', () => {
  test('a kid asks, a parent approves with a note, and the kid sees it', async ({ page }) => {
    const lily = await userId(page, 'Lily');
    const admin = await authHeaders(1);
    await page.request.post('/api/behaviours', { headers: admin, data: { name: 'E2E Helped', points: 6 } });
    const balance = async () => (await (await page.request.get(`/api/users/${lily}/points`)).json()).balance as number;

    // Switched on in Manage, People.
    await loginAsAdmin(page);
    await openAdminTab(page, 'People');
    await page.getByText('Lily', { exact: true }).first()
      .locator('xpath=ancestor::*[.//button[@aria-label="Edit user"]][1]')
      .getByRole('button', { name: 'Edit user' }).click();
    await page.getByLabel('See behaviours').check();
    await page.getByRole('button', { name: /Update/ }).click();
    await expect(page.getByLabel('See behaviours')).toHaveCount(0);

    await selectUser(page, 'Lily');
    const before = await balance();
    await page.getByRole('button', { name: /^Behaviours/ }).click();
    // The lists start folded.
    await expect(page.getByRole('button', { name: 'Ask a grown-up for E2E Helped' })).toHaveCount(0);
    await page.getByRole('button', { name: /^Could earn/ }).click();
    await page.getByRole('button', { name: 'Ask a grown-up for E2E Helped' }).click();
    await page.getByRole('button', { name: 'Ask', exact: true }).click();
    await expect(page.getByText('Waiting', { exact: true })).toBeVisible();
    await page.screenshot({ path: 'test-results/kid-waiting.png', fullPage: true });
    expect(await balance()).toBe(before);

    await page.context().clearCookies();
    await page.goto('/login');
    await profileButton(page, 'Alex').click();
    await enterPin(page, SEEDED_PINS[1]);
    await page.waitForURL('/');
    const card = page.getByRole('article', { name: 'E2E Helped for Lily' });
    await card.getByRole('button', { name: 'Add a note' }).click();
    await card.getByLabel(/Note for Lily/).fill('Nice work');
    await page.screenshot({ path: 'test-results/parent-today.png', fullPage: true });
    await page.getByRole('button', { name: 'Manage' }).click();
    await openAdminTab(page, /^Approvals/i);
    await expect(card).toBeVisible();
    await card.getByRole('button', { name: 'Add a note' }).click();
    await card.getByLabel(/Note for Lily/).fill('Nice work');
    await page.screenshot({ path: 'test-results/manage-approvals.png', fullPage: true });
    await card.getByRole('button', { name: 'Approve' }).click();
    await expect(card).toHaveCount(0);
    expect(await balance()).toBe(before + 6);

    await page.context().clearCookies();
    await selectUser(page, 'Lily');
    await expect(page.getByText('Approved', { exact: true })).toBeVisible();
    await expect(page.getByText('Note: Nice work')).toBeVisible();
    await page.setViewportSize({ width: 390, height: 844 });
    await page.screenshot({ path: 'test-results/kid-approved-phone.png' });
    await page.request.put(`/api/users/${lily}`, { headers: admin, data: { behaviours_visible: false } });
    await page.reload();
    await page.waitForLoadState('networkidle');
    await expect(page.getByRole('button', { name: /^Behaviours/ })).toHaveCount(0);
  });
});

test.describe('Behaviour summary', () => {
  test('a parent sets a target; the kid card shows today; the bonus is paid once and undo asks the parent', async ({ page }) => {
    const admin = await authHeaders(1);
    const noah = await userId(page, 'Noah');
    const balance = async () => (await (await page.request.get(`/api/users/${noah}/points`)).json()).balance as number;
    await page.request.put(`/api/users/${noah}`, { headers: admin, data: { behaviours_visible: true } });
    const kind = await (await page.request.post('/api/behaviours', { headers: admin, data: { name: 'E2E Sum Kind', points: 3 } })).json() as { id: number };
    await page.request.post('/api/behaviours', { headers: admin, data: { name: 'E2E Sum Rude', points: -1 } });

    // The parent's settings.
    await loginAsAdmin(page);
    await openAdminTab(page, 'Settings');
    const section = page.getByRole('region', { name: /Behaviour points/ });
    await section.getByLabel('Daily target for Noah').fill('5');
    await section.getByLabel('Daily target for Noah').press('Tab');
    await expect(section.getByText('Saved')).toBeVisible();
    await section.getByLabel('Bonus for Noah').fill('2');
    await section.getByLabel('Bonus for Noah').press('Tab');
    await expect(section.getByLabel('Bonus for Noah')).toHaveValue('2');
    await expect(section.getByLabel('Wall display for Noah')).toHaveValue('hidden');

    // Two of the first and one of the second: 6 - 1 = 5, which reaches the target.
    const before = await balance();
    for (const id of [kind.id, kind.id]) {
      await page.request.post(`/api/behaviours/${id}/apply`, { headers: admin, data: { user_id: noah } });
    }
    const rude = (await (await page.request.get('/api/behaviours', { headers: admin })).json() as { id: number; name: string }[]).find(b => b.name === 'E2E Sum Rude')!;
    await page.request.post(`/api/behaviours/${rude.id}/apply`, { headers: admin, data: { user_id: noah } });
    expect(await balance()).toBe(before + 6 - 1 + 2);

    await page.context().clearCookies();
    await selectUser(page, 'Noah');
    const toggle = page.getByRole('button', { name: /^Behaviours/ });
    await expect(toggle).toContainText('Target 5 of 5');
    await expect(toggle).toContainText('+6');
    await expect(toggle).toContainText('−1');
    await toggle.click();
    await expect(page.getByText('Reached', { exact: true })).toBeVisible();
    await expect(page.getByText('Bonus of +2 points paid today.')).toBeVisible();
    await expect(page.getByText('E2E Sum Kind ×2 +6')).toBeVisible();
    await expect(page.getByText('E2E Sum Rude ×1 −1')).toBeVisible();
    // Kids can still ask, for good and for bad ones.
    await page.getByRole('button', { name: /^Could earn/ }).click();
    await page.getByRole('button', { name: /^Could lose/ }).click();
    await expect(page.getByRole('region', { name: 'Could earn' })).toContainText('E2E Sum Kind');
    await expect(page.getByRole('region', { name: 'Could lose' }).getByRole('button', { name: 'Ask a grown-up for E2E Sum Rude' })).toBeVisible();
    await page.screenshot({ path: 'test-results/kid-behaviour-day.png', fullPage: true });

    // Giving the negative one again takes them under the target: the parent chooses.
    await page.context().clearCookies();
    await loginAsAdmin(page);
    await openAdminTab(page, 'Points');
    await page.getByRole('button', { name: 'E2E Sum Rude, −1 points, for Noah' }).click();
    const prompt = page.getByRole('alert').filter({ hasText: 'daily bonus' });
    await expect(prompt).toContainText('4 of 5');
    expect(await balance()).toBe(before + 6 - 2 + 2);
    await prompt.getByRole('button', { name: 'Keep the bonus' }).click();
    await expect(prompt).toHaveCount(0);
    expect(await balance()).toBe(before + 6 - 2 + 2);
    await page.getByRole('button', { name: 'E2E Sum Rude, −1 points, for Noah' }).click();
    await page.getByRole('alert').filter({ hasText: 'daily bonus' }).getByRole('button', { name: 'Take the bonus back' }).click();
    await expect.poll(balance).toBe(before + 6 - 3);

    // Leave it off for the other tests.
    await page.request.put(`/api/users/${noah}/behaviour-goal`, { headers: admin, data: { target: 0, bonus: 0, wall_mode: 'hidden' } });
    await page.request.put(`/api/users/${noah}`, { headers: admin, data: { behaviours_visible: false } });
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
