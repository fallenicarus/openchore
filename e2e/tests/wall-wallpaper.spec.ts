import { test, expect } from '@playwright/test';
import { loginAsAdmin, openAdminTab, authHeaders } from './helpers/setup';

// Changes a household-wide setting (the wall's style), so it runs in the
// shared-state project and puts it back.
test.afterAll(async ({ request }) => {
  await request.put(`http://localhost:${process.env.E2E_API_PORT || '8080'}/api/admin/settings/wall_style`, {
    headers: await authHeaders(1),
    data: { value: 'classic' },
  });
});

test('a parent switches the wall to wallpaper and back', async ({ page }) => {
  await loginAsAdmin(page);
  await openAdminTab(page, 'Settings');
  const section = page.getByRole('region', { name: 'Wall display' });
  await section.getByRole('radio', { name: 'Wallpaper', exact: true }).check();
  await expect(section.getByText('Saved')).toBeVisible();
  await expect(section.getByRole('radio', { name: 'Bundled landscapes' })).toBeChecked();

  await page.goto('/ambient');
  const wall = page.getByTestId('wallpaper-wall');
  await expect(wall).toBeVisible();
  await expect(wall.getByTestId('wall-clock')).toHaveText(/\d{1,2}:\d{2}/);
  await expect(wall.locator('[data-wallpaper]')).toHaveCount(1);
  const chores = wall.getByRole('region', { name: "Today's chores" });
  await expect(chores.getByText('Emma')).toBeVisible();
  await expect(chores.locator('svg.oc-mark').first()).toBeVisible();
  await page.screenshot({ path: 'test-results/wall-wallpaper.png' });

  await wall.click({ position: { x: 400, y: 300 } });
  await expect(page).toHaveURL('/login');
});
