import { defineConfig } from '@playwright/test';

export default defineConfig({
  testDir: './tests',
  outputDir: '.playwright/results',
  workers: 2,
  use: {
    actionTimeout: 4500,
    baseURL: 'http://localhost:4268',
    serviceWorkers: 'block',
    reducedMotion: 'reduce',
  },
  projects: [320, 375, 390, 1280].map(width => ({
    name: `${width}px`,
    use: { viewport: { width, height: 740 } },
  })),
});
