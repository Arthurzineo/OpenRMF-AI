import { defineConfig, devices } from '@playwright/test';

export default defineConfig({
  testDir: './e2e',
  fullyParallel: false,
  // Pointer-driven Kanban scenarios are timing-sensitive under parallel browser load.
  // Keep the release gate deterministic until the drag interaction is made robust.
  workers: 1,
  reporter: [['list'], ['html', { open: 'never' }]],
  timeout: 60_000,
  expect: {
    timeout: 10_000,
  },
  use: {
    baseURL: process.env.E2E_BASE_URL ?? 'http://localhost:5173',
    trace: 'on-first-retry',
  },
  projects:
    process.env.QA_BROWSER === 'firefox'
      ? [{ name: 'firefox', use: devices['Desktop Firefox'] }]
      : process.env.QA_BROWSER === 'webkit'
        ? [{ name: 'webkit', use: devices['Desktop Safari'] }]
        : [
            {
              name: 'chromium',
              use: { ...devices['Desktop Chrome'] },
            },
          ],
  webServer: process.env.E2E_BASE_URL
    ? undefined
    : {
        command: 'npm run dev',
        url: 'http://localhost:5173',
        // CI must not reuse a Vite process configured for a different API origin.
        reuseExistingServer: !process.env.CI,
        timeout: 120_000,
      },
});
