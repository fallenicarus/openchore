import { test, expect } from '@playwright/test';
import { authHeaders, loginAsAdmin, openAdminTab } from './helpers/setup';

// No real calendar is reachable from the tests, so the screens are given
// canned answers; reading feeds is covered by the Go tests.
function view(extra: object = {}) {
  const day = (n: number) => {
    const d = new Date();
    d.setDate(d.getDate() + n);
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
  };
  const event = (title: string, n: number) => ({ title, all_day: true, start_date: day(n), end_date: day(n), color: '#ff9b83', user_id: null });
  return { visible: true, configured: true, stale: false, today: day(0), events: [event('Birthday party', 0), event('Piano lesson', 2)], ...extra };
}

test.describe('Calendar', () => {
  test('wallpaper wall shows today and the coming days', async ({ page, request }) => {
    const headers = await authHeaders(1);
    await request.put('/api/admin/settings/wall_style', { headers, data: { value: 'wallpaper' } });
    try {
      await page.route('**/api/calendar', (route) => route.fulfill({ json: view({ stale: true }) }));
      await page.goto('/ambient');
      await expect(page.getByTestId('wall-today')).toContainText('Birthday party');
      await expect(page.getByTestId('wall-coming')).toContainText('Piano lesson');
      await expect(page.getByText('Calendar may be out of date')).toBeVisible();
      await expect(page.getByRole('button', { name: 'Tap anywhere to start' })).toBeVisible();
    } finally {
      await request.put('/api/admin/settings/wall_style', { headers, data: { value: 'classic' } });
    }
  });

  test('a parent adds a calendar, its address stays hidden, and their screen shows it', async ({ page, request }) => {
    await loginAsAdmin(page);
    await openAdminTab(page, 'Settings');
    const section = page.getByRole('region', { name: 'Calendars' });
    await section.getByLabel('Name').fill('Family plans');
    await section.getByLabel('Secret iCal address').fill('https://calendar.invalid/secret-123.ics');
    await section.getByRole('button', { name: 'Add calendar' }).click();
    await expect(section.getByRole('group', { name: 'Family plans' })).toBeVisible();
    await expect(page.locator('body')).not.toContainText('secret-123');

    await page.route('**/api/me/calendar', (route) => route.fulfill({ json: view() }));
    await page.goto('/');
    await expect(page.getByRole('region', { name: 'My calendar' })).toContainText('Birthday party');

    const headers = await authHeaders(1);
    for (const f of await (await request.get('/api/admin/calendars', { headers })).json()) {
      await request.delete(`/api/admin/calendars/${f.id}`, { headers });
    }
  });
});
