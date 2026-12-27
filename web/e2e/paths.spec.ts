import { expect, newAdminApi, newCourse, test } from './helpers.ts';

test('a learning path is assigned and its courses open one after the other', async ({ page }) => {
  const id = Date.now();
  const api = await newAdminApi(page.request);
  const me = await api<{ id: number; email: string }>('GET', '/me');
  const [aid, fire] = [`First aid ${id}`, `Fire safety ${id}`];
  const { path } = await newCourse(api, aid);
  await newCourse(api, fire);

  await page.goto('/courses');
  await page.getByRole('link', { name: 'Learning paths' }).click();
  await page.getByRole('button', { name: 'New learning path' }).click();
  await page.getByLabel('Name of the learning path').fill(`New staff ${id}`);
  await page.getByRole('button', { name: 'Create' }).click();
  for (const title of [aid, fire]) {
    await page.getByLabel('Add a course').fill(title);
    await page.getByRole('button', { name: title }).click();
  }
  await page.getByRole('button', { name: `Move up: ${fire}` }).click();
  await page.getByLabel('Days to complete').fill('30');
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByText('Saved')).toBeVisible();

  await page.getByRole('link', { name: 'Learners' }).click();
  await page.getByRole('button', { name: 'Assign' }).click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toContainText('people have 30 days');
  await dialog.getByLabel('People or groups').fill(me.email);
  await dialog.getByRole('button', { name: me.email }).click();
  await dialog.getByRole('button', { name: 'Assign' }).click();
  await expect(page.getByRole('main')).toContainText('0 of 2 courses');

  await page.goto('/');
  const card = page.getByRole('region', { name: `New staff ${id}` });
  await expect(card).toContainText(`Opens after: ${fire}`);
  await page.goto(`/learn${path.slice('/courses'.length)}`);
  await expect(page.getByRole('main')).toContainText('Complete these courses first:');
  await page.getByRole('link', { name: fire }).click();
  await page.getByRole('button', { name: 'Complete lesson' }).click();
  await page.getByRole('link', { name: 'My courses' }).last().click();
  await expect(card).toContainText('1 of 2 courses');
  await card.getByRole('link', { name: `Start: ${aid}` }).click();
  await page.getByRole('button', { name: 'Complete lesson' }).click();
  await page.getByRole('link', { name: 'My courses' }).last().click();
  await expect(page.getByRole('heading', { name: 'Completed learning paths' })).toBeVisible();
  await expect(page.getByText(`New staff ${id}`)).toBeVisible();
});
