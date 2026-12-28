import { expect, expectToFit, newAdminApi, newCourse, test } from './helpers.ts';

test('the overview shows completions, overdue courses and activity on a phone', async ({ page }) => {
  const api = await newAdminApi(page.request);
  const me = await api('GET', '/me');
  const { path } = await newCourse(api, 'Analytics');
  await api('POST', path + '/learners', { user_ids: [me.id], group_ids: [], due_at: null });
  await page.setViewportSize({ width: 375, height: 720 });
  await page.goto('/reports?tab=analytics');
  await expect(page.getByRole('heading', { name: 'Activity over the last 14 days' })).toBeVisible();
  await expect(page.locator('section ol li')).toHaveCount(14);
  await page.getByRole('combobox', { name: 'Activity' }).selectOption('completions');
  await expectToFit(page);
});
