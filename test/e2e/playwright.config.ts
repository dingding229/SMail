import { defineConfig, devices } from '@playwright/test';

const ignoreVisual = process.env.SMAIL_E2E_VISUAL ? [] : ['**/t46-visual.spec.ts'];

export default defineConfig({
  testDir: './specs',
  testIgnore: ['**/._*', ...ignoreVisual],
  timeout: 90_000,
  expect: { timeout: 15_000 },
  fullyParallel: false,
  workers: 1,
  reporter: [['list']],
  outputDir: `/results/${process.env.SMAIL_E2E_RUN_ID || 'manual'}/${process.env.SMAIL_PROJECT_NAME || 'all'}`, 
  use: { browserName: 'chromium', trace: 'retain-on-failure', screenshot: 'only-on-failure' },
  projects: [
    { name: 'desktop', testIgnore: ['**/._*', '**/webkit-smoke.spec.ts', ...ignoreVisual], use: { viewport: { width: 1440, height: 900 } } },
    { name: 'tablet', testIgnore: ['**/._*', '**/webkit-smoke.spec.ts', '**/t46-ui.spec.ts', ...ignoreVisual], use: { viewport: { width: 1024, height: 768 }, hasTouch: true } },
    { name: 'mobile', testIgnore: ['**/._*', '**/webkit-smoke.spec.ts', ...ignoreVisual], use: { viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true } },
    { name: 'webkit-mobile', testIgnore: ['**/._*'], testMatch: '**/webkit-smoke.spec.ts', use: { ...devices['iPhone 13'], browserName: 'webkit' } },
  ],
});
