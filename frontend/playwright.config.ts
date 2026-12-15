import { defineConfig } from '@playwright/test';
import { defineBddConfig } from 'playwright-bdd';

const testDir = defineBddConfig({
  features: 'e2e/features/**/*.feature',
  steps: 'e2e/steps/**/*.steps.ts',
});

export default defineConfig({
  testDir,
  testMatch: '**/*.spec.js',
  globalSetup: './e2e/global-setup.ts',
  use: {
    baseURL: 'http://localhost:3000',
    // 界面语言由 navigator.language 决定，用例断言中文文案，必须固定为中文
    locale: 'zh-CN',
    screenshot: 'only-on-failure',
    trace: 'on-first-retry',
  },
  webServer: {
    command: 'pnpm run dev',
    url: 'http://localhost:3000',
    reuseExistingServer: !process.env.CI,
    timeout: 30000,
    env: {
      VITE_ENABLE_LOGIN: 'false',
      VITE_API_URL: 'http://127.0.0.1:8080',
      VITE_API_TARGET: 'http://127.0.0.1:8080',
    },
  },
  retries: process.env.CI ? 1 : 0,
  timeout: 30000,
  reporter: [['html', { open: 'never' }], ['list'], ['json', { outputFile: 'e2e-results.json' }]],
});
