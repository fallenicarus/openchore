import { test, expect } from '@playwright/test';
import { loginAsAdmin, openAdminTab, authHeaders, enterPin } from './helpers/setup';

const API = `http://localhost:${process.env.E2E_API_PORT || '8080'}/api`;

// Changes household-wide settings (the wall's style, the Wall AI choices), so
// it runs in the shared-state project and puts them back. Both tests live in
// one file on purpose: files run in parallel workers, and two files changing
// wall_style at once would trip each other.
test.afterAll(async ({ request }) => {
  const headers = await authHeaders(1);
  const put = (key: string, value: string) => request.put(`${API}/admin/settings/${key}`, { headers, data: { value } });
  await put('wall_style', 'classic');
  // The Wall AI test below also changes these.
  for (const [key, value] of [['wallai_fun', 'alternate'], ['wallai_reveal', 'anytime'], ['wallai_word', 'true']]) {
    await put(key, value);
  }
  // The wall sleep tests below turn overnight sleep on.
  for (const [key, value] of [['wall_sleep', 'false'], ['wall_sleep_dim', 'true'], ['wall_sleep_weekend_wake', '07:30']]) {
    await put(key, value);
  }
  await request.put(`${API}/admin/wall-ai/open-today`, { headers, data: { open: false } });
  // The wall people test below switches Alex off the wall.
  for (const id of [1, 3]) {
    await request.put(`${API}/users/${id}/wall-prefs`, { headers, data: { show_on_wall: true, show_extras: false } });
  }
});

