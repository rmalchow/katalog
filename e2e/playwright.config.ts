import { randomBytes } from 'node:crypto';
import { defineConfig, devices } from '@playwright/test';

// Run through `development/dev e2e`, which creates the e2e admin token and points the suite at
// Mailpit. Browsers only ever sign in on *.localhost (owner decision 2026-11-28): Chromium resolves
// those to 127.0.0.1, and the api treats them as extra origins (KATALOG_EXTRA_ORIGINS).
export const baseURL = process.env.KATALOG_E2E_BASE_URL ?? 'https://www.katalog.localhost';
if (!new URL(baseURL).hostname.endsWith('.localhost')) {
  throw new Error(`KATALOG_E2E_BASE_URL must be a *.localhost URL, got ${baseURL}`);
}

// One id per run: the config is evaluated first in the runner, whose environment the workers
// inherit, so they all see the runner's id. lib/katalog.ts records each user it makes under it, and
// global-teardown.ts deletes exactly those (`development/dev e2e-clean --emails`).
process.env.KATALOG_E2E_RUN ??= `${Date.now()}-${randomBytes(3).toString('hex')}`;

export default defineConfig({
  testDir: './tests',
  // global-setup.ts switches kata checks off for the run; global-teardown.ts restores the previous AI settings.
  globalSetup: './global-setup.ts',
  globalTeardown: './global-teardown.ts',
  timeout: 60_000,
  expect: { timeout: 10_000 },
  fullyParallel: true,
  workers: 4,
  retries: 0,
  reporter: [['list'], ['html', { open: 'never' }]],
  use: {
    baseURL,
    // Traefik serves its default (self-signed) certificate on *.localhost.
    ignoreHTTPSErrors: true,
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
});
