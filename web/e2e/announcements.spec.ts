import { expect, newAdminApi, newCourse, test } from './helpers.ts';

test('an announcement for a group is published, read and closed', async ({ page }) => {
  const id = Date.now();
  const api = await newAdminApi(page.request);
  const me = await api('GET', '/me');
  const group = await api('POST', '/groups', { name: `Warehouse ${id}` });
  await api('POST', `/groups/${group.id}/members`, { user_ids: [me.id] });

  await page.goto('/');
  await page.getByRole('link', { name: 'Announcements' }).click();
  await page.getByRole('link', { name: 'New announcement' }).click();
  await page.getByLabel('Title').fill(`Fire drill ${id}`);
  await page.getByLabel('Content').fill('Thursday at 9.\nSee https://example.com/drill.');
  await page.getByLabel('Certain groups').check();
  await page.getByLabel('Group', { exact: true }).fill(`Warehouse ${id}`);
  await page.getByRole('button', { name: `Warehouse ${id}` }).click();
  await page.getByRole('button', { name: 'Publish' }).click();
  await expect(page.getByRole('main')).toContainText(`For Warehouse ${id}`);

  await page.getByRole('link', { name: 'My courses' }).click();
  const card = page.getByRole('article').filter({ hasText: `Fire drill ${id}` });
  await expect(card.getByRole('link', { name: 'https://example.com/drill' })).toHaveAttribute('href', 'https://example.com/drill');
  await card.getByRole('button', { name: 'Close' }).click();
  await expect(card).toBeHidden();
  await page.reload();
  await expect(page.getByRole('heading', { name: 'My learning' })).toBeVisible();
  await expect(card).toBeHidden();
  await page.getByRole('link', { name: 'Announcements' }).click();
  await expect(page.getByRole('heading', { name: `Fire drill ${id}` })).toBeVisible();
});

test('the calendar shows due dates', async ({ page }) => {
  const title = `Fire safety ${Date.now()}`;
  const api = await newAdminApi(page.request);
  const me = await api('GET', '/me');
  const course = await newCourse(api, title);
  const now = new Date();
  const due = new Date(now.getFullYear(), now.getMonth() + 1, 15, 12);
  await api('POST', `${course.path}/learners`, { user_ids: [me.id], group_ids: [], due_at: due.toISOString() });

  await page.goto('/');
  await page.getByRole('link', { name: 'Calendar' }).click();
  await page.getByRole('button', { name: 'Next month' }).click();
  await expect(page.getByRole('cell', { name: title })).toContainText('15');
  await page.getByRole('link', { name: title }).click();
  await expect(page).toHaveURL(new RegExp(`/learn/${course.id}/`));
});
