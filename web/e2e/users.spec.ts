import { execFileSync } from 'node:child_process';
import { expect, test } from '@playwright/test';

test('an administrator signs in and manages users', async ({ page }) => {
  const problems: string[] = [];
  page.on('console', (m) => m.type() === 'error' && !m.text().includes('401') && problems.push(m.text()));
  page.on('pageerror', (e) => problems.push(e.message));

  const id = Date.now();
  const email = `admin${id}@example.com`;
  const out = execFileSync('../bin/open-lms', ['create-admin', '-email', email, '-name', 'Test Admin'], {
    env: { ...process.env, BASE_URL: 'http://localhost:8090' },
    encoding: 'utf8',
  });

  await page.goto(out.trim().split('\n').at(-1)!);
  await page.getByLabel('Password').fill('correct horse battery');
  await page.getByRole('button', { name: 'Save password' }).click();
  await expect(page.getByRole('status')).toContainText('saved');

  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Password').fill('wrong password');
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page.getByRole('alert')).toContainText('not correct');
  await page.getByLabel('Password').fill('correct horse battery');
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page.getByRole('heading', { name: 'My courses' })).toBeVisible();

  await page.getByRole('link', { name: 'Users' }).click();
  await page.getByRole('button', { name: 'Add user' }).click();
  const form = page.getByRole('dialog');
  await form.getByLabel('Name').fill(`Bình ${id}`);
  await form.getByLabel('Email').fill(`binh${id}@example.com`);
  await form.getByRole('button', { name: 'Send invitation' }).click();
  await expect(form).toBeHidden();
  const row = page.getByRole('row').filter({ hasText: `binh${id}@example.com` });
  await expect(row).toContainText('Invited');

  await row.getByRole('button', { name: 'Edit' }).click();
  await form.getByLabel('Role').selectOption('instructor');
  await form.getByLabel('Can sign in').uncheck();
  await form.getByRole('button', { name: 'Save' }).click();
  await expect(row).toContainText('Instructor');
  await expect(row).toContainText('Disabled');

  await page.getByRole('button', { name: 'Tiếng Việt' }).click();
  await expect(page.getByRole('heading', { name: 'Người dùng' })).toBeVisible();
  await page.reload();
  await expect(page.getByRole('heading', { name: 'Người dùng' })).toBeVisible();

  await page.getByRole('button', { name: 'Đăng xuất' }).click();
  await expect(page.getByRole('heading', { name: 'Đăng nhập' })).toBeVisible();
  await page.goto('/users');
  await expect(page).toHaveURL(/\/login$/);
  expect(problems).toEqual([]);
});
