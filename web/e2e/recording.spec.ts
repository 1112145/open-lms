import { expect, newAdminApi, test } from './helpers.ts';

test('a screen recording can be reviewed and attached to a lesson', async ({ page }) => {
  const api = await newAdminApi(page.request);
  const { id } = await api('POST', '/courses', { title: 'Recording' });
  const path = '/courses/' + id;
  const { chapters } = await api<{ chapters: { id: number }[] }>('PUT', path + '/outline', {
    chapters: [{ id: null, title: 'Record', lessons: [] }],
  });
  const lesson = await api('POST', path + '/lessons', { chapter_id: chapters[0]!.id, title: 'Screen demo', kind: 'file' });
  // Only the OS chooser is replaced. Chromium records and plays a real video.
  await page.addInitScript(() => {
    navigator.mediaDevices.getDisplayMedia = async () => {
      const canvas = document.createElement('canvas');
      const ctx = canvas.getContext('2d')!;
      const stream = canvas.captureStream(10);
      const draw = () => {
        ctx.fillText(String(Date.now()), 10, 30);
        if (stream.active) requestAnimationFrame(draw);
      };
      draw();
      return stream;
    };
  });
  await page.goto(path + '/lessons/' + lesson.id);
  await page.getByRole('button', { name: 'Record screen' }).click();
  await page.getByRole('button', { name: /Stop recording.*0:01/ }).click();
  await expect(page.locator('video')).toBeVisible();
  await page.getByRole('button', { name: 'Use recording' }).click();
  await expect(page.getByLabel('Learners must play it to the end')).toBeVisible();
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByText('Saved')).toBeVisible();
  await page.reload();
  await expect(page.locator('video')).toHaveAttribute('src', /api\/files/);
});
