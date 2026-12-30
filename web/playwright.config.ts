import { defineConfig, devices } from '@playwright/test';

// Needs a database in DATABASE_URL and the program in ../bin, see `make e2e`.
export default defineConfig({
  testDir: 'e2e',
  forbidOnly: !!process.env.CI,
  retries: 0,
  use: {
    baseURL: 'http://localhost:8090',
    trace: 'retain-on-failure',
    launchOptions: { executablePath: process.env.CHROMIUM_PATH || undefined },
  },
  projects: [{ name: 'chromium', use: devices['Desktop Chrome'] }],
  webServer: {
    command: '../bin/open-lms migrate && exec ../bin/open-lms serve',
    url: 'http://localhost:8090/readyz',
    env: {
      LISTEN_ADDR: ':8090',
      BASE_URL: 'http://localhost:8090',
      SCORM_URL: 'http://127.0.0.1:8090',
      STORAGE_DIR: '../data/e2e',
      // Nothing runs at the addresses of the converters. The server only has to know that there are some.
      OFFICE_URL: 'http://localhost:1',
      VIDEO_URL: 'http://localhost:1',
      // The test puts its own page at this address.
      OPEN_VOD_URL: 'https://player.example.com',
      OPEN_VOD_KEY_ID: 'k_test',
      OPEN_VOD_SECRET: 'only-for-the-browser-tests-0123456789',
    },
  },
});
