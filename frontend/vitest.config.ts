import path from 'node:path';

import react from '@vitejs/plugin-react';
import { storybookTest } from '@storybook/addon-vitest/vitest-plugin';
import { playwright } from '@vitest/browser-playwright';
import { defineConfig } from 'vitest/config';

const dirname = import.meta.dirname;

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      '@': path.resolve(dirname, 'src'),
    },
  },
  test: {
    globals: false,
    // Keep jsdom-heavy form tests within the memory budget of local and CI runners.
    maxWorkers: 2,
    projects: [
      {
        extends: true,
        test: {
          name: 'unit',
          include: ['src/test/**/*.test.ts'],
          environment: 'node',
          // msw probes localStorage on load; Node 25+'s file-less one warns per worker.
          execArgv: ['--no-experimental-webstorage'],
          setupFiles: ['./src/test/setup.ts', './src/test/setup.msw.ts'],
        },
      },
      {
        extends: true,
        test: {
          name: 'components',
          include: ['src/test/**/*.test.tsx'],
          environment: 'jsdom',
          setupFiles: ['./src/test/setup.ts', './src/test/setup.components.ts'],
        },
      },
      {
        extends: true,
        optimizeDeps: {
          // Pre-bundle these so the first storybook run does not reload mid-suite
          // and time out an iframe that is still starting (60s ready limit).
          include: [
            'aria-query',
            'lz-string',
            'pretty-format',
            'dom-accessibility-api',
            '@tanstack/react-query-devtools',
            'react-router',
            'react-router/dom',
          ],
        },
        plugins: [storybookTest({ configDir: path.join(dirname, '.storybook') })],
        test: {
          name: 'storybook',
          browser: {
            enabled: true,
            headless: true,
            // PLAYWRIGHT_CHROME_CHANNEL=chrome → host Google Chrome (no download).
            provider: playwright({
              launchOptions: process.env.PLAYWRIGHT_CHROME_CHANNEL
                ? { channel: process.env.PLAYWRIGHT_CHROME_CHANNEL }
                : {},
            }),
            instances: [{ browser: 'chromium' }],
          },
        },
      },
    ],
  },
});