test('the wall shows one number per person a parent allows, and never behaviour names', async ({ page }) => {
  const headers = await authHeaders(1);
  const users = await (await page.request.get(`${API}/users`)).json() as { id: number; name: string }[];
  const emma = users.find(u => u.name === 'Emma')!;
  const b = await (await page.request.post(`${API}/behaviours`, { headers, data: { name: 'Zorgblat Wall Kind', points: 4 } })).json() as { id: number };
  await page.request.post(`${API}/behaviours/${b.id}/apply`, { headers, data: { user_id: emma.id } });
  await page.request.put(`${API}/admin/settings/wall_style`, { headers, data: { value: 'wallpaper' } });
  const goal = (change: object) => page.request.put(`${API}/users/${emma.id}/behaviour-goal`, { headers, data: change });

  // Hidden by default: no badge.
  await goal({ target: 0, bonus: 0, wall_mode: 'hidden' });
  await page.goto('/ambient');
  const wall = page.getByTestId('wallpaper-wall');
  await expect(wall.getByRole('region', { name: "Today's chores" }).getByText('Emma')).toBeVisible();
  await expect(page.getByTestId(`wall-badge-${emma.id}`)).toHaveCount(0);

  await goal({ wall_mode: 'positive' });
  await page.reload();
  const badge = page.getByTestId(`wall-badge-${emma.id}`);
  await expect(badge).toBeVisible();
  await expect(badge).toContainText(/\+\d+/);
  await expect(wall).not.toContainText('Zorgblat');
  const raw = await (await page.request.get(`${API}/wallpapers`)).text();
  expect(raw).not.toContain('Zorgblat');
  await wall.getByRole('region', { name: "Today's chores" }).screenshot({ path: 'test-results/wall-badge.png' });

  await goal({ wall_mode: 'hidden' });
  await page.reload();
  await expect(page.getByTestId(`wall-badge-${emma.id}`)).toHaveCount(0);
  // The next test starts from the classic wall.
  await page.request.put(`${API}/admin/settings/wall_style`, { headers, data: { value: 'classic' } });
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

test('the wall lists parents, can leave someone off, and a tapped name signs in', async ({ page, request }) => {
  const headers = await authHeaders(1);
  await request.put(`${API}/admin/settings/wall_style`, { headers, data: { value: 'wallpaper' } });
  await request.put(`${API}/users/1/wall-prefs`, { headers, data: { show_on_wall: true } });

  await page.goto('/ambient');
  const wall = page.getByTestId('wallpaper-wall');
  const chores = wall.getByRole('region', { name: "Today's chores" });
  // Parents are listed by default, even with nothing to do today.
  await expect(chores.getByRole('button', { name: /Emma/ })).toBeVisible();
  await expect(chores.getByRole('button', { name: /Jamie/ })).toBeVisible();
  await expect(chores.getByRole('button', { name: /Alex/ })).toBeVisible();

  // Switched off in Manage → Settings → Wall people, someone leaves the list.
  await request.put(`${API}/users/1/wall-prefs`, { headers, data: { show_on_wall: false } });
  await page.reload();
  await expect(chores.getByRole('button', { name: /Emma/ })).toBeVisible();
  await expect(chores.getByRole('button', { name: /Alex/ })).toHaveCount(0);

  // Tapping a name with a PIN asks for it, and doesn't count as "tap anywhere to start".
  await chores.getByRole('button', { name: /Jamie/ }).click();
  await expect(page).toHaveURL(/\/u\/jamie$/);
  await enterPin(page, '5678');
  await expect(page).toHaveURL('/');

  // The reload button is there, faint but findable, and keeps the wall on screen.
  await page.goto('/ambient');
  await page.getByRole('button', { name: 'Reload the wall' }).click();
  await expect(page).toHaveURL('/ambient');
  await expect(wall).toBeVisible();
  await expect(wall.getByRole('region', { name: "Today's chores" }).getByRole('button', { name: /Emma/ })).toBeVisible();

  // Someone with no PIN goes straight in.
  await page.getByRole('region', { name: "Today's chores" }).getByRole('button', { name: /Emma/ }).click();
  await expect(page).toHaveURL('/');
});

test('a parent turns the wall list and the word and joke on or off per person', async ({ page, request }) => {
  // Start from the defaults; the test above leaves Alex off the wall.
  const headers = await authHeaders(1);
  for (const id of [1, 3]) {
    await request.put(`${API}/users/${id}/wall-prefs`, { headers, data: { show_on_wall: true, show_extras: false } });
  }
  await loginAsAdmin(page);
  await openAdminTab(page, 'Settings');
  const section = page.getByRole('region', { name: 'Wall people' });
  const onWall = section.getByRole('group', { name: "Listed in the wall's chore list" });
  const extras = section.getByRole('group', { name: 'Word and joke on their own screen' });

  // Defaults: everyone listed on the wall, nobody gets the word and joke on their own screen.
  await expect(onWall.getByRole('checkbox', { name: 'Alex' })).toBeChecked();
  await expect(onWall.getByRole('checkbox', { name: 'Emma' })).toBeChecked();
  await expect(extras.getByRole('checkbox', { name: 'Emma' })).not.toBeChecked();

  await extras.getByRole('checkbox', { name: 'Emma' }).click();
  await expect(section.getByText('Saved.')).toBeVisible();
  await expect(extras.getByRole('checkbox', { name: 'Emma' })).toBeChecked();
  await expect(onWall.getByRole('checkbox', { name: 'Emma' })).toBeChecked(); // the other choice is untouched

  await onWall.getByRole('checkbox', { name: 'Alex' }).click();
  await expect(section.getByText('Saved.')).toBeVisible();
  await expect(onWall.getByRole('checkbox', { name: 'Alex' })).not.toBeChecked();
});

for (const style of ['classic', 'wallpaper']) test.describe(`wall sleep (${style} wall)`, () => {
  // A touch screen sends no mouse move before the tap, like the wall iPad.
  test.use({ hasTouch: true });

  test.beforeEach(async ({ request }) => {
    const headers = await authHeaders(1);
    for (const [key, value] of [
      ['wall_style', style],
      ['wall_sleep', 'true'], ['wall_sleep_start', '22:00'], ['wall_sleep_wake', '06:00'],
      ['wall_sleep_weekend_start', '23:00'], ['wall_sleep_weekend_wake', '07:30'],
      ['wall_sleep_dim', 'true'], ['wall_sleep_dim_start', '20:00'],
    ]) {
      await request.put(`${API}/admin/settings/${key}`, { headers, data: { value } });
    }
  });

  // 2026-12-07 is a Monday, 2026-12-12 a Saturday (the page's own clock).
  const openAt = async (page: import('@playwright/test').Page, when: string) => {
    await page.clock.install({ time: new Date(when) });
    await page.goto('/ambient');
  };

  test('goes black overnight, wakes on a tap for two minutes, and the tap does not sign in', async ({ page }) => {
    await openAt(page, '2026-12-07T23:30:00');
    const asleep = page.getByTestId('wall-asleep');
    await expect(asleep).toBeVisible();

    await asleep.click();
    await expect(asleep).toHaveCount(0);
    await expect(page).toHaveURL(/\/ambient$/);

    await page.clock.runFor('01:00');
    await expect(asleep).toHaveCount(0);
    // Two minutes after the last touch, it goes dark again.
    await page.clock.runFor('01:30');
    await expect(asleep).toBeVisible();
  });

  test('dims in the evening and stays usable', async ({ page }) => {
    await openAt(page, '2026-12-07T20:30:00');
    await expect(page.getByTestId('wall-dim')).toBeVisible();
    await expect(page.getByTestId('wall-asleep')).toHaveCount(0);
  });

  test('is lit by day and when switched off', async ({ page, request }) => {
    await openAt(page, '2026-12-07T12:00:00');
    await expect(page.getByTestId('wall-dim')).toHaveCount(0);
    await expect(page.getByTestId('wall-asleep')).toHaveCount(0);

    const headers = await authHeaders(1);
    await request.put(`${API}/admin/settings/wall_sleep`, { headers, data: { value: 'false' } });
    await openAt(page, '2026-12-07T23:30:00');
    await expect(page.getByTestId('wall-asleep')).toHaveCount(0);
  });

  test('weekends have their own wake time', async ({ page }) => {
    // 07:00 is past the weekday wake time but before the weekend one.
    await openAt(page, '2026-12-12T07:00:00');
    await expect(page.getByTestId('wall-asleep')).toBeVisible();
    await openAt(page, '2026-12-07T07:00:00');
    await expect(page.getByTestId('wall-asleep')).toHaveCount(0);
  });

  test('a parent sets the schedule in Settings', async ({ page }) => {
    await loginAsAdmin(page);
    await openAdminTab(page, 'Settings');
    const section = page.getByRole('region', { name: 'Wall sleep' });
    await expect(section.getByRole('checkbox', { name: 'Turn on overnight sleep' })).toBeChecked();
    const weekend = section.getByRole('group', { name: 'Friday and Saturday nights' });
    await weekend.getByLabel('Wakes at').fill('08:15');
    await expect(section.getByText('Saved')).toBeVisible();

    const wall = await page.request.get(`${API}/wallpapers`);
    expect((await wall.json()).sleep.weekend_wake).toBe('08:15');
  });
});
