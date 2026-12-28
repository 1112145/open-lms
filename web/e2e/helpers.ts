import { execFileSync } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import { type APIRequestContext, type Page, test as base, expect } from '@playwright/test';

export { expect };
export const password = 'correct horse battery';

/** Fails a test when the page reports an error, except for the refusals that tests cause. The player reports them too. */
export const test = base.extend({
  page: async ({ page }, use) => {
    const problems: string[] = [];
    page.on('console', (m) => m.type() === 'error' && !/status of 4\d\d|^\[spf\]/.test(m.text()) && problems.push(m.text()));
    page.on('pageerror', (e) => problems.push(e.message));
    await use(page);
    expect(problems).toEqual([]);
  },
});

/** Creates an administrator and returns the link for choosing a password. */
export function createAdmin(email: string, name: string): string {
  const out = execFileSync('../bin/open-lms', ['create-admin', '-email', email, '-name', name], {
    env: { ...process.env, BASE_URL: 'http://localhost:8090' },
    encoding: 'utf8',
  });
  return out.trim().split('\n').at(-1)!;
}

export async function signInAsNewAdmin(page: Page, name: string) {
  const email = `admin-${randomUUID()}@example.com`;
  await page.goto(createAdmin(email, name));
  await page.getByLabel('Password').fill(password);
  await page.getByRole('button', { name: 'Save password' }).click();
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Password').fill(password);
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page.getByRole('heading', { name: 'My learning' })).toBeVisible();
}

export type Api = Awaited<ReturnType<typeof newAdminApi>>;

/** Publishes a course with one page. */
export async function newCourse(api: Api, title: string) {
  const { id } = await api('POST', '/courses', { title });
  const path = `/courses/${id}`;
  const { chapters } = await api<{ chapters: { id: number }[] }>('PUT', `${path}/outline`, {
    chapters: [{ id: null, title: 'Chương 1', lessons: [] }],
  });
  await api('POST', `${path}/lessons`, { chapter_id: chapters[0]!.id, title: 'Bài 1', kind: 'page' });
  await api('POST', `${path}/publish`);
  return { id, path };
}

/** Signs in without a browser, to prepare what a test is not about. */
export async function newAdminApi(request: APIRequestContext) {
  const email = `admin-${randomUUID()}@example.com`;
  async function call<T = { id: number }>(method: string, path: string, data?: unknown): Promise<T> {
    const res = await request.fetch(`/api${path}`, { method, data });
    expect(res.ok(), `${method} ${path} answered ${res.status()}`).toBe(true);
    return (res.status() === 204 ? undefined : await res.json()) as T;
  }
  await call('POST', '/auth/set-password', { token: createAdmin(email, 'Admin').split('#')[1], password });
  await call('POST', '/auth/login', { email, password });
  return call;
}

/** Fails when any part of the page is wider than the screen. */
export async function expectToFit(page: Page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
}

/** A document with one empty page, filled up to the given size. */
export function pdf(size = 0): Buffer {
  const text =
    '%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj\n' +
    '3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 200 200]>>endobj\n';
  const end = 'trailer<</Root 1 0 R>>\n%%EOF\n';
  let filler = '';
  for (let i = 0; text.length + filler.length + end.length < size; i++) filler += `% line ${i}\n`;
  return Buffer.from(text + filler + end);
}

/** One second of silence, which every browser can play. */
export function silence(): Buffer {
  const rate = 8000;
  const wav = Buffer.alloc(44 + rate, 128);
  wav.write('RIFF', 0);
  wav.writeUInt32LE(36 + rate, 4);
  wav.write('WAVEfmt ', 8);
  wav.writeUInt32LE(16, 16);
  wav.writeUInt16LE(1, 20);
  wav.writeUInt16LE(1, 22);
  wav.writeUInt32LE(rate, 24);
  wav.writeUInt32LE(rate, 28);
  wav.writeUInt16LE(1, 32);
  wav.writeUInt16LE(8, 34);
  wav.write('data', 36);
  wav.writeUInt32LE(rate, 40);
  return wav;
}
