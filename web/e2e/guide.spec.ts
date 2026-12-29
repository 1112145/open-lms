import { randomUUID } from 'node:crypto';
import { expect, expectToFit, newAdminApi, password, signInAsNewAdmin, test } from './helpers.ts';

test('a visitor can find password help and share a topic across languages', async ({ page }) => {
  await page.goto('/login');
  await page.getByRole('link', { name: 'User guide' }).click();
  await expect(page.getByRole('article')).toHaveAccessibleName('Sign in for the first time');
  await page.getByRole('searchbox').fill('quen mat khau');
  await page.getByRole('link', { name: /Reset a forgotten password/ }).click();
  await expect(page).toHaveURL(/\/guide\?topic=password$/);
  await page.getByRole('button', { name: 'Tiếng Việt' }).click();
  await expect(page.getByRole('article')).toHaveAccessibleName('Đặt lại mật khẩu');
  await expect(page.locator('html')).toHaveAttribute('lang', 'vi');
  await page.reload();
  await expect(page).toHaveTitle(/Đặt lại mật khẩu · Hướng dẫn sử dụng/);
  await page.getByRole('link', { name: 'Quên mật khẩu?' }).click();
  await expect(page).toHaveURL(/\/forgot-password$/);
});

test('account menu links to the guide and the profile language follows the reader', async ({ page }) => {
  await signInAsNewAdmin(page, 'Guide Admin');
  await page.getByRole('button', { name: 'Account: Guide Admin' }).click();
  await page.getByRole('link', { name: 'User guide' }).click();
  await expect(page.getByRole('article')).toHaveAccessibleName('Start or resume a course');
  await page.getByRole('navigation').getByRole('link', { name: 'Invite new users' }).click();
  const saved = page.waitForResponse(r => r.url().endsWith('/api/me/locale') && r.status() === 204);
  await page.getByRole('button', { name: 'Tiếng Việt' }).click();
  await saved;
  await page.reload();
  await expect(page.getByRole('article')).toHaveAccessibleName('Mời người dùng mới');
  await page.getByRole('article').getByRole('link', { name: 'Người dùng', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Người dùng' })).toBeVisible();
});

test('a learner can read shared instructions without links to restricted pages', async ({ page, request }) => {
  const api = await newAdminApi(request);
  const email = `guide-${randomUUID()}@example.com`;
  const learner = await api('POST', '/users', { email, name: 'Reader', role: 'learner', locale: 'vi' });
  const { link } = await api<{ link: string }>('POST', `/users/${learner.id}/password-link`);
  expect((await page.request.post('/api/auth/set-password', { data: { token: link.split('#')[1], password } })).ok()).toBeTruthy();
  expect((await page.request.post('/api/auth/login', { data: { email, password } })).ok()).toBeTruthy();
  await page.goto('/guide?topic=invite');
  await expect(page.getByRole('article')).toHaveAccessibleName('Mời người dùng mới');
  await expect(page.locator('a[href="/users"]')).toHaveCount(0);
  await page.getByRole('searchbox').fill('doc bai ngoai tuyen');
  await page.getByRole('link', { name: /Đọc bài ngoại tuyến/ }).click();
  await page.getByRole('article').getByRole('link', { name: 'Đọc ngoại tuyến', exact: true }).click();
  await expect(page.getByRole('button', { name: 'Tạo mã kết nối' })).toBeVisible();
});

test.describe('guide on a phone', () => {
  test.use({ viewport: { width: 360, height: 780 }, isMobile: true, hasTouch: true, locale: 'vi-VN' });

  test('the topics menu, empty results and back navigation work on a narrow screen', async ({ page }) => {
    await page.goto('/guide?topic=old-link');
    await expect(page.getByText(/Không tìm thấy chủ đề này/)).toBeVisible();
    await page.getByRole('button', { name: 'Tất cả chủ đề' }).tap();
    await page.getByRole('navigation').getByRole('link', { name: 'Làm bài kiểm tra' }).tap();
    await expect(page.getByRole('navigation')).toBeHidden();
    await expectToFit(page);
    await page.getByRole('link', { name: /Chủ đề tiếp theo/ }).tap();
    await expect(page.getByRole('article')).toHaveAccessibleName('Nộp bài tập');
    await page.goBack();
    await expect(page.getByRole('article')).toHaveAccessibleName('Làm bài kiểm tra');
    await page.getByRole('searchbox').fill('unknown-123');
    await expect(page.getByText('Không tìm thấy kết quả')).toBeVisible();
    await page.getByRole('button', { name: 'Xóa tìm kiếm' }).tap();
    await expect(page.getByRole('searchbox')).toBeFocused();
    await expect(page.getByRole('article')).toHaveAccessibleName('Làm bài kiểm tra');
    await expectToFit(page);
  });
});
