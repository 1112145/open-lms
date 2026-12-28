import { defineConfig } from '@playwright/test';

// Separate from CI. These tests require local HTTPS proxies, ADL CATAPULT and PyLTI1p3.
export default defineConfig({
  testDir: 'interop',
  workers: 1,
  timeout: 120000,
  expect: { timeout: 15000 },
  use: {
    baseURL: 'https://localhost:10090',
    ignoreHTTPSErrors: true, // Local loopback certificates only
    launchOptions: { executablePath: process.env.CHROMIUM_PATH || undefined },
  },
});
