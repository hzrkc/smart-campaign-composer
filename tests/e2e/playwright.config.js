const { defineConfig } = require('@playwright/test')

module.exports = defineConfig({
  testMatch: 'campaign.spec.js',
  outputDir: './results',
  reporter: 'list',
  workers: 1,
  retries: 0,
  timeout: 60000,
  expect: { timeout: 10000 },
  use: {
    baseURL: 'http://127.0.0.1:5173',
    browserName: 'chromium',
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },
})
