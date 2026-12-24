import { test, expect } from '@playwright/test';
import { authHeaders, loginAsAdmin, openAdminTab, selectUser } from './helpers/setup';

test("a holiday gives a kid Saturday's chores on a weekday, and ending it brings theirs back", async ({ page, request }) => {
  const weekday = new Date().getDay();
  const isWeekend = weekday === 0 || weekday === 6;
  const headers = await authHeaders(1);
  // A kid of their own, so no other spec's chores change.
  const kid = await (await request.post('/api/users', { headers, data: { name: 'Holly', role: 'child' } })).json();
  const chore = async (title: string, day: number) => {
    const c = await (await request.post('/api/chores', { headers, data: { title, category: 'core', points_value: 20 } })).json();
    await request.post(`/api/chores/${c.id}/schedules`, { headers, data: { assigned_to: kid.id, day_of_week: day, start_date: '2026-01-01' } });
    return c.id as number;
  };
  const ids = [await chore('Pack school bag', weekday), await chore('Wash the car', 6)];
  page.on('dialog', (d) => d.accept());

  try {
    await loginAsAdmin(page);
    await openAdminTab(page, 'Settings');
    const section = page.getByRole('region', { name: 'Holidays' });
    await section.getByLabel('Name').fill('Holly break');
    await section.getByLabel('Everyone').uncheck();
    await section.getByLabel('Holly', { exact: true }).check();
    if (!isWeekend) await expect(section.getByLabel(/Wash the car/)).toBeChecked();
    await section.getByRole('button', { name: 'Add holiday' }).click();
    await expect(section.getByText('Holiday saved.')).toBeVisible();
    const row = section.getByRole('group', { name: 'Holly break' });
    await expect(row).toContainText('On now');
    await expect(row).toContainText('No penalties');
    if (process.env.HOLIDAY_SHOTS) await section.screenshot({ path: `${process.env.HOLIDAY_SHOTS}/manage.png` });

    await page.goto('/ambient');
    // Doors get too small for their detail lines once other specs have added people.
    await expect(page.getByRole('group', { name: 'Holly' }).getByText('Holiday')).toBeAttached();
    if (process.env.HOLIDAY_SHOTS) await page.screenshot({ path: `${process.env.HOLIDAY_SHOTS}/wall.png` });

    await selectUser(page, 'Holly');
    await expect(page.getByText('Holiday: Holly break')).toBeVisible();
    if (!isWeekend) {
      await expect(page.getByText('Wash the car')).toBeVisible();
      await expect(page.getByText('Pack school bag')).toHaveCount(0);
    }
    if (process.env.HOLIDAY_SHOTS) await page.screenshot({ path: `${process.env.HOLIDAY_SHOTS}/kid.png` });

    await loginAsAdmin(page);
    await openAdminTab(page, 'Settings');
    await section.getByRole('button', { name: 'End Holly break now' }).click();
    await expect(section.getByText('Holiday ended.')).toBeVisible();
    await expect(row).toHaveCount(0);
    const chores = await (await request.get(`/api/users/${kid.id}/chores`)).json();
    expect(chores.map((c: { title: string }) => c.title)).toContain('Pack school bag');
  } finally {
    for (const id of ids) await request.delete(`/api/chores/${id}`, { headers });
    await request.delete(`/api/users/${kid.id}`, { headers });
  }
});
