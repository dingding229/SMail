import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import vue from '@vitejs/plugin-vue';
import { VitePWA } from 'vite-plugin-pwa';
import { defineConfig } from 'vitest/config';

const rootDir = fileURLToPath(new URL('.', import.meta.url));
// 阅读页辅助脚本文件名固定；用内容哈希作为查询参数，确保 SW 与浏览器缓存在脚本变化后失效。
const frameHelperVersion = createHash('sha256')
  .update(readFileSync(path.join(rootDir, 'public/frame-helper.js')))
  .digest('hex')
  .slice(0, 12);

export default defineConfig({
  define: {
    __FRAME_HELPER_VERSION__: JSON.stringify(frameHelperVersion),
  },
  plugins: [
    vue(),
    VitePWA({
      strategies: 'injectManifest',
      srcDir: 'src',
      filename: 'sw.ts',
      registerType: 'prompt',
      injectRegister: false,
      manifest: {
        name: 'SMail',
        short_name: 'SMail',
        description: '自托管多邮箱聚合应用',
        lang: 'zh-CN',
        start_url: '/inbox',
        scope: '/',
        display: 'standalone',
        background_color: '#f8f9fb',
        theme_color: '#2563eb',
        icons: [
          {
            src: '/icons/icon-192.png',
            sizes: '192x192',
            type: 'image/png',
            purpose: 'any',
          },
          {
            src: '/icons/icon-512.png',
            sizes: '512x512',
            type: 'image/png',
            purpose: 'any',
          },
          {
            src: '/icons/icon-maskable-192.png',
            sizes: '192x192',
            type: 'image/png',
            purpose: 'maskable',
          },
          {
            src: '/icons/icon-maskable-512.png',
            sizes: '512x512',
            type: 'image/png',
            purpose: 'maskable',
          },
        ],
        shortcuts: [
          {
            name: '写信',
            short_name: '写信',
            description: '撰写一封新邮件',
            url: '/compose',
            icons: [
              {
                src: '/icons/icon-192.png',
                sizes: '192x192',
                type: 'image/png',
              },
            ],
          },
        ],
      },
      injectManifest: {
        globPatterns: ['**/*.{js,css,html,svg,png,ico,woff2}'],
      },
    }),
  ],
  resolve: {
    alias: {
      '@': path.resolve(rootDir, 'src'),
      '@design': path.resolve(rootDir, '../design'),
    },
  },
  server: {
    port: 5173,
    fs: {
      allow: [path.resolve(rootDir, '..')],
    },
    proxy: {
      '/api': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
    },
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
  },
  test: {
    environment: 'jsdom',
    globals: true,
    include: ['src/**/*.spec.ts'],
    exclude: ['**/._*', 'node_modules/**'],
  },
});
