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
    // Nothing runs at the address of the converter. The server only has to know that there is one.
    env: { LISTEN_ADDR: ':8090', BASE_URL: 'http://localhost:8090', STORAGE_DIR: '../data/e2e', OFFICE_URL: 'http://localhost:1' },
  },
});
