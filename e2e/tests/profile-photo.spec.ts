import { test, expect } from '@playwright/test';
import { loginAsAdmin } from './helpers/setup';

test('a parent crops, sets and removes a profile photo', async ({ page }) => {
  await loginAsAdmin(page);
  await page.goto('/admin');
  await page.getByRole('button', { name: /people/i }).first().click();
  await page.getByRole('button', { name: 'Add person' }).click();
  await page.getByLabel('Name').fill('Photo Kid');
  await page.getByRole('button', { name: /create/i }).click();

  const row = page.locator('[class*="item"]').filter({ hasText: 'Photo Kid' }).first();
  await row.getByRole('button', { name: /edit/i }).click();

  // A wide picture, made in the page so the test carries no binary file.
  const png = await page.evaluate(() => {
    const c = document.createElement('canvas');
    c.width = 800;
    c.height = 400;
    const ctx = c.getContext('2d')!;
    ctx.fillStyle = '#c33';
    ctx.fillRect(0, 0, 400, 400);
    ctx.fillStyle = '#33c';
    ctx.fillRect(400, 0, 400, 400);
    return c.toDataURL('image/png').split(',')[1];
  });
  await page.getByTestId('photo-input').setInputFiles({ name: 'me.png', mimeType: 'image/png', buffer: Buffer.from(png, 'base64') });

  const dialog = page.getByRole('dialog');
  const area = dialog.getByRole('group', { name: /photo position/i });
  await expect(dialog.getByRole('button', { name: 'Use photo' })).toBeEnabled();
  const box = (await area.boundingBox())!;
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
  await page.mouse.down();
  await page.mouse.move(box.x + box.width, box.y + box.height / 2, { steps: 5 });
  await page.mouse.up();
  await dialog.screenshot({ path: 'test-results/photo-crop.png' });
  await dialog.getByRole('button', { name: 'Use photo' }).click();
  await expect(dialog).toBeHidden();

  const photo = row.locator('img[src^="/uploads/avatars/"]');
  await expect(photo).toBeVisible();
  // Dragged right, so the saved square is the picture's left (red) half.
  const pixel = await photo.evaluate(async (el: HTMLImageElement) => {
    await el.decode();
    const c = document.createElement('canvas');
    c.width = el.naturalWidth;
    c.height = el.naturalHeight;
    const ctx = c.getContext('2d')!;
    ctx.drawImage(el, 0, 0);
    return Array.from(ctx.getImageData(c.width - 10, c.height / 2, 1, 1).data);
  });
  expect(pixel[0]).toBeGreaterThan(150);
  expect(pixel[2]).toBeLessThan(100);

  // Saving the rest of the form leaves the photo alone.
  await page.getByRole('button', { name: /update/i }).click();
  await expect(photo).toBeVisible();

  await row.getByRole('button', { name: /edit/i }).click();
  page.once('dialog', (d) => d.accept());
  await page.getByRole('button', { name: 'Remove photo' }).click();
  await expect(row.locator('img[src^="/uploads/avatars/"]')).toHaveCount(0);
});
