import { expect, newAdminApi, pdf, test } from './helpers.ts';

test('an assignment is written, handed in twice and graded', async ({ page }) => {
  const api = await newAdminApi(page.request);
  const me = await api('GET', '/me');
  const course = await api('POST', '/courses', { title: `Store layout ${Date.now()}` });
  const path = `/courses/${course.id}`;
  await api('PUT', `${path}/outline`, { chapters: [{ id: null, title: 'Chapter 1', lessons: [] }] });

  await page.goto(path);
  await page.getByRole('button', { name: 'Add lesson' }).click();
  await page.getByLabel('Lesson title').fill('Arrange a shelf');
  await page.getByLabel('Assignment that you grade').check();
  await page.getByRole('button', { name: 'Create' }).click();
  await page.getByRole('textbox', { name: 'Instructions' }).fill('Send photos of your shelf.');
  await page.getByLabel('Score needed to pass').fill('60');
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByText('Saved')).toBeVisible();
  await page.getByRole('link', { name: 'Back to the course' }).click();
  await page.getByRole('button', { name: 'Publish' }).click();
  await expect(page.getByText('Published', { exact: true })).toBeVisible();
  await api('POST', `${path}/learners`, { user_ids: [me.id], group_ids: [], due_at: null });

  await page.goto(`/learn/${course.id}`);
  await expect(page.getByRole('main')).toContainText('Needed to pass: 60%');
  await page.getByLabel('Your answer').fill('This is my shelf.');
  await page.getByLabel('Add files').setInputFiles([
    { name: 'shelf.png', mimeType: 'image/png', buffer: Buffer.from('not really a picture') },
    { name: 'plan.pdf', mimeType: 'application/pdf', buffer: pdf() },
  ]);
  await page.getByRole('button', { name: 'Remove: shelf.png' }).click();
  await page.getByRole('button', { name: 'Hand in' }).click();
  await expect(page.getByRole('status')).toContainText('You can change your work until it is graded.');
  await page.goto('/');
  await expect(page.getByRole('listitem').filter({ hasText: 'Store layout' })).toContainText('Waiting for a grade');

  await page.goto('/courses');
  await page.getByRole('link', { name: 'To grade: 1' }).click();
  await page.getByRole('main').getByRole('link', { name: 'Admin' }).click();
  await expect(page.getByRole('main')).toContainText('This is my shelf.');
  await expect(page.getByRole('link', { name: 'plan.pdf' })).toBeVisible();
  await page.getByLabel('Score (%)').fill('59');
  await expect(page.getByRole('main')).toContainText('At least 60% is needed to pass.');
  await page.getByLabel('Feedback').fill('Please add a photo.');
  await page.getByRole('button', { name: 'Save grade' }).click();
  await expect(page.getByText('Nothing is waiting for a grade.')).toBeVisible();

  await page.goto(`/learn/${course.id}`);
  await expect(page.getByRole('status')).toContainText('Please add a photo.');
  await expect(page.getByLabel('Your answer')).toHaveValue('This is my shelf.');
  await page.getByLabel('Your answer').fill('This is my shelf, now with a photo.');
  await page.getByRole('button', { name: 'Hand in again' }).click();
  await expect(page.getByText('You can change your work')).toBeVisible();

  await page.goto(`${path}?tab=submissions`);
  await page.getByRole('main').getByRole('link', { name: 'Admin' }).click();
  await expect(page.getByText('Other work from this learner (1)')).toBeVisible();
  await page.getByLabel('Score (%)').fill('90');
  await page.getByRole('button', { name: 'Save grade' }).click();
  await expect(page.getByText('Nothing is waiting for a grade.')).toBeVisible();
  await page.getByRole('link', { name: 'Graded' }).click();
  await expect(page.getByText('Passed with 90%')).toBeVisible();

  await page.goto(`/learn/${course.id}`);
  await expect(page.getByText('You have completed this course.')).toBeVisible();
  await expect(page.getByRole('status').filter({ hasText: 'Passed with 90%' })).toBeVisible();
});
