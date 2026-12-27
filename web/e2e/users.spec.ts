import { createAdmin, expect, newAdminApi, newCourse, password, signInAsNewAdmin, test } from './helpers.ts';

test('an administrator signs in and manages users', async ({ page }) => {
  const id = Date.now();
  const email = `admin${id}@example.com`;
  await page.goto(createAdmin(email, 'Test Admin'));
  await page.getByLabel('Password').fill(password);
  await page.getByRole('button', { name: 'Save password' }).click();
  await expect(page.getByRole('status')).toContainText('saved');

  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Password').fill('wrong password');
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page.getByRole('alert')).toContainText('not correct');
  await page.getByLabel('Password').fill(password);
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page.getByRole('heading', { name: 'My learning' })).toBeVisible();

  await page.getByRole('link', { name: 'Users' }).click();
  await page.getByRole('button', { name: 'Add user' }).click();
  const form = page.getByRole('dialog');
  await form.getByLabel('Name').fill(`Bình ${id}`);
  await form.getByLabel('Email').fill(`binh${id}@example.com`);
  await form.getByRole('button', { name: 'Send invitation' }).click();
  await expect(form).toBeHidden();
  const row = page.getByRole('row').filter({ hasText: `binh${id}@example.com` });
  await expect(row).toContainText('Invited');

  // The link can be passed on by hand when email does not work.
  await row.getByRole('button', { name: 'Edit' }).click();
  await form.getByRole('button', { name: 'Create a link' }).click();
  await expect(form.getByLabel('Link for choosing a password')).toHaveValue(/^http:\/\/localhost:8090\/set-password#.{20}/);
  await form.getByLabel('Role').selectOption('instructor');
  await form.getByLabel('Can sign in').uncheck();
  await form.getByRole('button', { name: 'Save' }).click();
  await expect(row).toContainText('Instructor');
  await expect(row).toContainText('Disabled');

  await page.getByRole('button', { name: 'Account' }).click();
  await page.getByRole('button', { name: 'Tiếng Việt' }).click();
  await expect(page.getByRole('heading', { name: 'Người dùng' })).toBeVisible();
  await page.reload();
  await expect(page.getByRole('heading', { name: 'Người dùng' })).toBeVisible();

  await page.getByRole('button', { name: 'Tài khoản' }).click();
  await page.getByRole('button', { name: 'Đăng xuất' }).click();
  await expect(page.getByRole('heading', { name: 'Đăng nhập' })).toBeVisible();
  await page.goto('/users');
  await expect(page).toHaveURL(/\/login$/);
});

test('a manager follows the progress of the team', async ({ page, request }) => {
  const id = Date.now();
  const api = await newAdminApi(request);
  const course = await newCourse(api, `An toàn ${id}`);
  const an = await api('POST', '/users', { email: `an-${id}@example.com`, name: `Đỗ An ${id}`, role: 'learner', locale: 'vi' });
  await api('POST', `${course.path}/learners`, { user_ids: [an.id], group_ids: [], due_at: null });

  await signInAsNewAdmin(page, `Trưởng kho ${id}`);
  await page.getByRole('link', { name: 'Users' }).click();
  await page.getByLabel('Search').fill(`an-${id}`);
  await page.getByRole('button', { name: `Edit: Đỗ An ${id}` }).click();
  const form = page.getByRole('dialog');
  await form.getByLabel('Manager').fill(`truong kho ${id}`);
  await form.getByRole('button', { name: `Trưởng kho ${id}` }).click();
  await form.getByRole('button', { name: 'Save' }).click();
  await expect(form).toBeHidden();

  await page.goto('/');
  await page.getByRole('link', { name: 'My team' }).click();
  await page.getByRole('link', { name: `Đỗ An ${id}` }).click();
  await expect(page.getByRole('listitem').filter({ hasText: `An toàn ${id}` })).toContainText('0 of 1 lessons');
});
