import { expect, signInAsNewAdmin, silence, test } from './helpers.ts';

const png = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==',
  'base64',
);

test('a course is written, assigned and completed', async ({ page }) => {
  const id = Date.now();
  await signInAsNewAdmin(page, `Người học ${id}`);

  await page.getByRole('link', { name: 'Courses', exact: true }).click();
  await page.getByRole('button', { name: 'New course' }).click();
  await page.getByLabel('Course title').fill(`An toàn ${id}`);
  await page.getByRole('button', { name: 'Create' }).click();
  await page.getByRole('button', { name: 'Add chapter' }).click();

  // A text lesson with formatting and an image.
  await page.getByRole('button', { name: 'Add lesson' }).click();
  await page.getByLabel('Lesson title').fill('Quy định chung');
  await page.getByRole('button', { name: 'Create' }).click();
  const editor = page.getByRole('textbox', { name: 'Text' });
  await editor.click();
  await page.getByRole('button', { name: 'Bold' }).click();
  await page.keyboard.type('Đội mũ bảo hộ');
  const chooser = page.waitForEvent('filechooser');
  await page.getByRole('button', { name: 'Image' }).click();
  await (await chooser).setFiles({ name: 'mu.png', mimeType: 'image/png', buffer: png });
  await expect(editor.locator('img')).toBeVisible();
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('status')).toHaveText('Saved');
  await page.getByRole('link', { name: 'Back to the course' }).click();

  // A recording that must be played.
  await page.getByRole('button', { name: 'Add lesson' }).click();
  await page.getByLabel('Lesson title').fill('Nghe hướng dẫn');
  await page.getByLabel('File: video, audio, PDF').check();
  await page.getByRole('button', { name: 'Create' }).click();
  await page.getByLabel('Choose a file').setInputFiles({ name: 'a.wav', mimeType: 'audio/wav', buffer: silence() });
  await page.getByLabel('Learners must play it to the end').check();
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('status')).toHaveText('Saved');
  await page.getByRole('link', { name: 'Back to the course' }).click();

  await page.getByRole('button', { name: 'Move up: Nghe hướng dẫn' }).click();
  await page.getByRole('button', { name: 'Move down: Nghe hướng dẫn' }).click();
  await page.getByRole('link', { name: 'Details' }).click();
  await page.getByLabel('Lessons must be taken in order').check();
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('status')).toHaveText('Saved');
  await page.getByRole('button', { name: 'Publish' }).click();
  await expect(page.getByText('Published', { exact: true })).toBeVisible();

  // The name is found without typing the diacritics.
  await page.getByRole('link', { name: 'Learners' }).click();
  await page.getByRole('button', { name: 'Assign' }).click();
  const form = page.getByRole('dialog');
  await form.getByLabel('People or groups').fill(`nguoi hoc ${id}`);
  await form.getByRole('button', { name: `Người học ${id}` }).click();
  await form.getByLabel('Due date').fill('2099-12-31');
  await form.getByRole('button', { name: 'Assign', exact: true }).click();
  await expect(page.getByText('0 of 2 lessons')).toBeVisible();

  await page.getByRole('link', { name: 'My learning' }).click();
  await page.getByRole('link', { name: 'Start' }).click();
  await expect(page.getByRole('heading', { name: 'Quy định chung' })).toBeVisible();
  await expect(page.locator('strong')).toHaveText('Đội mũ bảo hộ');
  await expect(page.getByRole('link', { name: 'Nghe hướng dẫn' })).toHaveCount(0);
  await page.getByRole('button', { name: 'Complete and continue' }).click();

  await expect(page.getByRole('heading', { name: 'Nghe hướng dẫn' })).toBeVisible();
  const complete = page.getByRole('button', { name: 'Complete lesson' });
  await expect(complete).toBeDisabled();
  await page.locator('audio').evaluate((audio: HTMLAudioElement) => {
    audio.muted = true;
    return audio.play();
  });
  await complete.click();
  await expect(page.getByRole('status')).toHaveText('You have completed this course.');
});

test('a group is created and filled', async ({ page }) => {
  const id = Date.now();
  await signInAsNewAdmin(page, `Kho ${id}`);
  await page.getByRole('link', { name: 'Groups' }).click();
  await page.getByRole('button', { name: 'New group' }).click();
  await page.getByLabel('Group name').fill(`Kho ${id}`);
  await page.getByRole('button', { name: 'Create' }).click();
  await page.getByRole('button', { name: 'Add people' }).click();
  await page.getByLabel('Members').fill(`kho ${id}`);
  await page.getByRole('dialog').getByRole('button', { name: `Kho ${id}` }).click();
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByRole('dialog')).toBeHidden();
  await expect(page.getByRole('listitem')).toContainText(`Kho ${id}`);
});
