import { test, expect } from '@playwright/test';
import { loginAsAdmin, openAdminTab, authHeaders } from './helpers/setup';

const API = `http://localhost:${process.env.E2E_API_PORT || '8080'}/api`;

// Changes household-wide settings (the wall style and the Wall AI choices),
// so it runs in the shared-state project and puts them back.
test.afterAll(async ({ request }) => {
  const headers = await authHeaders(1);
  const put = (key: string, value: string) => request.put(`${API}/admin/settings/${key}`, { headers, data: { value } });
  await put('wall_style', 'classic');
  for (const [key, value] of [['wallai_fun', 'alternate'], ['wallai_reveal', 'anytime'], ['wallai_word', 'true']]) {
    await put(key, value);
  }
  await request.put(`${API}/admin/wall-ai/open-today`, { headers, data: { open: false } });
});

test('a parent sets up riddles, locks answers, and the wall shows them', async ({ page, request }) => {
  const headers = await authHeaders(1);
  await request.put(`${API}/admin/settings/wall_style`, { headers, data: { value: 'wallpaper' } });

  await loginAsAdmin(page);
  await openAdminTab(page, 'Settings');
  const section = page.getByRole('region', { name: 'Wall AI' });
  await section.getByRole('radio', { name: 'Riddle', exact: true }).check();
  await expect(section.getByText('Saved')).toBeVisible();
  await section.getByRole('radio', { name: 'Parents decide' }).check();
  await expect(section.getByRole('checkbox', { name: /Open answers today/ })).not.toBeChecked();

  // No AI connection in the test stack: the note is skipped, the word and riddle come from the built-in list.
  await section.getByRole('button', { name: 'Write it now' }).click();
  await expect(section.getByText('No AI connection, so the note was skipped.')).toBeVisible();

  await page.goto('/ambient');
  const wall = page.getByTestId('wallpaper-wall');
  await expect(wall.getByRole('region', { name: 'Word of the day' })).toBeVisible();
  const riddle = wall.getByRole('region', { name: 'Riddle of the day' });
  await expect(riddle).toBeVisible();
  await expect(wall.getByTestId('wall-summary')).toHaveCount(0); // no summary when it can't be written
  await expect(riddle.getByRole('button', { name: 'Answer locked' })).toBeDisabled();
  await expect(riddle.getByText('Ask a parent to open answers.')).toBeVisible();
  await page.screenshot({ path: 'test-results/wall-ai-locked.png' });

  // Tapping a card's buttons doesn't leave the wall.
  const before = await riddle.locator('p').first().innerText();
  await riddle.getByRole('button', { name: 'New one' }).click();
  await expect(riddle.locator('p').first()).not.toHaveText(before);
  await expect(page).toHaveURL(/\/ambient/);

  // A parent opens answers; the wall then reveals on tap.
  await request.put(`${API}/admin/wall-ai/open-today`, { headers, data: { open: true } });
  await page.reload();
  const open = page.getByTestId('wallpaper-wall').getByRole('region', { name: 'Riddle of the day' });
  await open.getByRole('button', { name: 'Show answer' }).click();
  await expect(open.getByRole('status')).toBeVisible();
  await open.getByRole('button', { name: 'Hide' }).click();
  await expect(open.getByRole('status')).toHaveCount(0);
});
