import { execFileSync } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import { type Page, test as base, expect } from '@playwright/test';

export { expect };
export const password = 'correct horse battery';

/** Fails a test when the page reports an error, except for the refusals that tests cause. */
export const test = base.extend({
  page: async ({ page }, use) => {
    const problems: string[] = [];
    page.on('console', (m) => m.type() === 'error' && !/status of 4\d\d/.test(m.text()) && problems.push(m.text()));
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
  await expect(page.getByRole('heading', { name: 'My courses' })).toBeVisible();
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
