/// <reference types="vitest/config" />

import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';
import tsconfigPaths from 'vite-tsconfig-paths';

const backendUrl = process.env.BACKEND_URL || 'http://backend-dev:8080';

export default defineConfig({
  base: '/',
  plugins: [
    tsconfigPaths(),
    react({
      babel: {
        plugins: [['babel-plugin-react-compiler']],
      },
    }),
  ],
  test: {
    environment: 'jsdom',
    setupFiles: ['./src/tests/vitest.setup.ts'],
    globals: true,
    watch: false,
    // .ts as well as .tsx: not every test needs a component, and a plain
    // module test silently not running is worse than no test at all.
    include: ['./src/tests/*.test.{ts,tsx}'],
  },
  preview: {
    port: 3000,
    strictPort: true,
  },
  server: {
    port: 3000,
    strictPort: true,
    host: '0.0.0.0',
    proxy: {
      '/ws': {
        target: backendUrl,
        ws: true,
        changeOrigin: true,
      },
      '/api': {
        target: backendUrl,
        changeOrigin: true,
      },
    },
  },
});
