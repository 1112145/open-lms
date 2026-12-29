import { readFileSync } from 'node:fs';
import { devices } from '@playwright/test';
import { expect, expectToFit, newAdminApi, password, pdf, test } from './helpers.ts';

test.use({ ...devices['Pixel 7'], locale: 'vi-VN' });

test('a learner takes a course on a phone', async ({ page, request }) => {
  const id = Date.now();
  const api = await newAdminApi(request);
  const course = await api('POST', '/courses', { title: `An toàn lao động trong kho hàng ${id}` });
  const path = `/courses/${course.id}`;
  const { chapters } = await api<{ chapters: { id: number }[] }>('PUT', `${path}/outline`, {
    chapters: [{ id: null, title: 'Chương 1', lessons: [] }],
  });
  async function add(title: string, kind: string, content: object) {
    const lesson = await api('POST', `${path}/lessons`, { chapter_id: chapters[0]!.id, title, kind });
    await api('PUT', `${path}/lessons/${lesson.id}`, { title, body: '', url: '', file_id: null, must_play: false, ...content });
  }
  async function upload(name: string, content_type: string, data: Buffer): Promise<string> {
    const file = await api<{ id: string; upload: { url: string } }>('POST', '/files', { name, content_type, size: data.length });
    await api('PUT', file.upload.url.replace('/api', ''), data);
    await api('POST', `/files/${file.id}/finish`);
    return file.id;
  }
  await add('Quy định chung', 'page', { body: '<p>Đội mũ bảo hộ</p>' });
  await add('Nội quy', 'file', { file_id: await upload('noi-quy-ra-vao-kho-hang-2026.pdf', 'application/pdf', pdf()) });
  const clip = readFileSync('e2e/clip.mp4');
  await add('Xem hướng dẫn', 'file', { file_id: await upload('huong-dan.mp4', 'video/mp4', clip), must_play: true });
  const question = await api('POST', `${path}/questions`, {
    type: 'single',
    prompt: 'Khi vào kho phải đội gì?',
    options: ['Mũ bảo hộ', 'Không cần gì'],
    correct: [0],
  });
  await add('Kiểm tra', 'quiz', {
    quiz: { question_ids: [question.id], draw: 0, shuffle: true, time_limit: 5, max_attempts: 0, pass_score: 100, show_answers: true },
  });
  await api('POST', `${path}/publish`);
  const email = `an-${id}@example.com`;
  const learner = await api('POST', '/users', { email, name: 'Đỗ An', role: 'learner', locale: 'vi' });
  await api('POST', `${path}/learners`, { user_ids: [learner.id], group_ids: [], due_at: null });
  const { link } = await api<{ link: string }>('POST', `/users/${learner.id}/password-link`);

  // The browser's language is used before anyone signs in.
  await page.goto(link);
  await expect(page.getByRole('heading', { name: 'Chọn mật khẩu' })).toBeVisible();
  await page.getByLabel('Mật khẩu').fill(password);
  await page.getByRole('button', { name: 'Lưu mật khẩu' }).tap();
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Mật khẩu').fill(password);
  await page.getByRole('button', { name: 'Đăng nhập' }).tap();
  await expect(page.getByRole('heading', { name: 'Học tập' })).toBeVisible();
  await expectToFit(page);
  await page.getByRole('link', { name: 'Bắt đầu' }).tap();

  const next = page.getByRole('button', { name: 'Hoàn thành và học tiếp' });
  await expect(page.getByText('Đội mũ bảo hộ')).toBeVisible();
  await expectToFit(page);
  await next.tap();

  await expect(page.getByRole('heading', { name: 'Nội quy' })).toBeVisible();
  await expectToFit(page);
  const opened = page.waitForEvent('popup');
  await page.getByRole('link', { name: 'Mở tệp' }).tap();
  await (await opened).close();
  await next.tap();

  await expect(page.getByRole('heading', { name: 'Xem hướng dẫn' })).toBeVisible();
  await expect(next).toBeDisabled();
  await page.locator('video').evaluate((video: HTMLVideoElement) => {
    video.muted = true;
    return video.play();
  });
  await next.tap();
  await expect(page.getByRole('heading', { name: 'Kiểm tra' })).toBeVisible();

  // Progress is kept, and the learner goes on where they stopped.
  await page.goto('/');
  await expect(page.getByText('Đã xong 3 trên 4 bài.')).toBeVisible();
  await expect(page.getByRole('listitem').filter({ hasText: 'Kiểm tra' })).toContainText('đang học');
  await expectToFit(page);
  // The bar at the bottom leads to the calendar and back.
  await page.getByRole('link', { name: 'Lịch' }).tap();
  await expect(page.getByRole('button', { name: 'Tháng sau' })).toBeVisible();
  await page.getByRole('link', { name: 'Khóa học của tôi' }).tap();
  await page.getByRole('link', { name: 'Học tiếp bài 4' }).tap();
  await page.getByRole('button', { name: 'Bắt đầu làm bài' }).tap();
  await page.getByLabel('Mũ bảo hộ').check();
  await expectToFit(page);
  await page.getByRole('button', { name: 'Nộp bài' }).tap();
  await expect(page.getByText('Đạt, 100%').first()).toBeVisible();
  await expect(page.getByText('Bạn đã hoàn thành khóa học này.')).toBeVisible();
  await expectToFit(page);
});
